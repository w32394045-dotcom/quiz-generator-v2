package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"quiz-generator/internal/agent"
	"quiz-generator/internal/provider"
)

type gradeRequest struct {
	PaperID string        `json:"paper_id"` // 卷子 ID（前端生成后带回）
	Answers []string      `json:"answers"`  // 用户作答，下标与题目对应
	Agent   *agentSettings `json:"agent,omitempty"` // 请求级工作流配置（多用户隔离）
}

type gradeResponse struct {
	Grade      provider.GradeResult `json:"grade"`
	Provider   string               `json:"provider"`
	Model      string               `json:"model"`
}

// HandleGrade is the POST /api/grade endpoint: AI grades the answers,
// then the result is persisted back onto the paper record.
func (s *Server) HandleGrade(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var greq gradeRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&greq); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON: "+err.Error())
		return
	}
	if greq.PaperID == "" {
		writeError(w, http.StatusBadRequest, "缺少 paper_id")
		return
	}

	paper, err := s.papers.Get(greq.PaperID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if len(paper.Questions) == 0 {
		writeError(w, http.StatusBadRequest, "卷子没有题目")
		return
	}
	if len(greq.Answers) < len(paper.Questions) {
		writeError(w, http.StatusBadRequest, "作答不完整，请完成所有题目后再提交")
		return
	}

	s.mu.RLock()
	p, ok := s.providers[paper.Provider]
	s.mu.RUnlock()
	if !ok {
		writeError(w, http.StatusBadRequest, "生成该卷子的厂商已不可用: "+paper.Provider)
		return
	}

	// 请求级 agent 配置覆盖全局默认（同出题：每人自己的工作流模式互不打架）
	ag := s.cfg.Agent
	if greq.Agent != nil {
		if greq.Agent.GradeMode != nil && (*greq.Agent.GradeMode == "quick" || *greq.Agent.GradeMode == "refined") {
			ag.GradeMode = *greq.Agent.GradeMode
		}
		if greq.Agent.GradeReviewRounds != nil {
			ag.GradeReviewRounds = clampInt(*greq.Agent.GradeReviewRounds, 2, 20)
		}
		if greq.Agent.GradeMemoryTokens != nil {
			ag.GradeMemoryTokens = clampInt(*greq.Agent.GradeMemoryTokens, 500, 10000)
		}
	}
	recorder := s.recorderFor(r)

	greqAI := &provider.GradeRequest{Questions: paper.Questions, Answers: greq.Answers}
	// 经验注入（批改也读经验）
	if s.memories != nil && s.memories["grade"] != nil {
		if mc, err := s.memories["grade"].Read(); err == nil && mc != "" {
			greqAI.MemoryContext = agent.BuildInjection("grade", mc, ag.GradeMemoryTokens)
		}
	}
	// 无总超时上限：Provider 内部流式接收，60s 活动检测兜底卡死。
	ctx := r.Context()

	start := time.Now()
	recorder.Start("批改 " + paper.Subject)
	var result *provider.GradeResult
	if ag.GradeMode == "refined" {
		// 精批模式：批改 → 子 agent 审查 → 修正循环 → 经验整理
		orch := agent.NewOrchestrator(p, s.modelOf(paper.Provider), ag.GradeReviewRounds, s.memories["grade"], "grade", recorder)
		params := map[string]string{
			"学段": paper.Level + paper.Grade,
			"学科": paper.Subject,
			"题型": paper.Type,
		}
		text, err := orch.RefineGrade(ctx, provider.GradeSystemPrompt, provider.BuildGradeUser(greqAI), params)
		if err != nil {
			recorder.Fail(err.Error())
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		parsed, perr := provider.ParseGradeJSON(text)
		if perr != nil {
			recorder.Fail("精批模式最终输出解析失败: " + perr.Error())
			writeError(w, http.StatusBadGateway, "精批模式最终输出解析失败: "+perr.Error())
			return
		}
		result = parsed
	} else {
		recorder.Emit("main", "快速批改：主模型开始批改…")
		var qerr error
		result, qerr = p.GradeQuiz(ctx, greqAI)
		if qerr != nil {
			recorder.Fail(qerr.Error())
			writeError(w, http.StatusBadGateway, qerr.Error())
			return
		}
		recorder.Emit("main", "快速批改完成")
	}
	// 整套试卷模式：以试卷标注的每题分值为满分，修正 AI 可能的分值漂移。
	if paper.ExamMode {
		for i := range result.Items {
			item := &result.Items[i]
			if i < len(paper.Questions) && paper.Questions[i].Score > 0 {
				item.MaxScore = paper.Questions[i].Score
				if item.Score > item.MaxScore {
					item.Score = item.MaxScore
				}
			}
		}
		var total, max float64
		for _, it := range result.Items {
			total += it.Score
			max += it.MaxScore
		}
		result.TotalScore = total
		result.MaxScore = max
	}
	log.Printf("[grade] user=%s paper=%s provider=%s questions=%d took=%s",
		userID(r), paper.ID, paper.Provider, len(paper.Questions), time.Since(start).Round(time.Millisecond))
	recorder.Done(fmt.Sprintf("批改完成：%d 题", len(result.Items)))

	// Persist answers + grade onto the paper record.
	paper.Answers = greq.Answers
	paper.GradeResult = result
	paper.Graded = true
	if err := s.papers.Save(paper); err != nil {
		log.Printf("[grade] 保存卷子 %s 失败: %v", paper.ID, err)
	}

	writeJSON(w, http.StatusOK, gradeResponse{
		Grade:    *result,
		Provider: p.Name(),
		Model:    s.modelOf(paper.Provider),
	})
}
