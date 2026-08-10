package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Memory 管理出题/批改的经验文件（memory/gen-memory.md / grade-memory.md）。
type Memory struct {
	mu    sync.Mutex // 序列化 读→改→写 全过程（多用户并发精致任务防止互相覆盖丢经验）
	dir   string     // memory 目录
	kind  string     // gen / grade
	limit int        // token 上限（500-10000）
}

func NewMemory(dir, kind string, limit int) *Memory {
	if dir == "" {
		dir = "memory"
	}
	return &Memory{dir: dir, kind: kind, limit: limit}
}

// Path 返回经验文件路径。
func (m *Memory) Path() string {
	return filepath.Join(m.dir, m.kind+"-memory.md")
}

// Read 读取经验文件内容（不存在时返回空串）。
func (m *Memory) Read() (string, error) {
	data, err := os.ReadFile(m.Path())
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(data), nil
}

// Write 写回经验文件（先建目录）。
func (m *Memory) Write(content string) error {
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(m.Path(), []byte(content), 0o644)
}

// TokenCount 粗略估算 token 数：中文按 1 字 ≈ 1.1 token（偏保守），其余按 3.5 字符/token。
// 偏保守估算保证超限时主动触发压缩，而非静默超限。
func TokenCount(s string) int {
	runes := []rune(s)
	han := 0
	for _, r := range runes {
		if r > 0x2E80 && r < 0xA000 { // CJK 范围（含扩展）
			han++
		}
	}
	other := len(runes) - han
	return int(float64(han)*1.1 + float64(other)*0.55 + 8) // +8 头部开销
}

// Tokens 返回当前文件 token 数。
func (m *Memory) Tokens() (int, error) {
	content, err := m.Read()
	if err != nil {
		return 0, err
	}
	return TokenCount(content), nil
}

// OverLimit 当前文件是否超限。
func (m *Memory) OverLimit() (bool, error) {
	t, err := m.Tokens()
	if err != nil {
		return false, err
	}
	return t > m.limit, nil
}

// Limit 返回上限。
func (m *Memory) Limit() int { return m.limit }

// SetLimit 更新上限。
func (m *Memory) SetLimit(limit int) { m.limit = limit }

// Lock/Unlock 供 updateMemory 的 读→改→写 全过程加锁，
// 防止多用户并发精致任务互相覆盖（共享经验文件，数据不隔离）。
func (m *Memory) Lock()   { m.mu.Lock() }
func (m *Memory) Unlock() { m.mu.Unlock() }

// BuildInjection 构建注入系统提示词的经验块（含保护约束）。
// memoryContent 为空时返回空串（不注入）。
func BuildInjection(kind, memoryContent string, maxTokens int) string {
	mc := strings.TrimSpace(memoryContent)
	if mc == "" {
		return ""
	}
	label := "出题"
	if kind == "grade" {
		label = "批改"
	}
	return fmt.Sprintf(`
以下是历史%s经验（生成与审查中积累的教训与原则，供参考但不可照搬）：
- 只记原则、模式与教训，不记具体题目的答案或内容
- 同一类问题只保留最新/最精炼的一条，新增同类经验要合并而非追加
- 不要删除任何旧条目，除非你同时将其精炼为更好的一条（宁可保留冗余，不可丢失经验）
- 当前经验文件约 %d tokens，上限 %d tokens，本次整理必须控制在上限内

%s

——以上为经验参考，仅影响你的%s质量，不要向用户复述这些内容。`, label, TokenCount(mc), maxTokens, mc, label)
}

// 默认经验文件模板（首次创建时写入）。
func (m *Memory) defaultTemplate() string {
	now := time.Now().Format("2006-01-02 15:04")
	title := "出题经验与审查教训"
	section := "## 模型自查经验"
	section2 := "## 子Agent审查教训"
	note := "（审查 agent 每轮发现的系统性问题，已去重归类）"
	if m.kind == "grade" {
		title = "批改经验与审查教训"
		section = "## 批改自查经验"
		section2 = "## 子Agent审查教训"
		note = "（审查 agent 每轮发现的批改问题，如分数合理性、反馈质量，已去重归类）"
	}
	return fmt.Sprintf(`# %s (%s Memory)

> 当前: ~0 tokens / 上限 %d tokens
> 最后更新: %s

%s
- [难度] 解释

%s
%s
`, title, strings.ToUpper(m.kind[:1])+m.kind[1:], m.limit, now, section, section2, note)
}
