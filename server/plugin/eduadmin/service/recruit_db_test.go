// Package service eduadmin：智能招聘 DB 路径单测（data.OpenMemory 内存库注入：
// 简历/岗位校验 2807 与 2808、新建更新、分页、融合分筛选降序、存储码 2841 透出）
package service

import (
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/eduadmin/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestEduRecruitDB 智能招聘主流程（内存库）
func TestEduRecruitDB(t *testing.T) {
	s, db := newEduTestService(t, &model.EduResume{}, &model.EduPosition{})

	// 简历：姓名空 → 2807；新建落库；更新不存在 → 2808；更新落库
	if _, err := s.SaveEduResume(&model.EduResume{Name: " "}); errx.CodeOf(err) != ErrCodeEduRecruitParam {
		t.Fatalf("姓名空应 2807，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	r1 := &model.EduResume{Name: "张三", Education: "硕士", Years: 5, Skills: "go,python,sql", ResumeText: "5 年后端"}
	if _, err := s.SaveEduResume(r1); err != nil || r1.ID == 0 {
		t.Fatalf("新建简历: err=%v id=%d", err, r1.ID)
	}
	miss := &model.EduResume{Name: "李四"}
	miss.ID = 9999
	if _, err := s.SaveEduResume(miss); errx.CodeOf(err) != ErrCodeEduRecruitNotFound {
		t.Fatalf("更新不存在简历应 2808，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	upd := &model.EduResume{Name: "张三丰", Education: "博士", Years: 6, Skills: "go,python"}
	upd.ID = r1.ID
	if _, err := s.SaveEduResume(upd); err != nil {
		t.Fatalf("更新简历: %v", err)
	}
	var rRow model.EduResume
	if err := db.First(&rRow, r1.ID).Error; err != nil || rRow.Name != "张三丰" || rRow.Years != 6 {
		t.Fatalf("简历更新应落库: err=%v row=%+v", err, rRow)
	}

	// 简历列表：分页归一 + 倒序
	r2 := &model.EduResume{Name: "李四", Years: 1, Skills: "go"}
	r3 := &model.EduResume{Name: "王五", Years: 0, Skills: "java"}
	for _, in := range []*model.EduResume{r2, r3} {
		if _, err := s.SaveEduResume(in); err != nil {
			t.Fatalf("造简历 %s: %v", in.Name, err)
		}
	}
	list, total, err := s.GetEduResumes(0, 999)
	if err != nil || total != 3 || len(list) != 3 || list[0].ID < list[2].ID {
		t.Fatalf("简历分页应 3 条且倒序: err=%v total=%d", err, total)
	}
	if list, total, err = s.GetEduResumes(2, 2); err != nil || total != 3 || len(list) != 1 {
		t.Fatalf("第 2 页 pageSize=2 应剩 1 条: err=%v total=%d n=%d", err, total, len(list))
	}

	// 岗位：名称/技能空 → 2807；新建落库；更新不存在 → 2808
	if _, err := s.SaveEduPosition(&model.EduPosition{Title: "", RequiredSkill: "go"}); errx.CodeOf(err) != ErrCodeEduRecruitParam {
		t.Fatalf("岗位名空应 2807，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, err := s.SaveEduPosition(&model.EduPosition{Title: "后端工程师", RequiredSkill: ""}); errx.CodeOf(err) != ErrCodeEduRecruitParam {
		t.Fatalf("必备技能空应 2807，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	pos := &model.EduPosition{Title: "后端工程师", Dept: "信息中心", RequiredSkill: "go,python", MinYears: 3, Headcount: 1}
	if _, err := s.SaveEduPosition(pos); err != nil || pos.ID == 0 {
		t.Fatalf("新建岗位: err=%v id=%d", err, pos.ID)
	}
	pMiss := &model.EduPosition{Title: "x", RequiredSkill: "y"}
	pMiss.ID = 9999
	if _, err := s.SaveEduPosition(pMiss); errx.CodeOf(err) != ErrCodeEduRecruitNotFound {
		t.Fatalf("更新不存在岗位应 2808，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	pList, total, err := s.GetEduPositions(1, 20)
	if err != nil || total != 1 || pList[0].Title != "后端工程师" {
		t.Fatalf("岗位列表应 1 条: err=%v total=%d", err, total)
	}

	// 筛选：岗位不存在 → 2808；融合分降序 + 三档标记
	if _, err := s.ScreenCandidates(9999); errx.CodeOf(err) != ErrCodeEduRecruitNotFound {
		t.Fatalf("岗位不存在应 2808，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	matches, err := s.ScreenCandidates(pos.ID)
	if err != nil || len(matches) != 3 {
		t.Fatalf("应筛出 3 份简历: err=%v n=%d", err, len(matches))
	}
	// 张三丰：重合 2/2、经验达标 → 1.0 高；李四：重合 0.5、经验 1/3 → 0.45 中；王五：0 低
	if matches[0].Name != "张三丰" || matches[0].Level != "高" || matches[0].Score != 1 {
		t.Fatalf("榜首应为张三丰(高/1.0): %+v", matches[0])
	}
	if matches[1].Name != "李四" || matches[1].Level != "中" || matches[1].Score != 0.45 {
		t.Fatalf("次席应为李四(中/0.45): %+v", matches[1])
	}
	if matches[2].Name != "王五" || matches[2].Level != "低" {
		t.Fatalf("末席应为王五(低): %+v", matches[2])
	}

	// 存储码 2841 自然触发：不迁移表
	s2, _ := newEduTestService(t)
	if _, _, err := s2.GetEduResumes(1, 20); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
	if _, _, err := s2.GetEduPositions(1, 20); errx.CodeOf(err) != ErrCodeEduStore {
		t.Fatalf("岗位查表失败应 2841，实际 code=%d err=%v", errx.CodeOf(err), err)
	}
}
