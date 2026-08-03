package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"mime"
	"net/http"
	"time"

	"quiz-generator/internal/store"
)

// backupPayload 是备份文件的统一结构。
type backupPayload struct {
	App        string         `json:"app"`
	Version    int            `json:"version"`
	ExportedAt string         `json:"exported_at"`
	Papers     []*store.Paper `json:"papers"`
}

// HandleBackupExport is GET /api/backup: 导出全部卷子为单个 JSON 文件。
func (s *Server) HandleBackupExport(w http.ResponseWriter, r *http.Request) {
	papers, err := s.papers.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	payload := backupPayload{
		App:        "ai-quiz-generator",
		Version:    1,
		ExportedAt: time.Now().Format("2006-01-02 15:04:05"),
		Papers:     papers,
	}

	filename := fmt.Sprintf("卷子备份-%s.json", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	writeJSON(w, http.StatusOK, payload)
	log.Printf("[backup] 导出 %d 张卷子", len(papers))
}

// HandleBackupImport is POST /api/backup: 导入备份文件，按 ID 跳过重复。
func (s *Server) HandleBackupImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var payload backupPayload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "备份文件不是有效 JSON: "+err.Error())
		return
	}
	if payload.App != "ai-quiz-generator" || len(payload.Papers) == 0 {
		writeError(w, http.StatusBadRequest, "备份文件格式不正确（缺少 papers 数据）")
		return
	}

	imported, skipped := 0, 0
	for _, p := range payload.Papers {
		if p == nil || p.ID == "" {
			continue
		}
		// 已存在的卷子跳过，避免覆盖
		if _, err := s.papers.Get(p.ID); err == nil {
			skipped++
			continue
		}
		if err := s.papers.Save(p); err != nil {
			log.Printf("[backup] 导入卷子 %s 失败: %v", p.ID, err)
			continue
		}
		imported++
	}
	log.Printf("[backup] 导入完成: 新增 %d 张, 跳过 %d 张", imported, skipped)
	writeJSON(w, http.StatusOK, map[string]any{
		"imported": imported,
		"skipped":  skipped,
	})
}
