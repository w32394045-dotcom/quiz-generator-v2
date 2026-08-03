package handler

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"quiz-generator/internal/provider"
)

type gradeRequest struct {
	PaperID string   `json:"paper_id"` // 卷子 ID（前端生成后带回）
	Answers []string `json:"answers"`  // 用户作答，下标与题目对应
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

	greqAI := &provider.GradeRequest{Questions: paper.Questions, Answers: greq.Answers}
	// 无总超时上限：Provider 内部流式接收，60s 活动检测兜底卡死。
	ctx := r.Context()

	start := time.Now()
	result, err := p.GradeQuiz(ctx, greqAI)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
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
	log.Printf("[grade] paper=%s provider=%s questions=%d took=%s",
		paper.ID, paper.Provider, len(paper.Questions), time.Since(start).Round(time.Millisecond))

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
