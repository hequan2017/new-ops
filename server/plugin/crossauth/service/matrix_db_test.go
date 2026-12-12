// Package service crossauth：四级权限矩阵 DB 路径单测（data.OpenMemory 内存库注入：
// 场景必填守卫/空维度归一通配落库/最具体优先判定/院校过滤列表/删除存在性守卫）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestMatrixServiceDB 权限矩阵主流程（内存库）
func TestMatrixServiceDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaPermGrant{})

	// 校验场景必填 → 2911
	if _, err := s.CheckCaMatrix("上海大学", "计算机学院", "zhangsan", "  "); errx.CodeOf(err) != ErrCodeCaMatrixParam {
		t.Fatalf("校验场景缺失应 2911，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveCaPermGrant(&model.CaPermGrant{School: "上海大学"}); errx.CodeOf(err) != ErrCodeCaMatrixParam {
		t.Fatalf("保存场景缺失应 2911，实际 code=%d err=%v", errx.CodeOf(err), err)
	}

	// 空维度归一为通配后落库
	wild, err := s.SaveCaPermGrant(&model.CaPermGrant{Scene: "算力平台", Allowed: true})
	if err != nil || wild.ID == 0 {
		t.Fatalf("保存通配授权: err=%v id=%d", err, wild.ID)
	}
	if wild.School != "*" || wild.Dept != "*" || wild.UserName != "*" {
		t.Fatalf("空维度应归一为 *: %+v", wild)
	}
	var wRow model.CaPermGrant
	if err := db.First(&wRow, wild.ID).Error; err != nil || wRow.School != "*" {
		t.Fatalf("通配归一应落库: err=%v row=%+v", err, wRow)
	}

	// 具体授权落库
	spec, err := s.SaveCaPermGrant(&model.CaPermGrant{School: "上海大学", Dept: "计算机学院", UserName: "zhangsan", Scene: "算力平台", Allowed: false})
	if err != nil || spec.ID == 0 {
		t.Fatalf("保存具体授权: err=%v id=%d", err, spec.ID)
	}

	// 判定：最具体优先（4 维拒绝 > 1 维通配放行）
	out, err := s.CheckCaMatrix("上海大学", "计算机学院", "zhangsan", "算力平台")
	if err != nil || out["allowed"] != false || out["specificity"] != 4 {
		t.Fatalf("具名用户应 4 维拒绝: err=%v out=%v", err, out)
	}
	// 同院他人命中通配放行
	if out, err = s.CheckCaMatrix("上海大学", "外国语学院", "lisi", "算力平台"); err != nil || out["allowed"] != true || out["specificity"] != 1 {
		t.Fatalf("他院应 1 维放行: err=%v out=%v", err, out)
	}
	// 场景无命中默认拒绝
	if out, err = s.CheckCaMatrix("上海大学", "计算机学院", "zhangsan", "图书馆"); err != nil || out["allowed"] != false {
		t.Fatalf("无命中应默认拒绝: err=%v out=%v", err, out)
	}

	// 列表：院校过滤
	list, err := s.GetCaPermGrants("上海大学")
	if err != nil || len(list) != 1 {
		t.Fatalf("院校过滤应 1 条: err=%v n=%d", err, len(list))
	}
	if list, err = s.GetCaPermGrants(""); err != nil || len(list) != 2 {
		t.Fatalf("不过滤应 2 条: err=%v n=%d", err, len(list))
	}

	// 删除：成功后再删 → 2911
	if err := s.DeleteCaPermGrant(spec.ID); err != nil {
		t.Fatalf("删除授权: %v", err)
	}
	if err := s.DeleteCaPermGrant(spec.ID); errx.CodeOf(err) != ErrCodeCaMatrixParam {
		t.Fatalf("重复删除应 2911，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if list, err = s.GetCaPermGrants(""); err != nil || len(list) != 1 {
		t.Fatalf("删除后应剩 1 条: err=%v n=%d", err, len(list))
	}
}
