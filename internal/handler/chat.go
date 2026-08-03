package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"quiz-generator/internal/provider"
	"quiz-generator/internal/search"
)

// DefaultChatSystem 聊天默认系统提示词（自由对话，不强制 JSON）。
const DefaultChatSystem = `你是 AI 学习助手，集成在 AI 出题系统中，帮助学生理解题目、巩固知识。
你可以用 LaTeX（$...$ 或 $$...$$）表达数学公式。
如果你看到用户贴了一道 JSON 格式的题目，请耐心讲解该题：分析题目考点、给出解题思路、必要时分步骤讲解，除非学生明确要求，不要直接给出最终答案。
回答风格温和、鼓励、有启发，语言简洁。`

type chatRequest struct {
	Provider        string                 `json:"provider"`
	Model           string                 `json:"model"`
	ReasoningEffort string                 `json:"reasoning_effort"`
	Temperature     *float64               `json:"temperature"`
	TopP            *float64               `json:"top_p"`
	UseSearch       bool                   `json:"use_search"`
	System          string                 `json:"system"` // 可选，覆盖默认
	Messages        []provider.ChatMessage `json:"messages"`
}

// HandleChat is POST /api/chat: 流式聊天，SSE 转发 AI 输出。
// 响应格式：
//
//	data: {"delta":"..."}
//	data: [DONE]
//	data: {"error":"..."}
func (s *Server) HandleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var creq chatRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&creq); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON: "+err.Error())
		return
	}
	if len(creq.Messages) == 0 {
		writeError(w, http.StatusBadRequest, "消息不能为空")
		return
	}

	s.mu.RLock()
	p, ok := s.providers[creq.Provider]
	tavily := s.tavily
	s.mu.RUnlock()
	if !ok {
		writeError(w, http.StatusBadRequest, "未知厂商: "+creq.Provider)
		return
	}

	// Tavily 联网增强：搜索最后一条用户消息，注入系统提示词。
	system := creq.System
	if system == "" {
		system = DefaultChatSystem
	}
	if creq.UseSearch && tavily.Available() {
		lastUser := ""
		for i := len(creq.Messages) - 1; i >= 0; i-- {
			if creq.Messages[i].Role == "user" {
				lastUser = creq.Messages[i].Content
				break
			}
		}
		if q := strings.TrimSpace(lastUser); q != "" {
			if len(q) > 120 {
				q = q[:120]
			}
			results, err := tavily.Search(r.Context(), q)
			if err != nil {
				log.Printf("[chat] tavily search failed: %v", err)
			} else if ctx := search.FormatResults(results); ctx != "" {
				system += "\n\n以下是联网搜索到的参考资料（回答时可以引用其中的事实）：\n" + ctx
			}
		}
	}

	// SSE 响应头
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "流式响应不支持")
		return
	}

	opts := provider.ChatOptions{
		Model:           creq.Model,
		ReasoningEffort: creq.ReasoningEffort,
		Temperature:     creq.Temperature,
		TopP:            creq.TopP,
		OnDelta: func(d string) {
			if d == "" {
				return
			}
			payload, _ := json.Marshal(map[string]string{"delta": d})
			fmt.Fprintf(w, "data: %s\n\n", payload)
			flusher.Flush()
		},
	}

	err := p.ChatStream(r.Context(), creq.Messages, system, opts)
	if err != nil {
		payload, _ := json.Marshal(map[string]string{"error": err.Error()})
		fmt.Fprintf(w, "data: %s\n\n", payload)
		flusher.Flush()
		return
	}
	fmt.Fprintf(w, "data: [DONE]\n\n")
	flusher.Flush()
}
