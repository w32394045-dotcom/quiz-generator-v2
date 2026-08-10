package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// sseIdleTimeout 是流式接收的"活动检测"间隔：只要在这个时间内收到过
// 任何数据（或事件行），就认为模型仍在正常输出，继续等待。无总超时上限。
const sseIdleTimeout = 60 * time.Second

// readSSE 读取 Server-Sent Events 流（data: 行），对每条 data 调用 onData。
// 活动检测只从"第一个数据行"开始计时：思考模式/服务端排队时模型可能
// 几十秒到几分钟才吐第一个字节，此时报"输出中断"会误杀正常请求
// （此前 60s idle 从连接建立起就计时，正是"连接 AI 特别慢/老失败"的元凶）。
// 流开始后，每收到一行都会重置活动计时；超过 sseIdleTimeout 无数据视为卡死。
func readSSE(ctx context.Context, r io.Reader, idle time.Duration, onData func(string) error) error {
	lines := make(chan string, 16)
	done := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024) // 容忍超长行
		for sc.Scan() {
			select {
			case lines <- sc.Text():
			case <-ctx.Done():
				return
			}
		}
		done <- sc.Err()
	}()

	// 首包前 timerCh 为 nil：nil channel 在 select 中永不就绪，故只等
	// lines/done/ctx；收到第一个数据行后才创建 idle 计时器并启用检测。
	var timer *time.Timer
	var timerCh <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	// handle processes one line; returns stop=true on [DONE].
	handle := func(line string) (bool, error) {
		if timer != nil {
			resetTimer(timer, idle)
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, ":") {
			return false, nil
		}
		if strings.HasPrefix(trimmed, "data:") {
			data := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
			if data == "[DONE]" {
				return true, nil
			}
			// 首个数据行到达 → 流已开始，从此启用活动检测
			if timer == nil {
				timer = time.NewTimer(idle)
				timerCh = timer.C
			}
			return false, onData(data)
		}
		// 其他行（event:、id: 等）只刷新活动计时，不处理
		return false, nil
	}

	for {
		select {
		case line := <-lines:
			stop, err := handle(line)
			if err != nil {
				return err
			}
			if stop {
				return nil
			}
		case err := <-done:
			// 读者已结束：排空通道里尚未处理的行再返回，避免丢数据
			for {
				select {
				case line := <-lines:
					stop, err := handle(line)
					if err != nil {
						return err
					}
					if stop {
						return nil
					}
				default:
					return err
				}
			}
		case <-ctx.Done():
			return ctx.Err()
		case <-timerCh:
			return fmt.Errorf("模型输出中断（超过 %s 未收到数据，可能已卡死）", idle)
		}
	}
}

// resetTimer safely resets a timer that may have already fired.
func resetTimer(t *time.Timer, d time.Duration) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
	t.Reset(d)
}

// ParseQuizJSON converts raw model output into a QuizResponse.
// It tolerates markdown code fences, stray text around the JSON, and
// single-backslash LaTeX (e.g. \frac) that breaks JSON escaping.
func ParseQuizJSON(raw string) (*QuizResponse, error) {
	raw = strings.TrimSpace(raw)
	raw = stripFence(raw)
	// 数学题常见：AI 输出单反斜杠 LaTeX。必须在解析前修复——
	// 有些 \x 在 JSON 里是"合法"转义（如 \f=\frac、\b=\textbf），
	// 不会报错但会把公式悄悄破坏成乱码。
	fixed := fixLatexEscapes(raw)

	var out QuizResponse
	if err := json.Unmarshal([]byte(fixed), &out); err == nil {
		return normalize(&out), nil
	}

	// Fallback: extract the first balanced { ... } object.
	if start := strings.Index(fixed, "{"); start >= 0 {
		depth := 0
		inStr := false
		var esc bool
		for i := start; i < len(fixed); i++ {
			c := fixed[i]
			if inStr {
				if esc {
					esc = false
					continue
				}
				if c == '\\' {
					esc = true
					continue
				}
				if c == '"' {
					inStr = false
				}
				continue
			}
			switch c {
			case '"':
				inStr = true
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					segment := fixed[start : i+1]
					if err := json.Unmarshal([]byte(segment), &out); err == nil {
						return normalize(&out), nil
					}
					return nil, fmt.Errorf("响应中包含无法解析的 JSON%s: %s", truncateHint(raw), truncate(raw, 200))
				}
			}
		}
	}
	return nil, fmt.Errorf("AI 返回的不是有效 JSON%s: %s", truncateHint(raw), truncate(raw, 300))
}

// ParseGradeJSON converts raw model output into a GradeResult.
// Accepts either {"result": {...}} or a bare result object.
func ParseGradeJSON(raw string) (*GradeResult, error) {
	raw = strings.TrimSpace(raw)
	raw = stripFence(raw)

	raw = fixLatexEscapes(raw)

	var gr GradeResponse
	if err := json.Unmarshal([]byte(raw), &gr); err == nil && len(gr.Result.Items) > 0 {
		return &gr.Result, nil
	}
	var bare GradeResult
	if err := json.Unmarshal([]byte(raw), &bare); err == nil && len(bare.Items) > 0 {
		return &bare, nil
	}
	return nil, fmt.Errorf("AI 批改结果不是有效 JSON%s: %s", truncateHint(raw), truncate(raw, 300))
}

// retryable reports whether an error is worth retrying (timeouts, network
// issues, empty/parse failures) vs a hard failure (auth, validation).
func retryable(err error) bool {
	if err == nil {
		return true
	}
	msg := err.Error()
	for _, hard := range []string{"未配置", "HTTP 400", "HTTP 401", "HTTP 403", "HTTP 404", "HTTP 405", "HTTP 422", "HTTP 500"} {
		if strings.Contains(msg, hard) {
			return false
		}
	}
	return true
}

// stripFence removes a surrounding ```json ... ``` markdown fence.
func stripFence(raw string) string {
	if strings.HasPrefix(raw, "```") {
		raw = strings.TrimPrefix(raw, "```")
		raw = strings.TrimPrefix(strings.TrimPrefix(raw, "json"), "JSON")
		if i := strings.Index(raw, "```"); i >= 0 {
			raw = raw[:i]
		}
		raw = strings.TrimSpace(raw)
	}
	return raw
}

// fixLatexEscapes repairs backslash escapes that are valid LaTeX but invalid
// JSON: AI 数学题输出常带单反斜杠 LaTeX 命令（\ln、\frac、\sqrt、\begin 等），
// 在 JSON 字符串里 "\l" 等是非法的。合法 JSON 转义（\" \\ \/ \n \r \t \uXXXX）
// 原样保留，其余 "\x" 补成 "\\x"。\b（退格）与 \f（换页）虽在 JSON 合法，
// 但 \frac / \textbf 等 LaTeX 命令更常见，故一并修复。
func fixLatexEscapes(raw string) string {
	if !strings.Contains(raw, `\`) {
		return raw
	}
	var sb strings.Builder
	sb.Grow(len(raw) + 16)
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '\\' || i+1 >= len(raw) {
			sb.WriteByte(c)
			continue
		}
		next := raw[i+1]
		switch next {
		case '"', '\\', '/', 'n', 'r', 't':
			sb.WriteByte(c)
			sb.WriteByte(next)
			i++
		case 'u':
			// \uXXXX — 完整 4 位 hex 才按合法转义保留
			if i+5 < len(raw) && isHex(raw[i+2]) && isHex(raw[i+3]) && isHex(raw[i+4]) && isHex(raw[i+5]) {
				sb.WriteString(raw[i : i+6])
				i += 5
			} else {
				sb.WriteString(`\\`)
				sb.WriteByte(next)
				i++
			}
		default:
			// LaTeX 命令或杂散反斜杠 → 转义反斜杠
			sb.WriteString(`\\`)
			sb.WriteByte(next)
			i++
		}
	}
	return sb.String()
}

func isHex(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

// truncateHint adds a hint when the output looks truncated (JSON 中途被截断，
// 常见于题目过多/过长超过 max_tokens，DeepSeek 文档亦提醒过此问题)。
func truncateHint(raw string) string {
	t := strings.TrimSpace(raw)
	if t == "" {
		return ""
	}
	if !strings.HasSuffix(t, "}") {
		return "（输出可能被截断，建议减少题目数量或缩短自定义要求后重试）"
	}
	// 花括号未闭合也是截断特征
	open := strings.Count(t, "{")
	close := strings.Count(t, "}")
	if close < open {
		return "（输出可能被截断，建议减少题目数量或缩短自定义要求后重试）"
	}
	return ""
}

// normalize fills in defaults and fixes common shape issues.
func normalize(resp *QuizResponse) *QuizResponse {
	if resp == nil {
		return resp
	}
	// 整套试卷模式：展平 sections 为全局编号的 questions（sections 保留用于前端渲染）。
	if len(resp.Questions) == 0 && len(resp.Sections) > 0 {
		var flat []Question
		id := 1
		for _, sec := range resp.Sections {
			for _, q := range sec.Questions {
				q.ID = id
				id++
				flat = append(flat, q)
			}
		}
		resp.Questions = flat
	}
	// Some models return the array directly instead of {"questions": [...]}.
	if len(resp.Questions) == 0 {
		var direct []Question
		if data, err := json.Marshal(resp); err == nil {
			_ = json.Unmarshal(data, &direct)
			if len(direct) > 0 {
				return normalize(&QuizResponse{Questions: direct})
			}
		}
	}
	for i := range resp.Questions {
		q := &resp.Questions[i]
		if q.ID == 0 {
			q.ID = i + 1
		}
		switch q.Type {
		case "single", "multiple", "judge":
			q.Type = "choice"
		case "blank":
			q.Type = "fill"
		case "问答", "主观", "简答":
			q.Type = "essay"
		case "graph", "geometry", "diagram":
			q.Type = "image"
		}
		if q.Options == nil {
			q.Options = []string{}
		}
	}
	return resp
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
