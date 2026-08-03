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
	ResponseMimeType string  `json:"responseMimeType"`
	Temperature      float64 `json:"temperature,omitempty"`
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
	if p.cfg.APIKey == "" {
		return "", fmt.Errorf("gemini API key 未配置")
	}

	body := geminiRequest{
		SystemInstruction: &geminiContent{Parts: []geminiPart{{Text: system}}},
		Contents: []geminiContent{
			{Role: "user", Parts: []geminiPart{{Text: user}}},
		},
		GenerationConfig: &geminiGenCfg{
			ResponseMimeType: "application/json",
			Temperature:      0.7,
			// 不设 maxOutputTokens：让模型用满输出上限，避免长试卷被截断
		},
	}
	payload, _ := json.Marshal(body)

	url := p.cfg.BaseURL + "/models/" + p.cfg.Model + ":streamGenerateContent?alt=sse&key=" + p.cfg.APIKey
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("gemini: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		var errResp geminiResponse
		msg := string(data)
		if json.Unmarshal(data, &errResp) == nil && errResp.Error != nil {
			msg = errResp.Error.Message
		}
		return "", fmt.Errorf("gemini: HTTP %d: %s", resp.StatusCode, msg)
	}

	var sb strings.Builder
	if err := readSSE(ctx, resp.Body, sseIdleTimeout, func(data string) error {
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
				sb.WriteString(pt.Text)
			}
		}
		return nil
	}); err != nil {
		return "", fmt.Errorf("gemini: %w", err)
	}
	if sb.Len() == 0 {
		return "", fmt.Errorf("gemini: 返回内容为空")
	}
	return sb.String(), nil
}
