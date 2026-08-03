package handler

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"quiz-generator/internal/config"
	"quiz-generator/internal/provider"
	"quiz-generator/internal/search"
)

// providerSettings mirrors config.ProviderConfig; nil APIKey means "keep",
// "" clears the key, any other value replaces it. Same semantics for
// ReasoningEffort ("" = 关闭思考模式).
type providerSettings struct {
	APIKey          *string `json:"api_key"`
	Model           string  `json:"model"`
	BaseURL         string  `json:"base_url"`
	ReasoningEffort *string `json:"reasoning_effort"`
}

// validEfforts are the DeepSeek thinking strengths.
// UI 只提供 关闭/high/max；low/xhigh 为兼容历史配置保留（xhigh 在 Pro 上等效 max）。
var validEfforts = map[string]bool{"low": true, "high": true, "xhigh": true, "max": true}

type tavilySettings struct {
	APIKey *string `json:"api_key"`
}

type settingsRequest struct {
	Providers map[string]providerSettings `json:"providers"`
	Tavily    *tavilySettings             `json:"tavily"`
	Agent     *agentSettings              `json:"agent,omitempty"`
}

// agentSettings 精致/快速模式与 memory 配置（*string 语义同 APIKey）。
type agentSettings struct {
	GenMode           *string `json:"gen_mode"`
	GradeMode         *string `json:"grade_mode"`
	GenReviewRounds   *int    `json:"gen_review_rounds"`
	GradeReviewRounds *int    `json:"grade_review_rounds"`
	GenMemoryTokens   *int    `json:"gen_memory_tokens"`
	GradeMemoryTokens *int    `json:"grade_memory_tokens"`
	AutoExamMode      *bool   `json:"auto_exam_mode"`
}

// HandleSettings is the PUT /api/config/providers endpoint: updates keys /
// models / base URLs in memory and persists them to config.json, then
// rebuilds provider instances. Returns the fresh provider list.
func (s *Server) HandleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req settingsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON: "+err.Error())
		return
	}

	// 先校验所有 Key，拒绝明显误填的值（如把 URL 填进 Key 框）。
	for name, ps := range req.Providers {
		if ps.APIKey != nil && *ps.APIKey != "" {
			if msg := validateAPIKey(*ps.APIKey); msg != "" {
				writeError(w, http.StatusBadRequest, providerLabels[name]+": "+msg)
				return
			}
		}
	}
	if req.Tavily != nil && req.Tavily.APIKey != nil && *req.Tavily.APIKey != "" {
		if msg := validateAPIKey(*req.Tavily.APIKey); msg != "" {
			writeError(w, http.StatusBadRequest, "Tavily: "+msg)
			return
		}
	}
	// 校验思考强度取值
	for name, ps := range req.Providers {
		if ps.ReasoningEffort != nil && *ps.ReasoningEffort != "" && !validEfforts[*ps.ReasoningEffort] {
			writeError(w, http.StatusBadRequest, providerLabels[name]+": 思考强度只能是 low/high/xhigh/max 或关闭")
			return
		}
	}

	// 应用修改 + 落盘 + 热重建（持写锁期间不要调用任何会取读锁的函数，
	// 否则 Go RWMutex 会自锁死）。
	s.mu.Lock()
	for name, ps := range req.Providers {
		pc, ok := s.cfg.Providers[name]
		if !ok {
			continue
		}
		if ps.APIKey != nil {
			pc.APIKey = strings.TrimSpace(*ps.APIKey)
		}
		if ps.Model != "" {
			pc.Model = strings.TrimSpace(ps.Model)
		}
		if ps.BaseURL != "" {
			pc.BaseURL = strings.TrimSpace(ps.BaseURL)
		}
		if ps.ReasoningEffort != nil {
			pc.ReasoningEffort = strings.TrimSpace(*ps.ReasoningEffort)
		}
		s.cfg.Providers[name] = pc
	}
	if req.Tavily != nil && req.Tavily.APIKey != nil {
		s.cfg.Tavily.APIKey = strings.TrimSpace(*req.Tavily.APIKey)
	}
	// Agent 配置（精致/快速模式、轮数、memory 上限、全 AI 出卷）
	if req.Agent != nil {
		a := &s.cfg.Agent
		if req.Agent.GenMode != nil && (*req.Agent.GenMode == "quick" || *req.Agent.GenMode == "refined") {
			a.GenMode = *req.Agent.GenMode
		}
		if req.Agent.GradeMode != nil && (*req.Agent.GradeMode == "quick" || *req.Agent.GradeMode == "refined") {
			a.GradeMode = *req.Agent.GradeMode
		}
		if req.Agent.GenReviewRounds != nil {
			a.GenReviewRounds = clampInt(*req.Agent.GenReviewRounds, 2, 20)
		}
		if req.Agent.GradeReviewRounds != nil {
			a.GradeReviewRounds = clampInt(*req.Agent.GradeReviewRounds, 2, 20)
		}
		if req.Agent.GenMemoryTokens != nil {
			a.GenMemoryTokens = clampInt(*req.Agent.GenMemoryTokens, 500, 10000)
		}
		if req.Agent.GradeMemoryTokens != nil {
			a.GradeMemoryTokens = clampInt(*req.Agent.GradeMemoryTokens, 500, 10000)
		}
		if req.Agent.AutoExamMode != nil {
			a.AutoExamMode = *req.Agent.AutoExamMode
		}
		// 同步 memory 实例的上限
		if s.memories != nil {
			if s.memories["gen"] != nil {
				s.memories["gen"].SetLimit(a.GenMemoryTokens)
			}
			if s.memories["grade"] != nil {
				s.memories["grade"].SetLimit(a.GradeMemoryTokens)
			}
		}
	}

	saveErr := s.cfg.Save(s.configPath)
	if saveErr == nil {
		// 热重建：新 Key/模型立即生效，无需重启。
		s.providers = BuildProviders(s.cfg)
		s.tavily = search.NewClient(s.cfg.Tavily)
	}
	s.mu.Unlock()

	if saveErr != nil {
		writeError(w, http.StatusInternalServerError, "保存配置失败: "+saveErr.Error())
		return
	}
	log.Printf("[settings] 配置已更新并保存到 %s", s.configPath)
	s.HandleProviders(w, r)
}

// BuildProviders constructs all provider instances from config.
// Used at startup and after settings changes.
func BuildProviders(cfg *config.Config) map[string]provider.Provider {
	ds := cfg.Providers["deepseek"]
	return map[string]provider.Provider{
		"deepseek": provider.DeepSeek(ds, ds.ReasoningEffort),
		"openai":   provider.OpenAI(cfg.Providers["openai"]),
		"gemini":   provider.Gemini(cfg.Providers["gemini"]),
		"claude":   provider.Claude(cfg.Providers["claude"]),
	}
}

func clampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
