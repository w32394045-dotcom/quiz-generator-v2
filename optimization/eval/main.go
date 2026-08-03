// 基线/回归效果实测：用真实 DeepSeek 跑测试 Prompt。
package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"quiz-generator/internal/config"
	"quiz-generator/internal/handler"
	"quiz-generator/internal/provider"
)

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func main() {
	cfg, err := config.Load("/data/data/com.termux/files/home/quiz-generator/config.json")
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	// 测试场景关闭思考模式（加速且聚焦题型规范本身）
	ds := cfg.Providers["deepseek"]
	ds.ReasoningEffort = ""
	cfg.Providers["deepseek"] = ds
	p := handler.BuildProviders(cfg)["deepseek"]

	tests := []struct {
		name string
		req  provider.QuizRequest
	}{
		{"P1 高中语文作文", provider.QuizRequest{EducationLevel: "高中", Grade: "高二", Subject: "语文", SubjectTypes: []string{"作文"}, QuestionCount: 3, Difficulty: "medium", Mode: "practice"}},
		{"P2 初中英语完形", provider.QuizRequest{EducationLevel: "初中", Grade: "初二", Subject: "英语", SubjectTypes: []string{"完形填空"}, QuestionCount: 1, Difficulty: "medium", Mode: "practice"}},
		{"P3 高中物理作图", provider.QuizRequest{EducationLevel: "高中", Grade: "高一", Subject: "物理", SubjectTypes: []string{"作图题"}, QuestionCount: 1, Difficulty: "medium", Mode: "practice"}},
	}
	for i, t := range tests {
		resp, err := p.GenerateQuiz(context.Background(), &t.req)
		if err != nil {
			log.Printf("%s → FAIL: %v", t.name, err)
			continue
		}
		fmt.Printf("%s → OK, %d 题\n", t.name, len(resp.Questions))
		for _, q := range resp.Questions {
			extra := ""
			if q.SVG != "" {
				extra = fmt.Sprintf(" | svg=%d字符 viewBox=%v", len(q.SVG), strings.Contains(q.SVG, "viewBox"))
			}
			fmt.Printf("  [%s] %s%s\n", q.Type, truncate(q.Stem, 70), extra)
		}
		_ = i
	}
}
