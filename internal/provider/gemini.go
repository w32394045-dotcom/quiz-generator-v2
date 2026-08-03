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

// Gemini uses the generateContent REST API with
// responseMimeType=application/json for structured output.
type gemini struct {
	cfg  config.ProviderConfig
	http *http.Client
}

func Gemini(cfg config.ProviderConfig) Provider {
	// 无总超时上限：流式接收由 readSSE 的 60s 活动检测兜底。
	return &gemini{cfg: cfg, http: &http.Client{Timeout: 0}}
}

func (p *gemini) Name() string { return "gemini" }

type geminiRequest struct {
	SystemInstruction *geminiContent `json:"system_instruction,omitempty"`
	Contents          []geminiContent `json:"contents"`
	GenerationConfig  *geminiGenCfg   `json:"generationConfig,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiGenCfg struct {
	ResponseMimeType string  `json:"responseMimeType,omitempty"`
	Temperature      float64 `json:"temperature,omitempty"`
	TopP             float64 `json:"topP,omitempty"`
	MaxOutputTokens  int     `json:"maxOutputTokens,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []geminiPart `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (p *gemini) GenerateQuiz(ctx context.Context, req *QuizRequest) (*QuizResponse, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt > 0 {
			log.Printf("[gemini] 出题重试 %d/2（上次错误: %v）", attempt, lastErr)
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

func (p *gemini) GradeQuiz(ctx context.Context, req *GradeRequest) (*GradeResult, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt > 0 {
			log.Printf("[gemini] 批改重试 %d/2（上次错误: %v）", attempt, lastErr)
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

// chat runs one streamGenerateContent call and returns the model's text.
// 流式接收，60s 活动检测兜底，无总超时上限。
func (p *gemini) chat(ctx context.Context, system, user string) (string, error) {
	var sb strings.Builder
	err := p.geminiStream(ctx, []geminiContent{
		{Role: "user", Parts: []geminiPart{{Text: user}}},
	}, &geminiContent{Parts: []geminiPart{{Text: system}}}, true, p.cfg.Model, nil, nil, func(d string) {
		sb.WriteString(d)
	})
	if err != nil {
		return "", err
	}
	if sb.Len() == 0 {
		return "", fmt.Errorf("gemini: 返回内容为空")
	}
	return sb.String(), nil
}

// geminiStream 发送流式 generateContent 请求。
// forceJSON=true 时带 responseMimeType application/json（出题/批改用）。
func (p *gemini) geminiStream(ctx context.Context, contents []geminiContent, system *geminiContent, forceJSON bool, model string, temperature, topP *float64, onDelta func(string)) error {
	if p.cfg.APIKey == "" {
		return fmt.Errorf("gemini API key 未配置")
	}
	if model == "" {
		model = p.cfg.Model
	}

	genCfg := &geminiGenCfg{}
	if forceJSON {
		genCfg.ResponseMimeType = "application/json"
	}
	temp := 0.7
	if temperature != nil {
		temp = *temperature
	}
	genCfg.Temperature = temp
	if topP != nil {
		genCfg.TopP = *topP
	}

	body := geminiRequest{
		SystemInstruction: system,
		Contents:          contents,
		GenerationConfig:  genCfg,
	}
	payload, _ := json.Marshal(body)

	url := p.cfg.BaseURL + "/models/" + model + ":streamGenerateContent?alt=sse&key=" + p.cfg.APIKey
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return fmt.Errorf("gemini: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		var errResp geminiResponse
		msg := string(data)
		if json.Unmarshal(data, &errResp) == nil && errResp.Error != nil {
			msg = errResp.Error.Message
		}
		return fmt.Errorf("gemini: HTTP %d: %s", resp.StatusCode, msg)
	}

	return readSSE(ctx, resp.Body, sseIdleTimeout, func(data string) error {
		var chunk struct {
			Candidates []struct {
				Content struct {
					Parts []geminiPart `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return nil
		}
		if len(chunk.Candidates) > 0 {
			for _, pt := range chunk.Candidates[0].Content.Parts {
				if onDelta != nil {
					onDelta(pt.Text)
				}
			}
		}
		return nil
	})
}

// JSONChat 单轮强制 JSON 输出（agent 编排器主模型调用）。
func (p *gemini) JSONChat(ctx context.Context, system, user string) (string, error) {
	return p.chat(ctx, system, user)
}

// JSONChatStream 强制 JSON 输出 + 实时流回调。
func (p *gemini) JSONChatStream(ctx context.Context, system, user string, onDelta, onCot func(string)) (string, error) {
	var sb strings.Builder
	err := p.geminiStream(ctx, []geminiContent{
		{Role: "user", Parts: []geminiPart{{Text: user}}},
	}, &geminiContent{Parts: []geminiPart{{Text: system}}}, true, p.cfg.Model, nil, nil, func(d string) {
		sb.WriteString(d)
		if onDelta != nil {
			onDelta(d)
		}
	})
	if err != nil {
		return "", err
	}
	if sb.Len() == 0 {
		return "", fmt.Errorf("gemini: 返回内容为空")
	}
	return sb.String(), nil
}

// ChatStream implements free-form streaming chat (no JSON enforcement).
func (p *gemini) ChatStream(ctx context.Context, messages []ChatMessage, system string, opts ChatOptions) error {
	contents := make([]geminiContent, 0, len(messages))
	for _, m := range messages {
		contents = append(contents, geminiContent{Role: m.Role, Parts: []geminiPart{{Text: m.Content}}})
	}
	var sys *geminiContent
	if system != "" {
		sys = &geminiContent{Parts: []geminiPart{{Text: system}}}
	}
	return p.geminiStream(ctx, contents, sys, false, opts.Model, opts.Temperature, opts.TopP, opts.OnDelta)
}
