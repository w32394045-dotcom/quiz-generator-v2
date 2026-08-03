package handler

import (
	"net/http"
	"strings"

	"quiz-generator/internal/provider"
)

// HandleModels is the GET /api/models/{provider} endpoint: queries the
// provider's model list so the settings UI can offer a picker.
func (s *Server) HandleModels(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/models/")
	if name == "" || strings.Contains(name, "/") {
		writeError(w, http.StatusBadRequest, "无效的厂商名")
		return
	}

	s.mu.RLock()
	cfg, ok := s.cfg.Providers[name]
	s.mu.RUnlock()
	if !ok {
		writeError(w, http.StatusBadRequest, "未知厂商: "+name)
		return
	}

	models, err := provider.FetchModels(r.Context(), name, cfg)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": name, "models": models})
}
