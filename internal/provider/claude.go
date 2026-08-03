package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"quiz-generator/internal/config"
)

// Claude uses the Anthropic Messages API. JSON is enforced with an
// assistant prefill of "{" — the model continues the opening brace.
type claude struct {
	cfg  config.ProviderConfig
	http *http.Client
}

func Claude(cfg config.ProviderConfig) Provider {
	// 无总超时上限：流式接收由 readSSE 的 60s 活动检测兜底。
	return &claude{cfg: cfg, http: &http.Client{Timeout: 0}}
}

func (p *claude) Name() string { return "claude" }

type claudeMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type claudeRequest struct {
	Model       string          `json:"model"`
	MaxTokens   int             `json:"max_tokens"`
	System      string          `json:"system"`
	Messages    []claudeMessage `json:"messages"`
	Temperature *float64        `json:"temperature,omitempty"`
	Stream      bool            `json:"stream,omitempty"`
}

type claudeResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (p *claude) GenerateQuiz(ctx context.Context, req *QuizRequest) (*QuizResponse, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt > 0 {
			log.Printf("[claude] 出题重试 %d/2（上次错误: %v）", attempt, lastErr)
		}
		text, err := p.chat(ctx, SystemPrompt, BuildUser(req), `{"questions":`)
		if err != nil {
			if retryable(err) {
				lastErr = err
				continue
			}
			return nil, err
		}
		resp, err := ParseQuizJSON(text)
		if err != nil || resp == nil || len(resp.Questions) == 0 {
			if err == nil {
				err = fmt.Errorf("AI 返回的题目列表为空")
			}
			lastErr = err
			continue
		}
		return resp, nil
	}
	return nil, lastErr
}

func (p *claude) GradeQuiz(ctx context.Context, req *GradeRequest) (*GradeResult, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt > 0 {
			log.Printf("[claude] 批改重试 %d/2（上次错误: %v）", attempt, lastErr)
		}
		text, err := p.chat(ctx, GradeSystemPrompt, BuildGradeUser(req), `{"result":`)
		if err != nil {
			if retryable(err) {
				lastErr = err
				continue
			}
			return nil, err
		}
		gr, err := ParseGradeJSON(text)
		if err != nil || gr == nil || len(gr.Items) == 0 {
			if err == nil {
				err = fmt.Errorf("AI 返回的批改结果为空")
			}
			lastErr = err
			continue
		}
		return gr, nil
	}
	return nil, lastErr
}

// chat runs one Messages API turn (streaming). prefill continues the
// assistant reply so the model emits JSON instead of prose.
func (p *claude) chat(ctx context.Context, system, user, prefill string) (string, error) {
	var sb strings.Builder
	err := p.claudeStream(ctx, []claudeMessage{
		{Role: "user", Content: user},
		{Role: "assistant", Content: prefill},
	}, system, p.cfg.Model, nil, func(d string) {
		sb.WriteString(d)
	})
	if err != nil {
		return "", err
	}
	if sb.Len() == 0 {
		return "", fmt.Errorf("claude: 返回内容为空")
	}
	// Rejoin with the prefill so the JSON object is complete.
	return prefill + sb.String(), nil
}

// claudeStream 发送流式 Messages API 请求。prefill 由调用方决定
// （出题用 JSON 前缀，聊天不用）。
func (p *claude) claudeStream(ctx context.Context, msgs []claudeMessage, system, model string, temperature *float64, onDelta func(string)) error {
	if p.cfg.APIKey == "" {
		return fmt.Errorf("claude API key 未配置")
	}
	if model == "" {
		model = p.cfg.Model
	}

	temp := 0.7
	if temperature != nil {
		temp = *temperature
	}
	body := claudeRequest{
		Model:       model,
		MaxTokens:   64000, // Anthropic API 必填字段，设模型输出上限值≈无限制
		System:      system,
		Messages:    msgs,
		Temperature: &temp,
		Stream:      true,
	}
	payload, _ := json.Marshal(body)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+"/v1/messages", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.cfg.APIKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return fmt.Errorf("claude: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		var errResp claudeResponse
		msg := string(data)
		if json.Unmarshal(data, &errResp) == nil && errResp.Error != nil {
			msg = errResp.Error.Message
		}
		return fmt.Errorf("claude: HTTP %d: %s", resp.StatusCode, msg)
	}

	return readSSE(ctx, resp.Body, sseIdleTimeout, func(data string) error {
		var ev struct {
			Type  string `json:"type"`
			Delta struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return nil
		}
		switch ev.Type {
		case "content_block_delta":
			if ev.Delta.Type == "text_delta" && onDelta != nil {
				onDelta(ev.Delta.Text)
			}
		case "error":
			if ev.Error != nil {
				return fmt.Errorf("claude: %s", ev.Error.Message)
			}
		}
		return nil
	})
}

// JSONChat 单轮强制 JSON 输出（agent 编排器主模型调用）。
func (p *claude) JSONChat(ctx context.Context, system, user string) (string, error) {
	return p.chat(ctx, system, user, `{"questions":`)
}

// JSONChatStream 强制 JSON 输出 + 实时流回调。
func (p *claude) JSONChatStream(ctx context.Context, system, user string, onDelta, onCot func(string)) (string, error) {
	var sb strings.Builder
	err := p.claudeStream(ctx, []claudeMessage{
		{Role: "user", Content: user},
		{Role: "assistant", Content: `{"questions":`},
	}, system, p.cfg.Model, nil, func(d string) {
		sb.WriteString(d)
		if onDelta != nil {
			onDelta(d)
		}
	})
	if err != nil {
		return "", err
	}
	if sb.Len() == 0 {
		return "", fmt.Errorf("claude: 返回内容为空")
	}
	return `{"questions":` + sb.String(), nil
}

// ChatStream implements free-form streaming chat (no JSON prefill).
func (p *claude) ChatStream(ctx context.Context, messages []ChatMessage, system string, opts ChatOptions) error {
	msgs := make([]claudeMessage, 0, len(messages))
	for _, m := range messages {
		msgs = append(msgs, claudeMessage{Role: m.Role, Content: m.Content})
	}
	return p.claudeStream(ctx, msgs, system, opts.Model, opts.Temperature, opts.OnDelta)
}
