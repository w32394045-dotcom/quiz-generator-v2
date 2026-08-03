package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// ProviderConfig holds credentials and model settings for one AI provider.
type ProviderConfig struct {
	APIKey          string `json:"api_key"`
	BaseURL         string `json:"base_url"`
	Model           string `json:"model"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"` // DeepSeek 思考强度: low/high/xhigh/max，空=关闭
}

// Config is the top-level application configuration.
type Config struct {
	Server    ServerConfig              `json:"server"`
	Providers map[string]ProviderConfig `json:"providers"`
	Tavily    TavilyConfig              `json:"tavily"`
	Agent     AgentConfig               `json:"agent"`
}

// AgentConfig 控制 agentic review 工作流（精致模式/快速模式）。
type AgentConfig struct {
	GenMode           string `json:"gen_mode"`             // quick / refined
	GradeMode         string `json:"grade_mode"`           // quick / refined
	GenReviewRounds   int    `json:"gen_review_rounds"`    // 2-20
	GradeReviewRounds int    `json:"grade_review_rounds"`  // 2-20
	GenMemoryTokens   int    `json:"gen_memory_tokens"`    // 500-10000
	GradeMemoryTokens int    `json:"grade_memory_tokens"`  // 500-10000
	AutoExamMode      bool   `json:"auto_exam_mode"`       // 全 AI 出卷
}

type ServerConfig struct {
	Port int    `json:"port"`
	Addr string `json:"addr,omitempty"` // 监听地址（如 "0.0.0.0:8080" 局域网可访问），空=仅本机
}

type TavilyConfig struct {
	APIKey     string `json:"api_key"`
	BaseURL    string `json:"base_url"`
	MaxResults int    `json:"max_results"`
}

// envOverrides maps config keys to their environment variable names.
var envOverrides = map[string]string{
	"deepseek.api_key":          "DEEPSEEK_API_KEY",
	"deepseek.base_url":         "DEEPSEEK_BASE_URL",
	"deepseek.model":            "DEEPSEEK_MODEL",
	"deepseek.reasoning_effort": "DEEPSEEK_REASONING",
	"openai.api_key":   "OPENAI_API_KEY",
	"openai.base_url":  "OPENAI_BASE_URL",
	"openai.model":     "OPENAI_MODEL",
	"gemini.api_key":   "GEMINI_API_KEY",
	"gemini.base_url":  "GEMINI_BASE_URL",
	"gemini.model":     "GEMINI_MODEL",
	"claude.api_key":   "CLAUDE_API_KEY",
	"claude.base_url":  "CLAUDE_BASE_URL",
	"claude.model":     "CLAUDE_MODEL",
	"tavily.api_key":   "TAVILY_API_KEY",
	"tavily.base_url":  "TAVILY_BASE_URL",
}

// Load reads config.json (or the path in QUIZ_CONFIG), then overlays
// environment variables. Missing file falls back to defaults so the
// server can still boot for frontend/health checks.
func Load(path string) (*Config, error) {
	if path == "" {
		path = os.Getenv("QUIZ_CONFIG")
	}
	if path == "" {
		path = "config.json"
	}

	cfg := defaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return applyEnv(cfg), nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Tavily.MaxResults <= 0 {
		cfg.Tavily.MaxResults = 5
	}
	// Agent 配置兜底
	if cfg.Agent.GenMode == "" {
		cfg.Agent.GenMode = "quick"
	}
	if cfg.Agent.GradeMode == "" {
		cfg.Agent.GradeMode = "quick"
	}
	if cfg.Agent.GenReviewRounds < 2 {
		cfg.Agent.GenReviewRounds = 3
	}
	if cfg.Agent.GradeReviewRounds < 2 {
		cfg.Agent.GradeReviewRounds = 2
	}
	if cfg.Agent.GenMemoryTokens < 500 {
		cfg.Agent.GenMemoryTokens = 3000
	}
	if cfg.Agent.GradeMemoryTokens < 500 {
		cfg.Agent.GradeMemoryTokens = 3000
	}
	return applyEnv(cfg), nil
}

func defaultConfig() *Config {
	return &Config{
		Server: ServerConfig{Port: 8080},
		Providers: map[string]ProviderConfig{
			"deepseek": {BaseURL: "https://api.deepseek.com", Model: "deepseek-v4-pro"},
			"openai":   {BaseURL: "https://api.openai.com/v1", Model: "gpt-4o"},
			"gemini":   {BaseURL: "https://generativelanguage.googleapis.com/v1beta", Model: "gemini-2.5-pro"},
			"claude":   {BaseURL: "https://api.anthropic.com", Model: "claude-sonnet-4-5-20250901"},
		},
		Tavily: TavilyConfig{BaseURL: "https://api.tavily.com", MaxResults: 5},
		Agent: AgentConfig{
			GenMode:           "quick",
			GradeMode:         "quick",
			GenReviewRounds:   3,
			GradeReviewRounds: 2,
			GenMemoryTokens:   3000,
			GradeMemoryTokens: 3000,
			AutoExamMode:      false,
		},
	}
}

// Save persists the config to path (default config.json).
func (c *Config) Save(path string) error {
	if path == "" {
		path = "config.json"
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func applyEnv(cfg *Config) *Config {
	for key, env := range envOverrides {
		val := strings.TrimSpace(os.Getenv(env))
		if val == "" {
			continue
		}
		parts := strings.SplitN(key, ".", 2)
		if len(parts) != 2 {
			continue
		}
		pc, ok := cfg.Providers[parts[0]]
		if !ok {
			continue
		}
		switch parts[1] {
		case "api_key":
			pc.APIKey = val
		case "base_url":
			pc.BaseURL = val
		case "model":
			pc.Model = val
		case "reasoning_effort":
			pc.ReasoningEffort = val
		}
		cfg.Providers[parts[0]] = pc
	}
	if v := strings.TrimSpace(os.Getenv("TAVILY_API_KEY")); v != "" {
		cfg.Tavily.APIKey = v
	}
	return cfg
}
