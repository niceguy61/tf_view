package store

import (
	"sync"
	"time"

	"tf_view/internal/model"
)

type Session struct {
	ID        string      `json:"sessionId"`
	Graph     model.Graph `json:"graph"`
	CreatedAt time.Time   `json:"createdAt"`
}

type Memory struct {
	mu      sync.RWMutex
	latest  string
	entries map[string]Session
}

func New() *Memory {
	return &Memory{entries: map[string]Session{}}
}

func (m *Memory) Save(s Session) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[s.ID] = s
	m.latest = s.ID
}

func (m *Memory) Get(sessionID string) (Session, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if sessionID == "" {
		sessionID = m.latest
	}
	s, ok := m.entries[sessionID]
	return s, ok
}
