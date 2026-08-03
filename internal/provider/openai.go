package provider

import (
	"quiz-generator/internal/config"
)

// OpenAI uses the official chat-completions protocol.
func OpenAI(cfg config.ProviderConfig) Provider {
	return newOpenAICompatible("openai", cfg, "")
}
