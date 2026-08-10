package handler

import (
	"net/http"
	"sync"

	"quiz-generator/internal/agent"
	"quiz-generator/internal/config"
	"quiz-generator/internal/provider"
	"quiz-generator/internal/search"
	"quiz-generator/internal/store"
)

// Server holds the shared dependencies for all HTTP handlers.
type Server struct {
	mu         sync.RWMutex // guards cfg/providers/tavily (settings hot-reload)
	cfg        *config.Config
	configPath string
	providers  map[string]provider.Provider
	tavily     *search.Client
	papers     *store.Store
	chats      *store.ChatStore
	memories   map[string]*agent.Memory // gen / grade 经验文件（多用户共享）
	recorders  *agent.ProgressRegistry  // 生成/批改实时进度（按用户分桶）
}

func NewServer(cfg *config.Config, configPath string, providers map[string]provider.Provider, tavily *search.Client, papers *store.Store, chats *store.ChatStore, memories map[string]*agent.Memory, recorders *agent.ProgressRegistry) *Server {
	return &Server{
		cfg:        cfg,
		configPath: configPath,
		providers:  providers,
		tavily:     tavily,
		papers:     papers,
		chats:      chats,
		memories:   memories,
		recorders:  recorders,
	}
}

// userID 从请求头提取用户标识（前端 localStorage 生成的浏览器 ID）。
// 无标识（老客户端/curl）归 "default"，与历史行为兼容。
func userID(r *http.Request) string {
	if id := r.Header.Get("X-User-Id"); id != "" {
		return id
	}
	return "default"
}

// recorderFor 返回当前请求用户的任务进度记录器。
func (s *Server) recorderFor(r *http.Request) *agent.ProgressRecorder {
	return s.recorders.For(userID(r))
}

// HandleHealth is the GET /api/health endpoint.
func (s *Server) HandleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
	})
}
