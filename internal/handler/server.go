package handler

import (
	"net/http"
	"sync"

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
}

func NewServer(cfg *config.Config, configPath string, providers map[string]provider.Provider, tavily *search.Client, papers *store.Store, chats *store.ChatStore) *Server {
	return &Server{
		cfg:        cfg,
		configPath: configPath,
		providers:  providers,
		tavily:     tavily,
		papers:     papers,
		chats:      chats,
	}
}

// HandleHealth is the GET /api/health endpoint.
func (s *Server) HandleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
	})
}
