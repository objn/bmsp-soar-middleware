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
	CustomerID string
	Global     bool
}

func With(ctx context.Context, id string, global bool) context.Context {
	return context.WithValue(ctx, key{}, Scope{id, global})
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
	if len(s.CustomerID) != 36 {
		return "FALSE"
	}
	if _, err := hex.DecodeString(strings.ReplaceAll(s.CustomerID, "-", "")); err != nil {
		return "FALSE"
	}
	return column + "='" + s.CustomerID + "'::uuid"
}
