package webhook

import (
	"sync"
	"time"
)

type CaptureState struct {
	Listening bool      `json:"listening"`
	Sample    *Sample   `json:"sample"`
	ExpiresAt time.Time `json:"expires_at"`
	Method    string    `json:"method"`
}

type captureSessions struct {
	mu    sync.Mutex
	items map[string]CaptureState
}

// StartCapture arms the next incoming request without creating a saved route.
func (s *Service) StartCapture(token string, methods ...string) (CaptureState, error) {
	method := ""
	if len(methods) > 0 {
		method = methods[0]
	}
	if method != "" && method != "GET" && method != "POST" {
		return CaptureState{}, ErrInvalid
	}
	if !validToken(token) {
		return CaptureState{}, ErrInvalid
	}
	s.captures.mu.Lock()
	defer s.captures.mu.Unlock()
	s.captures.cleanup()
	if _, exists := s.captures.items[token]; !exists && len(s.captures.items) >= 16 {
		return CaptureState{}, ErrCaptureLimit
	}
	state := CaptureState{Listening: true, Method: method, ExpiresAt: time.Now().Add(5 * time.Minute)}
	s.captures.items[token] = state
	return state, nil
}
func (s *Service) CaptureState(token string) (CaptureState, error) {
	s.captures.mu.Lock()
	defer s.captures.mu.Unlock()
	s.captures.cleanup()
	state, exists := s.captures.items[token]
	if !exists {
		return CaptureState{}, ErrNoSample
	}
	return state, nil
}
func (s *Service) StopCapture(token string) {
	s.captures.mu.Lock()
	defer s.captures.mu.Unlock()
	delete(s.captures.items, token)
}
func (s *Service) captureInput(token, method, contentType string, body []byte, sessions ...*WebhookSession) (bool, error) {
	s.captures.mu.Lock()
	defer s.captures.mu.Unlock()
	s.captures.cleanup()
	state, exists := s.captures.items[token]
	if !exists || !state.Listening || len(body) > maxBodyBytes {
		return false, nil
	}
	if state.Method != "" && state.Method != method {
		return false, ErrCaptureMethod
	}
	state.Listening = false
	state.Sample = &Sample{Method: method, ContentType: contentType, Body: string(body), ReceivedAt: time.Now().UTC()}
	if len(sessions) > 0 && sessions[0] != nil {
		state.Sample.Session = sessions[0].Session
		state.Sample.Metadatas = sessions[0].Metadatas
	}
	s.captures.items[token] = state
	return true, nil
}
func (c *captureSessions) cleanup() {
	for token, state := range c.items {
		if time.Now().After(state.ExpiresAt) {
			delete(c.items, token)
		}
	}
}
