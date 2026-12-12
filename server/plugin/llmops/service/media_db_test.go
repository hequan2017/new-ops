// Package service llmops：媒体资产 DB 路径单测（内存库注入）：
// 元数据编目落库、扩展名守卫、ASR 适配器注入后的转写回填与事件流水；入库存储错误 2205。
package service

import (
	"context"
	"mime/multipart"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// stubAsr 测试桩：恒定返回固定文本
type stubAsr struct{}

func (*stubAsr) Transcribe(context.Context, []byte, string) (string, error) {
	return "转写文本", nil
}

// mediaFileHeader 构造媒体上传头（ImportMedia 只读元数据，不读内容）
func mediaFileHeader(name string, size int64) *multipart.FileHeader {
	return &multipart.FileHeader{Filename: name, Size: size}
}

// TestImportMediaDB 媒体元数据编目：落库字段与守卫错误码
func TestImportMediaDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsDataAsset{}, &model.LlmopsAssetEvent{})
	s := &LlmopsServiceStruct{base}

	// 非媒体扩展名 → 2224
	_, err := s.ImportMedia(mediaFileHeader("a.exe", 10), "", "")
	if err == nil || errx.CodeOf(err) != ErrCodeMediaExtBad {
		t.Fatalf("非媒体应报 2224: %v", err)
	}

	// 音频文件：仅编目（status=draft，kind=audio）
	asset, err := s.ImportMedia(mediaFileHeader("语音.mp3", 1024), "", "")
	if err != nil {
		t.Fatalf("编目: %v", err)
	}
	var row model.LlmopsDataAsset
	if err := db.First(&row, asset.ID).Error; err != nil || row.DataType != "audio" || row.Status != "draft" {
		t.Fatalf("编目落库口径不符: err=%v row=%+v", err, row)
	}

	// 存储故障 → 2205（编目入库失败，既有域码）
	if err := db.Migrator().DropTable(&model.LlmopsDataAsset{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err = s.ImportMedia(mediaFileHeader("b.png", 10), "", "")
	wantLlmopsCode(t, "表删后编目入库", err, ErrCodeImportFailed)
}

// TestTranscribeMediaDB ASR 转写回填：正文落库 + parse 事件 + 守卫分支
func TestTranscribeMediaDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsDataAsset{}, &model.LlmopsAssetEvent{})
	s := &LlmopsServiceStruct{base}

	audio := &model.LlmopsDataAsset{Name: "音频", DataType: "audio", Status: "draft"}
	if err := db.Create(audio).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}
	doc := &model.LlmopsDataAsset{Name: "文档", DataType: "doc", Status: "parsed"}
	if err := db.Create(doc).Error; err != nil {
		t.Fatalf("造数: %v", err)
	}

	// 注入桩适配器（测试后恢复替换点）
	original := Asr
	Asr = &stubAsr{}
	t.Cleanup(func() { Asr = original })

	// 非音视频 → 2225
	if _, err := s.TranscribeMedia(doc.ID); err == nil || errx.CodeOf(err) != ErrCodeMediaNotTranscribable {
		t.Fatalf("非音视频应报 2225: %v", err)
	}
	// 不存在 → 2200（既有粗分支：读库失败一律按不存在）
	if _, err := s.TranscribeMedia(999); err == nil || errx.CodeOf(err) != ErrCodeAssetNotFound {
		t.Fatalf("缺失应报 2200: %v", err)
	}

	// 转写成功：raw_text/status 落库，返回值同步，parse 事件留痕
	got, err := s.TranscribeMedia(audio.ID)
	if err != nil || got.RawText != "转写文本" || got.Status != "parsed" {
		t.Fatalf("转写回填: err=%v %+v", err, got)
	}
	var row model.LlmopsDataAsset
	if err := db.First(&row, audio.ID).Error; err != nil || row.RawText != "转写文本" || row.Status != "parsed" {
		t.Fatalf("转写应落库: err=%v row=%+v", err, row)
	}
	events, total, err := s.GetAssetEvents(audio.ID, 1, 10)
	if err != nil || total != 1 || events[0].Action != "parse" {
		t.Fatalf("应留 parse 事件: err=%v total=%d %+v", err, total, events)
	}
}
