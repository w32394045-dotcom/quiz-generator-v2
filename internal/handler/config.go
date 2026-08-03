package handler

import (
	"net/http"
	"strings"
)

type providerInfo struct {
	Name            string   `json:"name"`
	Label           string   `json:"label"`
	Configured      bool     `json:"configured"`
	KeyTail         string   `json:"key_tail,omitempty"` // 已配置 Key 的末 4 位，便于核对
	Model           string   `json:"model"`
	BaseURL         string   `json:"base_url"`
	ReasoningEffort string   `json:"reasoning_effort,omitempty"` // DeepSeek 当前思考强度
	QuestionTypes   []string `json:"question_types"`
}

// keyTail returns the last 4 chars of a key for display verification.
func keyTail(key string) string {
	if len(key) <= 4 {
		return key
	}
	return key[len(key)-4:]
}

// validateAPIKey rejects values that are obviously not API keys
// (e.g. URLs accidentally pasted into the key field).
func validateAPIKey(k string) string {
	if strings.Contains(k, "://") {
		return "API Key 不能是 URL（含 ://），请检查是否填错了输入框"
	}
	if strings.ContainsAny(k, " \t\r\n") {
		return "API Key 不能包含空格"
	}
	return ""
}

type providersResponse struct {
	Providers []providerInfo `json:"providers"`
	Tavily    bool           `json:"tavily"`
}

var providerLabels = map[string]string{
	"deepseek": "DeepSeek",
	"openai":   "OpenAI",
	"gemini":   "Gemini",
	"claude":   "Claude",
}

// HandleProviders is the GET /api/config/providers endpoint.
// It never exposes API keys, only availability.
func (s *Server) HandleProviders(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	resp := providersResponse{Tavily: s.tavily.Available()}
	for name, p := range s.providers {
		cfg := s.cfg.Providers[name]
		info := providerInfo{
			Name:            p.Name(),
			Label:           providerLabels[p.Name()],
			Configured:      cfg.APIKey != "",
			Model:           cfg.Model,
			BaseURL:         cfg.BaseURL,
			ReasoningEffort: cfg.ReasoningEffort,
			QuestionTypes:   []string{"choice", "fill", "essay", "mixed"},
		}
		if info.Configured {
			info.KeyTail = keyTail(cfg.APIKey)
		}
		resp.Providers = append(resp.Providers, info)
	}
	writeJSON(w, http.StatusOK, resp)
}
