package tenant

import (
	"context"
	"encoding/hex"
	"strings"
)

const BMSP = "00000000-0000-4000-8000-000000000001"
const Default = "00000000-0000-4000-8000-000000000002"

type key struct{}
type Scope struct {
	CustomerID  string
	Global      bool
	CustomerIDs []string
}

func With(ctx context.Context, id string, global bool) context.Context {
	return WithAccess(ctx, id, []string{id}, global)
}
func WithAccess(ctx context.Context, id string, ids []string, global bool) context.Context {
	return context.WithValue(ctx, key{}, Scope{CustomerID: id, CustomerIDs: append([]string(nil), ids...), Global: global})
}
func Allows(ctx context.Context, id string) bool {
	s, ok := Current(ctx)
	if !ok || s.Global {
		return true
	}
	if len(s.CustomerIDs) == 0 {
		return id == s.CustomerID
	}
	for _, allowed := range s.CustomerIDs {
		if id == allowed {
			return true
		}
	}
	return false
}
func Current(ctx context.Context) (Scope, bool)    { s, ok := ctx.Value(key{}).(Scope); return s, ok }
func Unscoped(ctx context.Context) context.Context { return context.WithValue(ctx, key{}, nil) }
func ID(ctx context.Context) string {
	if s, ok := Current(ctx); ok {
		return s.CustomerID
	}
	return Default
}

// Filter emits only a validated UUID literal from the authenticated context.
// Public webhook calls have no scope: their routing token is the credential.
func Filter(ctx context.Context, column string) string {
	s, ok := Current(ctx)
	if !ok || s.Global {
		return "TRUE"
	}
	ids := s.CustomerIDs
	if len(ids) == 0 {
		ids = []string{s.CustomerID}
	}
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		if len(id) != 36 {
			return "FALSE"
		}
		if _, err := hex.DecodeString(strings.ReplaceAll(id, "-", "")); err != nil {
			return "FALSE"
		}
		values = append(values, "'"+id+"'::uuid")
	}
	if len(values) == 1 {
		return column + "=" + values[0]
	}
	return column + " IN (" + strings.Join(values, ",") + ")"
}
