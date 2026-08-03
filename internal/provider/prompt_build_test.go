package provider

import (
	"strings"
	"testing"
)

// 学科专有题型 + 学段指引应正确组装进提示词。
func TestBuildUser_SubjectTypes(t *testing.T) {
	req := &QuizRequest{
		EducationLevel: "高中",
		Grade:          "高二",
		Subject:        "语文",
		SubjectTypes:   []string{"作文", "默写"},
		QuestionCount:  5,
		Difficulty:     "medium",
		Mode:           "practice",
	}
	u := BuildUser(req)
	if !strings.Contains(u, "作文") || !strings.Contains(u, "默写") {
		t.Errorf("缺少专有题型: %s", u)
	}
	if !strings.Contains(u, "记叙文") || !strings.Contains(u, "议论文") {
		t.Errorf("学段指引缺失（高中作文应为议论文）: %s", u)
	}
}

// 大学语文作文应为学术论文。
func TestBuildUser_UniversityEssay(t *testing.T) {
	req := &QuizRequest{
		EducationLevel: "大学",
		Subject:        "语文",
		SubjectTypes:   []string{"作文"},
		QuestionCount:  2,
		Mode:           "practice",
	}
	u := BuildUser(req)
	if !strings.Contains(u, "学术论文") {
		t.Errorf("大学作文应为学术论文: %s", u)
	}
}

// 通用题型路径不受影响。
func TestBuildUser_Generic(t *testing.T) {
	req := &QuizRequest{
		EducationLevel: "初中",
		Grade:          "初二",
		Subject:        "数学",
		QuestionType:   "choice,fill",
		QuestionCount:  5,
		Mode:           "practice",
	}
	u := BuildUser(req)
	if !strings.Contains(u, "选择题") {
		t.Errorf("通用题型描述缺失: %s", u)
	}
	if strings.Contains(u, "学段适配") {
		t.Errorf("通用模式不应出现学段适配: %s", u)
	}
}

// 题型合法性校验。
func TestSubjectTypeValid(t *testing.T) {
	if !SubjectTypeValid("语文", "作文") {
		t.Error("语文-作文 应为合法题型")
	}
	if !SubjectTypeValid("英语", "完形填空") {
		t.Error("英语-完形填空 应为合法题型")
	}
	if SubjectTypeValid("数学", "作文") {
		t.Error("数学-作文 不应合法")
	}
	if SubjectTypeValid("未知学科", "默写") {
		t.Error("未知学科不应有专有题型")
	}
	if !SubjectTypeValid("物理", "作图题") {
		t.Error("物理-作图题 应为合法题型")
	}
}
