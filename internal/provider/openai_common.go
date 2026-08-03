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

// openaiCompatible implements the shared chat-completions protocol used by
// OpenAI itself and DeepSeek.
type openaiCompatible struct {
	name    string
	cfg     config.ProviderConfig
	http    *http.Client
	reasoning string // DeepSeek thinking effort; empty = disabled
}

func newOpenAICompatible(name string, cfg config.ProviderConfig, reasoning string) *openaiCompatible {
	return &openaiCompatible{
		name:      name,
		cfg:       cfg,
		// 无总超时上限：流式接收由 readSSE 的 60s 活动检测兜底，
		// 只要模型还在输出就一直等（思考模式 + 长试卷可能耗时数分钟）。
		http:      &http.Client{Timeout: 0},
		reasoning: reasoning,
	}
}

func (p *openaiCompatible) Name() string { return p.name }

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model           string        `json:"model"`
	Messages        []chatMessage `json:"messages"`
	Temperature     *float64      `json:"temperature,omitempty"`
	TopP            *float64      `json:"top_p,omitempty"`
	ResponseFormat  any           `json:"response_format,omitempty"`
	MaxTokens       int           `json:"max_tokens,omitempty"`
	Thinking        any           `json:"thinking,omitempty"`
	ReasoningEffort string        `json:"reasoning_effort,omitempty"`
	Stream          bool          `json:"stream,omitempty"`
}

// chatStreamChunk is one SSE chunk of a streaming chat completion.
// 兼容两种块：delta.content（常规流式）与 message.content
// （部分实现/思考模式把最终答案放在结尾的完整 message 块里）。
type chatStreamChunk struct {
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"` // DeepSeek 思考模式思维链
		} `json:"delta"`
		Message *struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"message"`
	} `json:"choices"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (p *openaiCompatible) GenerateQuiz(ctx context.Context, req *QuizRequest) (*QuizResponse, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt > 0 {
			log.Printf("[%s] 出题重试 %d/2（上次错误: %v）", p.name, attempt, lastErr)
		}
		text, err := p.chat(ctx, SystemPrompt, BuildUser(req))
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

func (p *openaiCompatible) GradeQuiz(ctx context.Context, req *GradeRequest) (*GradeResult, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt > 0 {
			log.Printf("[%s] 批改重试 %d/2（上次错误: %v）", p.name, attempt, lastErr)
		}
		text, err := p.chat(ctx, GradeSystemPrompt, BuildGradeUser(req))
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

// chat runs one turn of the chat-completions protocol and returns the text.
// Streaming: 无总超时上限，由 readSSE 的 60s 活动检测判断模型是否卡死。
func (p *openaiCompatible) chat(ctx context.Context, system, user string) (string, error) {
	var sb strings.Builder
	err := p.chatStream(ctx, []chatMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}, true, p.cfg.Model, p.reasoning, nil, nil, func(d string) {
		sb.WriteString(d)
	}, nil)
	if err != nil {
		return "", err
	}
	if sb.Len() == 0 {
		return "", fmt.Errorf("%s: 返回内容为空", p.name)
	}
	return sb.String(), nil
}

// chatStream 发送流式 chat-completions 请求。
// forceJSON=true 时带 response_format json_object（出题/批改用）；
// false 用于自由聊天。无 max_tokens 上限。
func (p *openaiCompatible) chatStream(ctx context.Context, msgs []chatMessage, forceJSON bool, model, reasoning string, temperature, topP *float64, onDelta, onReasoning func(string)) error {
	if p.cfg.APIKey == "" {
		return fmt.Errorf("%s API key 未配置", p.name)
	}
	if model == "" {
		model = p.cfg.Model
	}

	body := chatRequest{
		Model:    model,
		Messages: msgs,
		Stream:   true,
		TopP:     topP,
	}
	if forceJSON {
		body.ResponseFormat = map[string]string{"type": "json_object"}
	}
	temp := 0.7
	if temperature != nil {
		temp = *temperature
	}
	body.Temperature = &temp
	if reasoning != "" {
		// DeepSeek thinking mode: sampling params are ignored server-side.
		body.Temperature = nil
		body.TopP = nil
		body.Thinking = map[string]string{"type": "enabled"}
		body.ReasoningEffort = reasoning
	}

	payload, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return fmt.Errorf("%s: %w", p.name, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		var errResp chatResponse
		msg := string(data)
		if json.Unmarshal(data, &errResp) == nil && errResp.Error != nil {
			msg = errResp.Error.Message
		}
		return fmt.Errorf("%s: HTTP %d: %s", p.name, resp.StatusCode, msg)
	}

	return readSSE(ctx, resp.Body, sseIdleTimeout, func(data string) error {
		var chunk chatStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return nil // 忽略无法解析的块（如 usage 块）
		}
		if len(chunk.Choices) > 0 {
			if onReasoning != nil && chunk.Choices[0].Delta.ReasoningContent != "" {
				onReasoning(chunk.Choices[0].Delta.ReasoningContent)
			}
			if onDelta != nil {
				onDelta(chunk.Choices[0].Delta.Content)
				if msg := chunk.Choices[0].Message; msg != nil {
					onDelta(msg.Content)
					if onReasoning != nil && msg.ReasoningContent != "" {
						onReasoning(msg.ReasoningContent)
					}
				}
			}
		}
		return nil
	})
}

// JSONChat 单轮强制 JSON 输出（agent 编排器主模型调用）。
func (p *openaiCompatible) JSONChat(ctx context.Context, system, user string) (string, error) {
	return p.chat(ctx, system, user)
}

// JSONChatStream 强制 JSON 输出 + 实时流回调（agent 终端显示"吐出来的"内容）。
// onCot 可选：接收思考模式的思维链（reasoning_content）。
func (p *openaiCompatible) JSONChatStream(ctx context.Context, system, user string, onDelta, onCot func(string)) (string, error) {
	var sb strings.Builder
	err := p.chatStream(ctx, []chatMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}, true, p.cfg.Model, p.reasoning, nil, nil, func(d string) {
		sb.WriteString(d)
		if onDelta != nil {
			onDelta(d)
		}
	}, onCot)
	if err != nil {
		return "", err
	}
	if sb.Len() == 0 {
		return "", fmt.Errorf("%s: 返回内容为空", p.name)
	}
	return sb.String(), nil
}

// ChatStream implements free-form streaming chat (no JSON enforcement).
func (p *openaiCompatible) ChatStream(ctx context.Context, messages []ChatMessage, system string, opts ChatOptions) error {
	msgs := make([]chatMessage, 0, len(messages)+1)
	if system != "" {
		msgs = append(msgs, chatMessage{Role: "system", Content: system})
	}
	for _, m := range messages {
		msgs = append(msgs, chatMessage{Role: m.Role, Content: m.Content})
	}
	return p.chatStream(ctx, msgs, false, opts.Model, opts.ReasoningEffort, opts.Temperature, opts.TopP, opts.OnDelta, nil)
}
