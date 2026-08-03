package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"quiz-generator/internal/provider"
)

// Paper is one generated paper. It is persisted immediately at generation
// time — answering/grading is optional and updates the same record.
type Paper struct {
	ID        string                `json:"id"`
	CreatedAt time.Time             `json:"created_at"`
	Provider  string                `json:"provider"`
	Model     string                `json:"model"`
	Level     string                `json:"level"`
	Grade     string                `json:"grade,omitempty"`
	Subject   string                `json:"subject"`
	Custom    string                `json:"custom_desc,omitempty"`
	Type      string                `json:"question_type"`
	Difficulty string               `json:"difficulty"`
	SearchUsed bool                 `json:"search_used"`
	Questions []provider.Question   `json:"questions"`
	Answers     []string              `json:"answers,omitempty"` // 用户作答，下标与题目对应
	Graded      bool                  `json:"graded"`            // 是否已批改
	GradeResult *provider.GradeResult `json:"grade_result,omitempty"` // 批改结果（含每题反馈气泡数据）
	// 整套试卷模式字段
	ExamMode   bool                  `json:"exam_mode,omitempty"`
	PaperTitle string                `json:"paper_title,omitempty"`
	TotalScore float64               `json:"total_score,omitempty"`
	TypeConfig []provider.TypeConfig `json:"type_config,omitempty"`
	Sections   []SectionMeta         `json:"sections,omitempty"`
}

// SectionMeta describes one big-题 section of an exam paper.
// Questions are stored flattened with global numbering; StartIdx/EndIdx
// are 1-based inclusive question indices.
type SectionMeta struct {
	Name         string `json:"name"`
	Instructions string `json:"instructions,omitempty"`
	StartIdx     int    `json:"start_idx"`
	EndIdx       int    `json:"end_idx"`
}

// Store persists papers as one JSON file per paper under a directory.
type Store struct {
	dir  string
	mu   sync.RWMutex
}

func New(dir string) (*Store, error) {
	if dir == "" {
		dir = "papers"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建卷子目录: %w", err)
	}
	return &Store{dir: dir}, nil
}

// NewID returns a collision-safe paper ID: 20260803-153045-xy12
func NewID(now time.Time) string {
	return fmt.Sprintf("%s-%04d", now.Format("20060102-150405"), time.Now().UnixNano()%10000)
}

// Save writes a paper to disk (create or update).
func (s *Store) Save(p *Paper) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		p.ID = NewID(time.Now())
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now()
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, p.ID+".json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, p.ID+".json"))
}

// Get loads one paper by ID.
func (s *Store) Get(id string) (*Paper, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	// ID is user input on the read path; sanitize to prevent traversal.
	if !validID(id) {
		return nil, errors.New("无效的卷子 ID")
	}
	data, err := os.ReadFile(filepath.Join(s.dir, id+".json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("卷子不存在: %s", id)
		}
		return nil, err
	}
	var p Paper
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("解析卷子 %s 失败: %w", id, err)
	}
	return &p, nil
}

// List returns all papers, newest first.
func (s *Store) List() ([]*Paper, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // dir removed while running — treat as empty
		}
		return nil, err
	}
	var out []*Paper
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if !validID(id) {
			continue
		}
		p, err := s.Get(id)
		if err != nil {
			continue // skip corrupt entries rather than failing the list
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// Delete removes a paper.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validID(id) {
		return errors.New("无效的卷子 ID")
	}
	err := os.Remove(filepath.Join(s.dir, id+".json"))
	if os.IsNotExist(err) {
		return fmt.Errorf("卷子不存在: %s", id)
	}
	return err
}

// validID restricts IDs to the format NewID generates.
func validID(id string) bool {
	if len(id) != 20 { // 20060102-150405-XXXX
		return false
	}
	for _, r := range id {
		if !(r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}
