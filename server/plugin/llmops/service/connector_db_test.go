// Package service llmops：连接器 DB 路径单测（内存库注入）：
// 保存（校验/查重/默认状态/更新白名单列）、列表、删除；连通测试为外部依赖路径不测。
package service

import (
	"strings"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestSaveConnectorDB 保存主流程与守卫
func TestSaveConnectorDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsConnector{})
	s := &LlmopsServiceStruct{base}

	// 入参守卫（类型/鉴权白名单）
	_, err := s.SaveConnector(&ConnectorIn{LlmopsConnector: model.LlmopsConnector{Name: "erp", Type: "wms", BaseUrl: "http://x", AuthType: "none"}})
	if err == nil || errx.CodeOf(err) != ErrCodeConnBad {
		t.Fatalf("非法类型应报 2290: %v", err)
	}
	_, err = s.SaveConnector(&ConnectorIn{LlmopsConnector: model.LlmopsConnector{Name: "erp", Type: "erp", BaseUrl: "http://x", AuthType: "oauth"}})
	if err == nil || errx.CodeOf(err) != ErrCodeConnBad {
		t.Fatalf("非法鉴权应报 2290: %v", err)
	}
	// 地址非法 → [2290] 前缀重编码（消息逐字保留原因文案）
	_, err = s.SaveConnector(&ConnectorIn{LlmopsConnector: model.LlmopsConnector{Name: "erp", Type: "erp", BaseUrl: "not-a-url", AuthType: "none"}})
	if err == nil || errx.CodeOf(err) != ErrCodeConnBad || !strings.HasPrefix(err.Error(), "[2290]") {
		t.Fatalf("地址非法应报 2290 重编码: %v", err)
	}
	// 字段映射须为 JSON 对象
	_, err = s.SaveConnector(&ConnectorIn{LlmopsConnector: model.LlmopsConnector{Name: "erp", Type: "erp", BaseUrl: "http://x", AuthType: "none", FieldMap: "[1]"}})
	if err == nil || errx.CodeOf(err) != ErrCodeConnBad || !strings.Contains(err.Error(), "字段映射须为 JSON 对象") {
		t.Fatalf("坏映射应报 2290: %v", err)
	}

	// 新建：默认状态 enabled，字段映射落库
	c, err := s.SaveConnector(&ConnectorIn{LlmopsConnector: model.LlmopsConnector{
		Name: "ERP", Type: "erp", BaseUrl: "http://erp.example/api", AuthType: "apikey", FieldMap: `{"dept":"部门"}`}})
	if err != nil {
		t.Fatalf("新建: %v", err)
	}
	var row model.LlmopsConnector
	if err := db.First(&row, c.ID).Error; err != nil || row.Status != "enabled" || row.AuthType != "apikey" {
		t.Fatalf("新建落库口径: err=%v row=%+v", err, row)
	}

	// 重名 → 2290
	_, err = s.SaveConnector(&ConnectorIn{LlmopsConnector: model.LlmopsConnector{Name: "ERP", Type: "crm", BaseUrl: "http://x", AuthType: "none"}})
	if err == nil || errx.CodeOf(err) != ErrCodeConnBad || !strings.Contains(err.Error(), "连接器名已存在") {
		t.Fatalf("重名应报 2290: %v", err)
	}

	// 更新白名单列
	upd := &ConnectorIn{LlmopsConnector: model.LlmopsConnector{
		Name: "ERP2", Type: "oa", BaseUrl: "http://erp.example/v2", AuthType: "basic", Status: "disabled", Notes: "改"}}
	upd.ID = c.ID
	if _, err = s.SaveConnector(upd); err != nil {
		t.Fatalf("更新: %v", err)
	}
	if err := db.First(&row, c.ID).Error; err != nil || row.Type != "oa" || row.BaseUrl != "http://erp.example/v2" || row.Status != "disabled" {
		t.Fatalf("更新应落库: err=%v row=%+v", err, row)
	}

	// 更新缺失 ID → 2289
	ghost := &ConnectorIn{LlmopsConnector: model.LlmopsConnector{Name: "x", Type: "erp", BaseUrl: "http://x", AuthType: "none"}}
	ghost.ID = 999
	if _, err = s.SaveConnector(ghost); err == nil || errx.CodeOf(err) != ErrCodeConnNotFound {
		t.Fatalf("更新缺失应报 2289: %v", err)
	}

	// 列表 + 删除
	list, err := s.GetConnectors()
	if err != nil || len(list) != 1 {
		t.Fatalf("列表: err=%v n=%d", err, len(list))
	}
	if err := s.DeleteConnector(c.ID); err != nil {
		t.Fatalf("删除: %v", err)
	}
	if err := s.DeleteConnector(c.ID); err == nil || errx.CodeOf(err) != ErrCodeConnNotFound {
		t.Fatalf("重复删除应报 2289: %v", err)
	}
	// 缺失连通测试 → 2289（读库路径，不触达网络）
	if err := s.TestConnector(999); err == nil || errx.CodeOf(err) != ErrCodeConnNotFound {
		t.Fatalf("测试缺失应报 2289: %v", err)
	}
}

// TestConnectorStoreErrorsDB 存储故障：查重收紧 2279 / 列表 2279 / 连通载入 2279
func TestConnectorStoreErrorsDB(t *testing.T) {
	base, db := newLlmopsTestBase(t, &model.LlmopsConnector{})
	s := &LlmopsServiceStruct{base}

	if err := db.Migrator().DropTable(&model.LlmopsConnector{}); err != nil {
		t.Fatalf("删表: %v", err)
	}
	_, err := s.SaveConnector(&ConnectorIn{LlmopsConnector: model.LlmopsConnector{Name: "x", Type: "erp", BaseUrl: "http://x", AuthType: "none"}})
	wantLlmopsCode(t, "表删后查重", err, ErrCodeLlmopsStore)
	if _, err = s.GetConnectors(); err == nil {
		t.Fatal("表删后列表应报错")
	}
	wantLlmopsCode(t, "表删后列表", err, ErrCodeLlmopsStore)
	err = s.TestConnector(1)
	wantLlmopsCode(t, "表删后连通载入", err, ErrCodeLlmopsStore)
}
