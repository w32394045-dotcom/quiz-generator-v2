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

)

// ChatMsg is one message in a chat session.
type ChatMsg struct {
	Role    string    `json:"role"` // system / user / assistant
	Content string    `json:"content"`
	At      time.Time `json:"at"`
}

// ChatSession is a persistent chat conversation.
// Chat settings (model/reasoning/temperature) are stored per-session,
// independent from the quiz generator's config.
type ChatSession struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Title     string    `json:"title"`
	Provider  string    `json:"provider"`
	Model     string    `json:"model"`
	Reasoning string    `json:"reasoning_effort,omitempty"`
	Temp      *float64  `json:"temperature,omitempty"`
	TopP      *float64  `json:"top_p,omitempty"`
	Messages  []ChatMsg `json:"messages"`
	PaperID   string    `json:"paper_id,omitempty"` // 关联卷子（可选）
}

// ChatStore persists chat sessions as one JSON file per session.
type ChatStore struct {
	dir string
	mu  sync.RWMutex
}

func NewChatStore(dir string) (*ChatStore, error) {
	if dir == "" {
		dir = "sessions"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建会话目录: %w", err)
	}
	return &ChatStore{dir: dir}, nil
}

// Save writes a session to disk (create or update).
func (s *ChatStore) Save(sess *ChatSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess.ID == "" {
		sess.ID = NewID(time.Now())
	}
	if sess.CreatedAt.IsZero() {
		sess.CreatedAt = time.Now()
	}
	sess.UpdatedAt = time.Now()
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, sess.ID+".json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, sess.ID+".json"))
}

// Get loads one session by ID.
func (s *ChatStore) Get(id string) (*ChatSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !ValidID(id) {
		return nil, errors.New("无效的会话 ID")
	}
	data, err := os.ReadFile(filepath.Join(s.dir, id+".json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("会话不存在: %s", id)
		}
		return nil, err
	}
	var sess ChatSession
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, fmt.Errorf("解析会话 %s 失败: %w", id, err)
	}
	return &sess, nil
}

// List returns all sessions, newest first.
func (s *ChatStore) List() ([]*ChatSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []*ChatSession
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if !ValidID(id) {
			continue
		}
		sess, err := s.Get(id)
		if err != nil {
			continue
		}
		out = append(out, sess)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

// Delete removes a session.
func (s *ChatStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !ValidID(id) {
		return errors.New("无效的会话 ID")
	}
	err := os.Remove(filepath.Join(s.dir, id+".json"))
	if os.IsNotExist(err) {
		return fmt.Errorf("会话不存在: %s", id)
	}
	return err
}

