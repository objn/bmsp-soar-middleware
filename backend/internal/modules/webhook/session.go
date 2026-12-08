package webhook

import (
	"bmsp-soar-middleware/internal/platform/tenant"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const maxMetadataBytes = 64 << 10

var ErrSessionNotFound = errors.New("session not found for this token")

// TokenKey digests the stored token identity (stable across legacy token recall), never a database FK.
type WebhookSession struct {
	SessionPolicy
	UseCount      int64           `json:"use_count"`
	ReservationID string          `json:"-"`
	Status        string          `json:"status"`
	Session       string          `json:"session"`
	TokenKey      string          `json:"token_key"`
	Metadatas     json.RawMessage `json:"metadatas"`
	CreatedAt     time.Time       `json:"created_at"`
}
type SessionTemplate struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Metadatas json.RawMessage `json:"metadatas"`
	CreatedAt time.Time       `json:"created_at"`
}
type sessionInput struct {
	SessionPolicy
	Token     string          `json:"token"`
	Name      string          `json:"name"`
	Metadatas json.RawMessage `json:"metadatas"`
}
type sessionStore interface {
	CreateSession(context.Context, string, json.RawMessage, ...SessionPolicy) (WebhookSession, error)
	ReserveSession(context.Context, string, string) (WebhookSession, error)
	FinishSession(context.Context, string, bool) error
	GetSession(context.Context, string, string) (WebhookSession, error)
	ListSessions(context.Context, string) ([]WebhookSession, error)
	DeleteSession(context.Context, string) error
	UpdateSession(context.Context, string, json.RawMessage, *SessionPolicy) (WebhookSession, error)
	ListSessionTemplates(context.Context) ([]SessionTemplate, error)
	SaveSessionTemplate(context.Context, string, string, json.RawMessage) (SessionTemplate, error)
	DeleteSessionTemplate(context.Context, string) error
}

func validMetadata(raw json.RawMessage) bool {
	var value map[string]any
	return len(raw) <= maxMetadataBytes && json.Unmarshal(raw, &value) == nil && value != nil
}

func (s *Service) sessionContext(ctx context.Context, token string) context.Context {
	if endpoint, err := s.Authenticate(ctx, token); err == nil && endpoint.CustomerID != "" {
		return tenant.With(ctx, endpoint.CustomerID, false)
	}
	if state, err := s.CaptureState(token); err == nil && state.CustomerID != "" && captureAllowed(ctx, state) {
		return tenant.With(ctx, state.CustomerID, false)
	}
	return ctx
}
func (s *Service) sessionKey(ctx context.Context, token string, allowDraft bool) (string, error) {
	if err := s.guardToken(ctx, token); err != nil {
		return "", err
	}
	endpoint, err := s.Authenticate(ctx, token)
	if err == nil {
		if endpoint.TokenKey != "" {
			return endpoint.TokenKey, nil
		}
		return tokenHash(endpoint.Token), nil
	}
	if !errors.Is(err, ErrToken) {
		return "", err
	}
	if allowDraft && validToken(token) {
		state, captureErr := s.CaptureState(token)
		if captureErr == nil && state.Listening {
			if !captureAllowed(ctx, state) {
				return "", ErrToken
			}
			return tokenHash(token), nil
		}
	}
	return "", ErrToken
}
func (s *Service) resolveSession(ctx context.Context, token, id string) (*WebhookSession, error) {
	if id == "" {
		return nil, nil
	}
	if !validID(id) {
		return nil, ErrInvalid
	}
	key, err := s.sessionKey(ctx, token, true)
	if err != nil {
		return nil, err
	}
	store, ok := s.store.(sessionStore)
	if !ok {
		return nil, errors.New("session store unavailable")
	}
	item, err := store.GetSession(s.sessionContext(ctx, token), key, id)
	if err == nil && item.state(time.Now()) != "active" {
		return nil, ErrSessionInactive
	}
	return &item, err
}
func (h *Handler) sessionError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrSessionBusy) {
		responseSessionError(w, 409, err.Error())
		return
	}
	if errors.Is(err, ErrSessionInactive) {
		responseSessionError(w, 410, err.Error())
		return
	}
	if errors.Is(err, ErrSessionNotFound) {
		responseSessionError(w, 404, err.Error())
		return
	}
	h.writeError(w, err)
}

// A routing token failure is input validation on cookie-authenticated management
// endpoints; reserve 401 there for an expired login session.
func (h *Handler) sessionConfigurationError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrToken) {
		responseSessionError(w, 400, "invalid webhook token or inactive draft capture")
		return
	}
	h.sessionError(w, err)
}
func responseSessionError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// RegisterSession is public and authenticates only with a saved webhook token.
func (h *Handler) RegisterSession(w http.ResponseWriter, r *http.Request) {
	h.registerSession(w, r, false)
}
func (h *Handler) registerSession(w http.ResponseWriter, r *http.Request, draft bool) {
	w.Header().Set("Cache-Control", "no-store")
	var input sessionInput
	if !decode(w, r, &input) {
		return
	}
	if !draft {
		values := r.URL.Query()["token"]
		if len(values) != 1 || values[0] == "" {
			responseSessionError(w, 400, "exactly one token is required")
			return
		}
		input.Token = values[0]
	}
	if strings.TrimSpace(input.Token) == "" {
		responseSessionError(w, 400, "webhook token is required to register a session")
		return
	}
	if !validMetadata(input.Metadatas) {
		responseSessionError(w, 400, "metadatas must be a JSON object of at most 64 KiB")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	key, err := h.service.sessionKey(ctx, input.Token, draft)
	if err != nil {
		if draft {
			h.sessionConfigurationError(w, err)
			return
		}
		h.sessionError(w, err)
		return
	}
	store, ok := h.service.store.(sessionStore)
	if !ok {
		responseSessionError(w, 503, "session store unavailable")
		return
	}
	policy, err := normalizeSessionPolicy(input.SessionPolicy, time.Now())
	if err != nil {
		responseSessionError(w, 400, "invalid expiration_mode, future expires_at, or max_uses (1-1000000000)")
		return
	}
	// A public registration and a global administrator both inherit the route's
	// customer, rather than the caller's customer or the legacy default.
	ctx = h.service.sessionContext(ctx, input.Token)
	item, err := store.CreateSession(ctx, key, input.Metadatas, policy)
	if err != nil {
		h.sessionError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(201)
	_ = json.NewEncoder(w).Encode(item)
}

// Sessions and SessionTemplates are protected by the router's existing RBAC.
func (h *Handler) Sessions(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		h.registerSession(w, r, true)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	store, ok := h.service.store.(sessionStore)
	if !ok {
		responseSessionError(w, 503, "session store unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	id := endpointID(r)
	if id != "" && !validID(id) {
		h.writeError(w, ErrInvalid)
		return
	}
	if r.Method == "DELETE" {
		if err := store.DeleteSession(ctx, id); err != nil {
			h.sessionConfigurationError(w, err)
			return
		}
		w.WriteHeader(204)
		return
	}
	if r.Method == "PATCH" {
		var input struct {
			Metadatas      json.RawMessage `json:"metadatas"`
			ExpirationMode *string         `json:"expiration_mode"`
			ExpiresAt      *time.Time      `json:"expires_at"`
			MaxUses        *int64          `json:"max_uses"`
		}
		if !decode(w, r, &input) {
			return
		}
		if id == "" || (input.Metadatas == nil && input.ExpirationMode == nil) || (input.Metadatas != nil && !validMetadata(input.Metadatas)) || (input.ExpirationMode == nil && (input.ExpiresAt != nil || input.MaxUses != nil)) {
			h.writeError(w, ErrInvalid)
			return
		}
		var policy *SessionPolicy
		if input.ExpirationMode != nil {
			value, err := normalizeSessionPolicy(SessionPolicy{ExpirationMode: *input.ExpirationMode, ExpiresAt: input.ExpiresAt, MaxUses: input.MaxUses}, time.Now())
			if err != nil {
				h.writeError(w, err)
				return
			}
			policy = &value
		}
		item, err := store.UpdateSession(ctx, id, input.Metadatas, policy)
		if err != nil {
			h.sessionConfigurationError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(item)
		return
	}
	key := ""
	if token := r.URL.Query().Get("token"); token != "" {
		var err error
		key, err = h.service.sessionKey(ctx, token, true)
		if err != nil {
			h.sessionConfigurationError(w, err)
			return
		}
	}
	var data any
	var err error
	if id != "" {
		data, err = store.GetSession(ctx, key, id)
		if err == nil && key != "" && data.(WebhookSession).state(time.Now()) != "active" {
			err = ErrSessionInactive
		}
	} else {
		data, err = store.ListSessions(ctx, key)
	}
	if err != nil {
		h.sessionConfigurationError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}
func (h *Handler) SessionTemplates(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	store, ok := h.service.store.(sessionStore)
	if !ok {
		responseSessionError(w, 503, "session store unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	id := endpointID(r)
	if id != "" && !validID(id) {
		h.writeError(w, ErrInvalid)
		return
	}
	if r.Method == "DELETE" {
		if err := store.DeleteSessionTemplate(ctx, id); err != nil {
			h.sessionConfigurationError(w, err)
			return
		}
		w.WriteHeader(204)
		return
	}
	var input struct {
		Name      string          `json:"name"`
		Metadatas json.RawMessage `json:"metadatas"`
	}
	if r.Method != "GET" {
		if !decode(w, r, &input) {
			return
		}
		input.Name = strings.TrimSpace(input.Name)
		if input.Name == "" || utf8.RuneCountInString(input.Name) > 120 || !validMetadata(input.Metadatas) {
			responseSessionError(w, 400, "name and metadatas JSON object (max 64 KiB) are required")
			return
		}
	}
	var data any
	var err error
	if r.Method == "GET" {
		data, err = store.ListSessionTemplates(ctx)
	} else {
		data, err = store.SaveSessionTemplate(ctx, id, input.Name, input.Metadatas)
	}
	if err != nil {
		h.sessionConfigurationError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.Method == "POST" {
		w.WriteHeader(201)
	}
	_ = json.NewEncoder(w).Encode(data)
}

// Keep body and metadata snapshots in the same database transaction.
func (s *Service) recordSample(ctx context.Context, id, method, contentType string, body []byte, token string, sample *Sample) error {
	if len(body) > maxBodyBytes {
		return ErrPayload
	}
	if store, ok := s.store.(interface {
		SaveSampleWithSession(context.Context, string, string, string, []byte, string, *Sample) error
	}); ok {
		return store.SaveSampleWithSession(ctx, id, method, contentType, body, token, sample)
	}
	return s.store.SaveSample(ctx, id, method, contentType, body, token)
}
