package provider

import (
	"quiz-generator/internal/config"
)

// DeepSeek uses the OpenAI-compatible protocol. Thinking mode is optional:
// when reasoningEffort is set (e.g. "low"/"high"/"max"), the request enables
// thinking and sampling parameters are dropped (per DeepSeek docs).
func DeepSeek(cfg config.ProviderConfig, reasoningEffort string) Provider {
	return newOpenAICompatible("deepseek", cfg, reasoningEffort)
}
