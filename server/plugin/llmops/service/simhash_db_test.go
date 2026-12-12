// Package service llmops：simhash 重复检测 DB 路径单测（内存库注入）：
// 同库候选集（排除自身/跨库隔离/空文本跳过）、阈值判重、文档缺失粗分支与存储错误 2279。
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestDetectDocDuplicateDB 重复检测主流程
func TestDetectDocDuplicateDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsKnowledgeDoc{})
	s := &LlmopsServiceStruct{base}

	seed := []model.LlmopsKnowledgeDoc{
		{KbId: 1, Title: "目标", Content: "白泽数据底座统一运维平台的文档内容样例"},
		{KbId: 1, Title: "重复", Content: "白泽数据底座统一运维平台的文档内容样例"},
		{KbId: 1, Title: "无关", Content: "今天晚上吃火锅还是烧烤呢确实难以决定"},
		{KbId: 1, Title: "空文本", Content: "   "},
		{KbId: 2, Title: "别库", Content: "白泽数据底座统一运维平台的文档内容样例"},
	}
	for i := range seed {
		if err := db.Create(&seed[i]).Error; err != nil {
			t.Fatalf("造数: %v", err)
		}
	}

	hits, err := s.DetectDocDuplicate(1, seed[0].ID)
	if err != nil {
		t.Fatalf("检测: %v", err)
	}
	if len(hits) != 1 || hits[0].DocId != seed[1].ID || hits[0].Dist != 0 || hits[0].Title != "重复" {
		t.Fatalf("应仅命中同文本: %+v", hits)
	}

	// 文档不存在 / 不属于该库 → 2240
	if _, err = s.DetectDocDuplicate(1, 999); err == nil || errx.CodeOf(err) != ErrCodeKbDocMiss {
		t.Fatalf("缺失应报 2240: %v", err)
	}
	if _, err = s.DetectDocDuplicate(2, seed[0].ID); err == nil || errx.CodeOf(err) != ErrCodeKbDocMiss {
		t.Fatalf("跨库应报 2240: %v", err)
	}
}

// TestDetectDocDuplicateStoreErrorDB 候选集查询存储错误 2279；目标读取粗分支保持 2240
func TestDetectDocDuplicateStoreErrorDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsKnowledgeDoc{})
	s := &LlmopsServiceStruct{base}

	if err := db.Migrator().DropTable(&model.LlmopsKnowledgeDoc{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err := s.DetectDocDuplicate(1, 1)
	wantLlmopsCode(t, "表删后检测", err, ErrCodeKbDocMiss)
}
