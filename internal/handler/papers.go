package handler

import (
	"net/http"
	"strings"
)

type paperSummary struct {
	ID         string  `json:"id"`
	CreatedAt  string  `json:"created_at"`
	Provider   string  `json:"provider"`
	Level      string  `json:"level"`
	Grade      string  `json:"grade,omitempty"`
	Subject    string  `json:"subject"`
	Count      int     `json:"count"`
	Graded     bool    `json:"graded"`
	Score      float64 `json:"score,omitempty"`
	MaxScore   float64 `json:"max_score,omitempty"`
}

// HandlePapersList is the GET /api/papers endpoint (newest first).
func (s *Server) HandlePapersList(w http.ResponseWriter, r *http.Request) {
	papers, err := s.papers.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	summaries := make([]paperSummary, 0, len(papers))
	for _, p := range papers {
		summary := paperSummary{
			ID:        p.ID,
			CreatedAt: p.CreatedAt.Format("2006-01-02 15:04:05"),
			Provider:  p.Provider,
			Level:     p.Level,
			Grade:     p.Grade,
			Subject:   p.Subject,
			Count:     len(p.Questions),
			Graded:    p.Graded,
		}
		if p.Graded && p.GradeResult != nil {
			summary.Score = p.GradeResult.TotalScore
			summary.MaxScore = p.GradeResult.MaxScore
		}
		summaries = append(summaries, summary)
	}
	writeJSON(w, http.StatusOK, map[string]any{"papers": summaries})
}

// HandlePaperGet is the GET /api/papers/{id} endpoint.
func (s *Server) HandlePaperGet(w http.ResponseWriter, r *http.Request) {
	id := paperIDFromPath(r)
	if id == "" {
		writeError(w, http.StatusBadRequest, "缺少卷子 ID")
		return
	}
	paper, err := s.papers.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, paper)
}

// HandlePaperDelete is the DELETE /api/papers/{id} endpoint.
func (s *Server) HandlePaperDelete(w http.ResponseWriter, r *http.Request) {
	id := paperIDFromPath(r)
	if id == "" {
		writeError(w, http.StatusBadRequest, "缺少卷子 ID")
		return
	}
	if err := s.papers.Delete(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// paperIDFromPath extracts the id segment from /api/papers/{id}.
func paperIDFromPath(r *http.Request) string {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/papers/"), "/")
	return parts[0]
}
