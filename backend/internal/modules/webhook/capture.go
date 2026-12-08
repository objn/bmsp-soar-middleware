package webhook

import (
	"bmsp-soar-middleware/internal/platform/tenant"
	"context"
	"errors"
	"sync"
	"time"
)

type CaptureState struct {
	CustomerID string    `json:"-"`
	Listening  bool      `json:"listening"`
	Sample     *Sample   `json:"sample"`
	ExpiresAt  time.Time `json:"expires_at"`
	Method     string    `json:"method"`
}

type captureSessions struct {
	mu    sync.Mutex
	items map[string]CaptureState
}

// StartCapture arms the next incoming request without creating a saved route.
func (s *Service) StartCapture(token string, methods ...string) (CaptureState, error) {
	return s.startCapture(context.Background(), token, methods...)
}
func (s *Service) startCapture(ctx context.Context, token string, methods ...string) (CaptureState, error) {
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
	if old, exists := s.captures.items[token]; exists && !captureAllowed(ctx, old) {
		return CaptureState{}, ErrToken
	}
	if _, exists := s.captures.items[token]; !exists && len(s.captures.items) >= 16 {
		return CaptureState{}, ErrCaptureLimit
	}
	state := CaptureState{CustomerID: tenant.ID(ctx), Listening: true, Method: method, ExpiresAt: time.Now().Add(5 * time.Minute)}
	s.captures.items[token] = state
	return state, nil
}

func captureAllowed(ctx context.Context, state CaptureState) bool {
	scope, ok := tenant.Current(ctx)
	return !ok || scope.Global || scope.CustomerID == state.CustomerID
}

// Check both saved routes and draft captures before any management action.
func (s *Service) guardToken(ctx context.Context, token string) error {
	scope, ok := tenant.Current(ctx)
	if !ok {
		return nil
	}
	endpoint, err := s.Authenticate(tenant.Unscoped(ctx), token)
	if err == nil {
		if !scope.Global && endpoint.CustomerID != scope.CustomerID {
			return ErrToken
		}
		return nil
	}
	if !errors.Is(err, ErrToken) {
		return err
	}
	s.captures.mu.Lock()
	defer s.captures.mu.Unlock()
	s.captures.cleanup()
	if state, exists := s.captures.items[token]; exists && !captureAllowed(ctx, state) {
		return ErrToken
	}
	return nil
}
func (s *Service) CaptureState(token string) (CaptureState, error) {
	return s.captureState(context.Background(), token)
}
func (s *Service) captureState(ctx context.Context, token string) (CaptureState, error) {
	s.captures.mu.Lock()
	defer s.captures.mu.Unlock()
	s.captures.cleanup()
	state, exists := s.captures.items[token]
	if !exists {
		return CaptureState{}, ErrNoSample
	}
	if !captureAllowed(ctx, state) {
		return CaptureState{}, ErrToken
	}
	return state, nil
}
func (s *Service) StopCapture(token string) {
	_ = s.stopCapture(context.Background(), token)
}
func (s *Service) stopCapture(ctx context.Context, token string) error {
	s.captures.mu.Lock()
	defer s.captures.mu.Unlock()
	if state, exists := s.captures.items[token]; exists && !captureAllowed(ctx, state) {
		return ErrToken
	}
	delete(s.captures.items, token)
	return nil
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
