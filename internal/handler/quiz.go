package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"quiz-generator/internal/agent"
	"quiz-generator/internal/provider"
	"quiz-generator/internal/search"
	"quiz-generator/internal/store"
)

var validLevels = map[string]bool{"小学": true, "初中": true, "高中": true, "大学": true}
var validTypes = map[string]bool{"choice": true, "fill": true, "essay": true, "image": true, "mixed": true}
var validDifficulties = map[string]bool{"easy": true, "medium": true, "hard": true, "hell": true}
var validModes = map[string]bool{"practice": true, "exam": true}

// validGrades maps each level to its concrete grades.
var validGrades = map[string]map[string]bool{
	"小学": {"一年级": true, "二年级": true, "三年级": true, "四年级": true, "五年级": true, "六年级": true},
	"初中": {"初一": true, "初二": true, "初三": true},
	"高中": {"高一": true, "高二": true, "高三": true},
	"大学": {"大一": true, "大二": true, "大三": true, "大四": true},
}

type generateRequest struct {
	Provider     string                `json:"provider"`
	Level        string                `json:"level"`
	Grade        string                `json:"grade"`
	Subject      string                `json:"subject"`
	CustomDesc   string                `json:"custom_desc"`
	Count        int                   `json:"count"`
	Mode         string                `json:"mode"`         // practice / exam
	Types        []string              `json:"types"`        // 练习模式允许题型
	SubjectTypes []string              `json:"subject_types"` // 练习模式学科专有题型
	TypeConfig   []provider.TypeConfig `json:"type_config"`  // 试卷模式题型配置
	Difficulty   string                `json:"difficulty"`
	UseSearch    bool                  `json:"use_search"`
	Agent        *agentSettings        `json:"agent,omitempty"` // 请求级工作流配置（多用户隔离）
}

type generateResponse struct {
	Questions  []provider.Question `json:"questions"`
	PaperID    string              `json:"paper_id"`
	Provider   string              `json:"provider"`
	Model      string              `json:"model"`
	SearchUsed bool                `json:"search_used"`
	Mode       string              `json:"mode"`
	PaperTitle string              `json:"paper_title,omitempty"`
	TotalScore float64             `json:"total_score,omitempty"`
	Sections   []store.SectionMeta `json:"sections,omitempty"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// HandleGenerate is the POST /api/generate entry point.
func (s *Server) HandleGenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var greq generateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&greq); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON: "+err.Error())
		return
	}
	// 请求级 agent 配置覆盖全局默认：每个用户（浏览器）携带自己的工作流
	// 设置（精致/快速、轮数、memory 上限），A 用精致、B 用快速互不打架。
	ag := s.cfg.Agent
	if greq.Agent != nil {
		if greq.Agent.GenMode != nil && (*greq.Agent.GenMode == "quick" || *greq.Agent.GenMode == "refined") {
			ag.GenMode = *greq.Agent.GenMode
		}
		if greq.Agent.GenReviewRounds != nil {
			ag.GenReviewRounds = clampInt(*greq.Agent.GenReviewRounds, 2, 20)
		}
		if greq.Agent.GenMemoryTokens != nil {
			ag.GenMemoryTokens = clampInt(*greq.Agent.GenMemoryTokens, 500, 10000)
		}
		if greq.Agent.AutoExamMode != nil {
			ag.AutoExamMode = *greq.Agent.AutoExamMode
		}
	}
	if msg := s.validate(&greq, ag.AutoExamMode); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	recorder := s.recorderFor(r)

	// Snapshot provider/tavily under lock (settings may hot-reload).
	s.mu.RLock()
	p, ok := s.providers[greq.Provider]
	tavily := s.tavily
	s.mu.RUnlock()
	if !ok {
		writeError(w, http.StatusBadRequest, "未知厂商: "+greq.Provider)
		return
	}

	qreq := &provider.QuizRequest{
		EducationLevel: greq.Level,
		Grade:          greq.Grade,
		Subject:        greq.Subject,
		CustomDesc:     greq.CustomDesc,
		QuestionCount:  greq.Count,
		QuestionType:   strings.Join(greq.Types, ","),
		TypeConfig:     greq.TypeConfig,
		SubjectTypes:   greq.SubjectTypes,
		Difficulty:     greq.Difficulty,
		Mode:           greq.Mode,
	}

	// Optional Tavily research pass.
	// 搜索状态对用户可见（进度终端），失败不再静默。
	if greq.UseSearch && tavily.Available() {
		recorder.Emit("system", "🔍 联网搜索中…（Tavily）")
		results, err := tavily.Search(r.Context(), provider.BuildSearchQuery(qreq))
		if err != nil {
			recorder.Emit("error", "联网搜索失败："+err.Error()+"（本次将仅用模型自身知识出题）")
			log.Printf("tavily search failed: %v", err)
		} else {
			qreq.SearchContext = search.FormatResults(results)
			if qreq.SearchContext != "" {
				recorder.Emit("system", fmt.Sprintf("✅ 联网搜索完成：%d 条资料已注入提示词", len(results)))
			} else {
				recorder.Emit("system", "⚠️ 联网搜索完成但没有可用结果，本次仅用模型自身知识")
			}
		}
	}

	// 经验注入（快速/精致模式都读，快速只读不写）
	if s.memories != nil && s.memories["gen"] != nil {
		if mc, err := s.memories["gen"].Read(); err == nil && mc != "" {
			qreq.MemoryContext = agent.BuildInjection("gen", mc, ag.GenMemoryTokens)
		}
	}

	// 无总超时上限：Provider 内部流式接收，60s 活动检测兜底卡死。
	// 客户端断开时 r.Context() 自动取消。
	start := time.Now()
	recorder.Start("出题 " + greq.Level + greq.Grade + greq.Subject)
	var resp *provider.QuizResponse
	if ag.GenMode == "refined" {
		// 精致模式：生成 → 子 agent 审查 → 修正循环 → 经验整理
		orch := agent.NewOrchestrator(p, s.modelOf(greq.Provider), ag.GenReviewRounds, s.memories["gen"], "gen", recorder)
		orch.SearchContext = qreq.SearchContext // 修正轮保留联网资料
		params := map[string]string{
			"学段":   greq.Level + greq.Grade,
			"学科":   greq.Subject,
			"难度":   provider.DifficultyLabel[greq.Difficulty],
			"题型":   strings.Join(greq.Types, ","),
			"题目数": fmt.Sprint(greq.Count),
		}
		text, err := orch.RefineGen(r.Context(), provider.SystemPrompt, provider.BuildUser(qreq), params)
		if err != nil {
			recorder.Fail(err.Error())
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		parsed, perr := provider.ParseQuizJSON(text)
		if perr != nil {
			recorder.Fail("精致模式最终输出解析失败: " + perr.Error())
			writeError(w, http.StatusBadGateway, "精致模式最终输出解析失败: "+perr.Error())
			return
		}
		resp = parsed
	} else {
		recorder.Emit("main", "快速模式：主模型开始生成…")
		var qerr error
		resp, qerr = p.GenerateQuiz(r.Context(), qreq)
		if qerr != nil {
			recorder.Fail(qerr.Error())
			writeError(w, http.StatusBadGateway, qerr.Error())
			return
		}
		recorder.Emit("main", "快速模式生成完成")
	}
	log.Printf("[generate] user=%s provider=%s level=%s subject=%s count=%d took=%s",
		userID(r), greq.Provider, greq.Level, greq.Subject, greq.Count, time.Since(start).Round(time.Millisecond))

	if resp == nil || len(resp.Questions) == 0 {
		recorder.Fail("AI 没有返回任何题目")
		writeError(w, http.StatusBadGateway, "AI 没有返回任何题目，请重试")
		return
	}
	recorder.Done(fmt.Sprintf("出题完成：%d 题", len(resp.Questions)))

	// 每次生成都保存卷子记录 — 即使未作答也完整记录。
	paper := &store.Paper{
		Provider:   p.Name(),
		Model:      s.modelOf(greq.Provider),
		Level:      greq.Level,
		Grade:      greq.Grade,
		Subject:    greq.Subject,
		Custom:     greq.CustomDesc,
		Type:       strings.Join(greq.Types, ","),
		Difficulty: greq.Difficulty,
		SearchUsed: greq.UseSearch && tavily.Available(),
		Questions:  resp.Questions,
		ExamMode:   greq.Mode == "exam",
		PaperTitle: resp.PaperTitle,
		TotalScore: resp.TotalScore,
		TypeConfig: greq.TypeConfig,
		Sections:   sectionMetaFrom(resp.Sections),
	}
	if err := s.papers.Save(paper); err != nil {
		log.Printf("[generate] 保存卷子失败: %v", err)
	}

	out := generateResponse{
		Questions:  resp.Questions,
		PaperID:    paper.ID,
		Provider:   p.Name(),
		Model:      s.modelOf(greq.Provider),
		SearchUsed: greq.UseSearch && tavily.Available(),
		Mode:       greq.Mode,
		PaperTitle: resp.PaperTitle,
		TotalScore: resp.TotalScore,
		Sections:   paper.Sections,
	}
	writeJSON(w, http.StatusOK, out)
}

// sectionMetaFrom converts AI sections into 1-based question index ranges
// matching the flattened question list.
func sectionMetaFrom(sections []provider.Section) []store.SectionMeta {
	start := 1
	var out []store.SectionMeta
	for _, sec := range sections {
		n := len(sec.Questions)
		if n == 0 {
			continue
		}
		out = append(out, store.SectionMeta{
			Name:         sec.Name,
			Instructions: sec.Instructions,
			StartIdx:     start,
			EndIdx:       start + n - 1,
		})
		start += n
	}
	return out
}

func (s *Server) validate(g *generateRequest, autoExam bool) string {
	if g.Provider == "" {
		return "请选择 AI 厂商"
	}
	if !validLevels[g.Level] {
		return "请选择正确的学段"
	}
	if g.Grade != "" && !validGrades[g.Level][g.Grade] {
		return "年级与学段不匹配"
	}
	if g.CustomDesc == "" && g.Subject == "" {
		return "请选择学科或填写自定义描述"
	}
	if !validModes[g.Mode] {
		g.Mode = "practice"
	}
	if !validDifficulties[g.Difficulty] {
		g.Difficulty = "medium"
	}
	// 全 AI 出卷：count=0 表示 AI 自主决定题量与分值
	if g.Count == 0 && autoExam {
		g.Count = -1
	}
	switch g.Mode {
	case "practice":
		for _, t := range g.Types {
			if !validTypes[t] {
				return "无效的题型: " + t
			}
		}
		for _, st := range g.SubjectTypes {
			if !provider.SubjectTypeValid(g.Subject, st) {
				return "无效的学科专有题型: " + st
			}
		}
		if g.Count != -1 && (g.Count < 1 || g.Count > 20) {
			return "题目数量需在 1-20 之间"
		}
	case "exam":
		if g.Count == -1 {
			break // 全 AI：跳过题型配置校验（AI 自主决定题型/题量/分值）
		}
		var total int
		for _, tc := range g.TypeConfig {
			if tc.Count <= 0 {
				continue
			}
			if !validTypes[tc.QType] {
				return "无效的题型: " + tc.QType
			}
			if tc.Count > 40 {
				return "单题型题数过多（最多 40 道）"
			}
			if tc.Score <= 0 || tc.Score > 100 {
				return "分值需在 1-100 之间"
			}
			total += tc.Count
		}
		if total == 0 {
			return "请至少启用一种题型"
		}
		if total > 60 {
			return "试卷总题数需在 1-60 之间"
		}
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}

func (s *Server) modelOf(name string) string {
	if cfg, ok := s.cfg.Providers[name]; ok {
		return cfg.Model
	}
	return fmt.Sprintf("%s provider", name)
}
