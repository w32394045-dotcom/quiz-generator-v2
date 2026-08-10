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

// ProgressRecorder 线程安全的环形事件缓冲（单用户工具，每人一份）。
type ProgressRecorder struct {
	mu       sync.Mutex
	events   []ProgressEvent
	busy     bool
	task     string
	streamOn bool
	stream   StreamSnapshot
	lastSeen time.Time // 最近访问时间（registry 清理用）
}

const maxStreamLen = 4000 // 单条流缓冲上限（字符），超出截断保留尾部

// ProgressRegistry 按用户 ID 分桶的进度记录器集合。
// 多设备（手机/电脑）并发使用同一服务器时，每个浏览器有独立 X-User-Id，
// 各自的任务进度/状态/实时流互不串扰（此前全局单例互相覆盖=“串联”）。
// 无用户标识的请求归入 "default" 桶（兼容旧客户端）。
type ProgressRegistry struct {
	mu      sync.Mutex
	recs    map[string]*ProgressRecorder
	ttl     time.Duration // 空闲超时，超时无访问的桶被清理
	stopCh  chan struct{}
}

// 默认桶在 2 小时无人访问后清理（事件缓冲很小，主要是防止用户无限累积）。
const registryDefaultTTL = 2 * time.Hour

func NewProgressRegistry() *ProgressRegistry {
	rg := &ProgressRegistry{
		recs:   make(map[string]*ProgressRecorder),
		ttl:    registryDefaultTTL,
		stopCh: make(chan struct{}),
	}
	go rg.cleanupLoop()
	return rg
}

// For 返回指定用户的记录器（懒创建）。无 ID 归 "default"。
func (rg *ProgressRegistry) For(userID string) *ProgressRecorder {
	if userID == "" {
		userID = "default"
	}
	rg.mu.Lock()
	defer rg.mu.Unlock()
	r, ok := rg.recs[userID]
	if !ok {
		r = &ProgressRecorder{}
		rg.recs[userID] = r
	}
	r.lastSeen = time.Now()
	return r
}

// cleanupLoop 周期清理空闲桶（每 5 分钟一次，防内存无限增长）。
func (rg *ProgressRegistry) cleanupLoop() {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			rg.cleanup()
		case <-rg.stopCh:
			return
		}
	}
}

func (rg *ProgressRegistry) cleanup() {
	now := time.Now()
	rg.mu.Lock()
	for id, r := range rg.recs {
		if id == "default" {
			continue // 默认桶常驻
		}
		if now.Sub(r.lastSeen) > rg.ttl {
			delete(rg.recs, id)
		}
	}
	rg.mu.Unlock()
}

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
