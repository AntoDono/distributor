package main

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const sessionTTL = 24 * time.Hour

type Session struct {
	Username  string
	CreatedAt time.Time
}

type SessionManager struct {
	mu       sync.Mutex
	sessions map[string]*Session
}

func NewSessionManager() *SessionManager {
	sm := &SessionManager{
		sessions: make(map[string]*Session),
	}
	go sm.cleanup()
	return sm
}

func (sm *SessionManager) cleanup() {
	for {
		time.Sleep(1 * time.Hour)
		sm.mu.Lock()
		for token, s := range sm.sessions {
			if time.Since(s.CreatedAt) > sessionTTL {
				delete(sm.sessions, token)
			}
		}
		sm.mu.Unlock()
	}
}

func (sm *SessionManager) Create(username string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)

	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.sessions[token] = &Session{
		Username:  username,
		CreatedAt: time.Now(),
	}
	return token, nil
}

func (sm *SessionManager) Get(token string) (*Session, bool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	s, ok := sm.sessions[token]
	if !ok {
		return nil, false
	}
	if time.Since(s.CreatedAt) > sessionTTL {
		delete(sm.sessions, token)
		return nil, false
	}
	return s, true
}

func (sm *SessionManager) Delete(token string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	delete(sm.sessions, token)
}
