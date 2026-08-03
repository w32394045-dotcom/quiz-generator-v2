package agent

import (
	"sync"
	"time"
)

// ProgressEvent 生成/批改过程中的一条实时日志事件。
type ProgressEvent struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"` // system/main/review/revise/memory/done/error
	Msg  string    `json:"msg"`
}

// StreamSnapshot 当前正在输出的 agent 流内容（供前端实时显示"吐出来的"）。
type StreamSnapshot struct {
	Kind  string    `json:"kind"` // main/review/revise/memory
	Label string    `json:"label"`
	Text  string    `json:"text"` // 最终输出（content）
	Cot   string    `json:"cot"`  // 思考链（reasoning_content）
	Since time.Time `json:"since"`
}

// ProgressRecorder 线程安全的环形事件缓冲（单用户工具，全局一份）。
type ProgressRecorder struct {
	mu       sync.Mutex
	events   []ProgressEvent
	busy     bool
	task     string
	streamOn bool
	stream   StreamSnapshot
}

const maxStreamLen = 4000 // 单条流缓冲上限（字符），超出截断保留尾部

func NewProgressRecorder() *ProgressRecorder {
	return &ProgressRecorder{}
}

// Emit 追加一条事件（环形截断保留最近 300 条）。
func (r *ProgressRecorder) Emit(kind, msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ProgressEvent{At: time.Now(), Kind: kind, Msg: msg})
	if len(r.events) > 300 {
		r.events = r.events[len(r.events)-300:]
	}
}

// Start 标记任务开始。
func (r *ProgressRecorder) Start(task string) {
	r.mu.Lock()
	r.busy = true
	r.task = task
	r.mu.Unlock()
	r.Emit("system", "任务开始："+task)
}

// Done 标记任务结束。
func (r *ProgressRecorder) Done(msg string) {
	r.Emit("done", msg)
	r.mu.Lock()
	r.busy = false
	r.mu.Unlock()
}

// Fail 标记任务失败。
func (r *ProgressRecorder) Fail(msg string) {
	r.Emit("error", "任务失败："+msg)
	r.mu.Lock()
	r.busy = false
	r.mu.Unlock()
}

// Snapshot 返回全部事件、当前状态与实时输出流。
func (r *ProgressRecorder) Snapshot() ([]ProgressEvent, bool, string, *StreamSnapshot) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]ProgressEvent, len(r.events))
	copy(out, r.events)
	var ss *StreamSnapshot
	if r.streamOn {
		c := r.stream
		ss = &c
	}
	return out, r.busy, r.task, ss
}

// StreamStart 开始记录一条 agent 输出流。
func (r *ProgressRecorder) StreamStart(kind, label string) {
	r.mu.Lock()
	r.streamOn = true
	r.stream = StreamSnapshot{Kind: kind, Label: label, Since: time.Now()}
	r.mu.Unlock()
}

// StreamAppend 追加流内容（截断保护）。
func (r *ProgressRecorder) StreamAppend(text string) {
	if text == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.streamOn {
		return
	}
	runes := []rune(r.stream.Text + text)
	if len(runes) > maxStreamLen {
		runes = runes[len(runes)-maxStreamLen:]
	}
	r.stream.Text = string(runes)
}

// StreamAppendCot 追加思考链内容（截断保护）。
func (r *ProgressRecorder) StreamAppendCot(text string) {
	if text == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.streamOn {
		return
	}
	runes := []rune(r.stream.Cot + text)
	if len(runes) > maxStreamLen {
		runes = runes[len(runes)-maxStreamLen:]
	}
	r.stream.Cot = string(runes)
}

// StreamEnd 结束当前输出流。
func (r *ProgressRecorder) StreamEnd() {
	r.mu.Lock()
	r.streamOn = false
	r.mu.Unlock()
}
