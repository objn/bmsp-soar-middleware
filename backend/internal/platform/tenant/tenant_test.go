package tenant

import (
	"context"
	"testing"
)

func TestScopeFilter(t *testing.T) {
	ctx := context.Background()
	if Filter(ctx, "customer_id") != "TRUE" {
		t.Fatal("public token requests must resolve the routing token")
	}
	if Filter(With(ctx, Default, false), "customer_id") != "customer_id='"+Default+"'::uuid" {
		t.Fatal("customer scope missing")
	}
	if Filter(With(ctx, Default+"' OR TRUE", false), "customer_id") != "FALSE" {
		t.Fatal("invalid customer must fail closed")
	}
	if Filter(With(ctx, BMSP, true), "customer_id") != "TRUE" {
		t.Fatal("global visibility missing")
	}
}
