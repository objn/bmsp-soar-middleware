package webhook

import (
	"context"
	"errors"
	"time"
)

var ErrSessionBusy = errors.New("session usage is reserved by another request; retry after it completes")
var ErrSessionInactive = errors.New("session expired or usage limit reached")

type SessionPolicy struct {
	ExpirationMode string     `json:"expiration_mode"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	MaxUses        *int64     `json:"max_uses,omitempty"`
}

func normalizeSessionPolicy(policy SessionPolicy, now time.Time) (SessionPolicy, error) {
	if policy.ExpirationMode == "" {
		policy.ExpirationMode = "unlimited"
	}
	switch policy.ExpirationMode {
	case "unlimited":
		if policy.ExpiresAt != nil || policy.MaxUses != nil {
			return policy, ErrInvalid
		}
	case "single_use":
		if policy.ExpiresAt != nil || policy.MaxUses != nil && *policy.MaxUses != 1 {
			return policy, ErrInvalid
		}
		one := int64(1)
		policy.MaxUses = &one
	case "expires_at":
		if policy.ExpiresAt == nil || !policy.ExpiresAt.After(now) || policy.MaxUses != nil {
			return policy, ErrInvalid
		}
	case "max_uses":
		if policy.ExpiresAt != nil || policy.MaxUses == nil || *policy.MaxUses < 1 || *policy.MaxUses > 1000000000 {
			return policy, ErrInvalid
		}
	default:
		return policy, ErrInvalid
	}
	return policy, nil
}

func (item WebhookSession) state(now time.Time) string {
	if item.ExpiresAt != nil && !item.ExpiresAt.After(now) {
		return "expired"
	}
	if item.MaxUses != nil && item.UseCount >= *item.MaxUses {
		return "exhausted"
	}
	return "active"
}
func (s *Service) reserveSession(ctx context.Context, token, id string) (*WebhookSession, error) {
	key, err := s.sessionKey(ctx, token, true)
	if err != nil {
		return nil, err
	}
	store, ok := s.store.(sessionStore)
	if !ok {
		return nil, errors.New("session store unavailable")
	}
	item, err := store.ReserveSession(s.sessionContext(ctx, token), key, id)
	return &item, err
}

func (s *Service) finishSession(ctx context.Context, id string, success bool) error {
	if id == "" {
		return nil
	}
	store, ok := s.store.(sessionStore)
	if !ok {
		return errors.New("session store unavailable")
	}
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	return store.FinishSession(persistCtx, id, success)
}
