// Package service crossauth：密钥轮换 DB 路径单测（data.OpenMemory 内存库注入：
// 参数校验/启用状态守卫/列表回读。登记与解密路径依赖 asset/crypto 主密钥环境变量
// （sync.Once 缓存首载），按约定不在单测触发加解密，故不覆盖）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/crossauth/model"
)

// TestCaKeyRotationDB 密钥轮换查询与守卫路径（内存库）
func TestCaKeyRotationDB(t *testing.T) {
	s, db := newCaTestService(t, &model.CaKeyRotation{})

	// 密钥名必填 2915
	_, err := s.SaveCaKeyRotation("  ", 0)
	wantCaCode(t, "空白密钥名", err, ErrCodeCaSm4Param)

	// 启用密钥不存在 → 2916
	_, err = s.GetCaActiveSm4Key("ghost")
	wantCaCode(t, "密钥不存在", err, ErrCodeCaSm4NotFound)

	// 直接造数：启用/停用各一条（密文占位不经 crypto 生成；取用路径在解密前被守卫拦截）
	recs := []model.CaKeyRotation{
		{KeyName: "k1", Algorithm: "SM4-ECB", SecretEnc: "x", CycleDays: 90, Status: "启用"},
		{KeyName: "k2", Algorithm: "SM4-ECB", SecretEnc: "x", CycleDays: 30, Status: "停用"},
	}
	for i := range recs {
		if err := db.Create(&recs[i]).Error; err != nil {
			t.Fatalf("造数: %v", err)
		}
	}

	// 停用密钥取用 → 2916（status 守卫，按密钥名找不到启用行）
	_, err = s.GetCaActiveSm4Key("k2")
	wantCaCode(t, "停用密钥", err, ErrCodeCaSm4NotFound)

	// 列表回读：id 升序
	list, err := s.GetCaKeyRotations()
	if err != nil || len(list) != 2 {
		t.Fatalf("轮换表应 2 行: err=%v n=%d", err, len(list))
	}
	if list[0].KeyName != "k1" || list[1].KeyName != "k2" {
		t.Fatalf("应按 id 升序: %+v", list)
	}
}
