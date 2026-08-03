package handler

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"quiz-generator/internal/agent"
	"quiz-generator/internal/provider"
)

// memoryStatus 返回两个经验文件的状态。
type memoryStatus struct {
	Kind   string `json:"kind"`
	Tokens int    `json:"tokens"`
	Limit  int    `json:"limit"`
	Over   bool   `json:"over"`
}

// HandleMemoryStatus is GET /api/memory/status.
func (s *Server) HandleMemoryStatus(w http.ResponseWriter, r *http.Request) {
	gen, err := s.memories["gen"].Tokens()
	if err != nil {
		gen = 0
	}
	grade, err := s.memories["grade"].Tokens()
	if err != nil {
		grade = 0
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"gen": memoryStatus{
			Kind:   "gen",
			Tokens: gen,
			Limit:  s.memories["gen"].Limit(),
			Over:   gen > s.memories["gen"].Limit(),
		},
		"grade": memoryStatus{
			Kind:   "grade",
			Tokens: grade,
			Limit:  s.memories["grade"].Limit(),
			Over:   grade > s.memories["grade"].Limit(),
		},
	})
}

// HandleMemoryCompress is POST /api/memory/compress/{gen|grade}.
// 用当前默认模型把经验压缩到目标上限内（动态提示词注入目标值）。
func (s *Server) HandleMemoryCompress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	kind := strings.TrimPrefix(r.URL.Path, "/api/memory/compress/")
	mem, ok := s.memories[kind]
	if !ok {
		writeError(w, http.StatusBadRequest, "无效的经验类型: "+kind)
		return
	}
	content, err := mem.Read()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if strings.TrimSpace(content) == "" {
		writeError(w, http.StatusBadRequest, "经验文件为空，无需压缩")
		return
	}

	s.mu.RLock()
	p, ok := s.providers["deepseek"] // 压缩默认用 deepseek（若未配置则用第一个可用）
	if !ok {
		for _, pp := range s.providers {
			p = pp
			break
		}
	}
	model := ""
	if cfg, ok := s.cfg.Providers["deepseek"]; ok {
		model = cfg.Model
	}
	s.mu.RUnlock()
	if p == nil {
		writeError(w, http.StatusBadGateway, "没有可用的 AI 厂商，请先配置 API Key")
		return
	}

	label := "出题"
	if kind == "grade" {
		label = "批改"
	}
	limit := mem.Limit()
	system := fmt.Sprintf(`你是经验压缩专家。请把下面的%s经验文件压缩到 %d tokens 以内。
硬性规则：
- 保留全部原则与教训的要点，去掉冗余表述、示例细节与空行
- 同类条目合并为一条
- 不要丢失任何经验维度（难度/模糊性/重复性/题型问题等都要保留）
- 输出纯 Markdown，格式与原文结构一致，只输出压缩后的正文`, label, limit)
	user := fmt.Sprintf("当前经验文件（约 %d tokens）：\n\n%s", agent.TokenCount(content), content)

	var sb strings.Builder
	err = p.ChatStream(r.Context(), []provider.ChatMessage{{Role: "user", Content: user}}, system, provider.ChatOptions{
		Model:   model,
		OnDelta: func(d string) { sb.WriteString(d) },
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, "压缩失败: "+err.Error())
		return
	}
	compressed := strings.TrimSpace(sb.String())
	if compressed == "" || !strings.Contains(compressed, "#") {
		writeError(w, http.StatusBadGateway, "压缩输出异常，未修改文件")
		return
	}
	if i := strings.Index(compressed, "#"); i > 0 {
		compressed = compressed[i:]
	}
	if err := mem.Write(compressed); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	newTokens := agent.TokenCount(compressed)
	log.Printf("[memory] %s 压缩完成: %d → %d tokens（上限 %d）", kind, agent.TokenCount(content), newTokens, limit)
	writeJSON(w, http.StatusOK, map[string]any{
		"kind":     kind,
		"tokens":   newTokens,
		"limit":    limit,
		"over":     newTokens > limit,
		"compressed_at": time.Now().Format("2006-01-02 15:04:05"),
	})
}
