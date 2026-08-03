package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"quiz-generator/internal/store"
)

type chatSessionSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	MsgCount  int    `json:"msg_count"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
}

type chatSessionRequest struct {
	ID        string          `json:"id"` // 空 = 新建
	Title     string          `json:"title"`
	Provider  string          `json:"provider"`
	Model     string          `json:"model"`
	Reasoning string          `json:"reasoning_effort"`
	Temp      *float64        `json:"temperature"`
	TopP      *float64        `json:"top_p"`
	Messages  []store.ChatMsg `json:"messages"`
	PaperID   string          `json:"paper_id"`
}

// HandleChatSessionsList is GET /api/chat/sessions.
func (s *Server) HandleChatSessionsList(w http.ResponseWriter, r *http.Request) {
	sessions, err := s.chats.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]chatSessionSummary, 0, len(sessions))
	for _, sess := range sessions {
		out = append(out, chatSessionSummary{
			ID:        sess.ID,
			Title:     sess.Title,
			CreatedAt: sess.CreatedAt.Format("2006-01-02 15:04"),
			UpdatedAt: sess.UpdatedAt.Format("2006-01-02 15:04"),
			MsgCount:  len(sess.Messages),
			Provider:  sess.Provider,
			Model:     sess.Model,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

// HandleChatSessionGet is GET /api/chat/sessions/{id}.
func (s *Server) HandleChatSessionGet(w http.ResponseWriter, r *http.Request) {
	id := sessionIDFromPath(r)
	if id == "" {
		writeError(w, http.StatusBadRequest, "缺少会话 ID")
		return
	}
	sess, err := s.chats.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

// HandleChatSessionSave is POST /api/chat/sessions: 创建或更新会话。
func (s *Server) HandleChatSessionSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req chatSessionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON: "+err.Error())
		return
	}
	sess := &store.ChatSession{
		ID:        req.ID,
		Title:     req.Title,
		Provider:  req.Provider,
		Model:     req.Model,
		Reasoning: req.Reasoning,
		Temp:      req.Temp,
		TopP:      req.TopP,
		Messages:  req.Messages,
		PaperID:   req.PaperID,
	}
	if sess.Title == "" && len(sess.Messages) > 0 {
		// 标题取第一条用户消息前 20 字
		for _, m := range sess.Messages {
			if m.Role == "user" {
				t := []rune(m.Content)
				if len(t) > 20 {
					t = t[:20]
				}
				sess.Title = string(t)
				break
			}
		}
	}
	if err := s.chats.Save(sess); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": sess.ID, "title": sess.Title})
}

// HandleChatSessionDelete is DELETE /api/chat/sessions/{id}.
func (s *Server) HandleChatSessionDelete(w http.ResponseWriter, r *http.Request) {
	id := sessionIDFromPath(r)
	if id == "" {
		writeError(w, http.StatusBadRequest, "缺少会话 ID")
		return
	}
	if err := s.chats.Delete(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func sessionIDFromPath(r *http.Request) string {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/chat/sessions/"), "/")
	return parts[0]
}
