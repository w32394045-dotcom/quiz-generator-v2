package handler

import (
	"net/http"
)

// HandleProgressEvents is GET /api/progress/events: 返回生成/批改过程的
// 实时事件流、当前状态与 agent 实时输出流（前端终端面板轮询）。
// 按 X-User-Id 隔离：每个用户的终端只看到自己的任务进度。
func (s *Server) HandleProgressEvents(w http.ResponseWriter, r *http.Request) {
	events, busy, task, stream := s.recorderFor(r).Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"events": events,
		"busy":   busy,
		"task":   task,
		"stream": stream,
	})
}
