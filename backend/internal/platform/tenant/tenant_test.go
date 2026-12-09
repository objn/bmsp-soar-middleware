package tenant

import (
	"context"
	"strings"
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

func TestMultipleCustomers(t *testing.T) {
	ctx := WithAccess(context.Background(), Default, []string{Default, "00000000-0000-4000-8000-000000000003"}, false)
	if !Allows(ctx, Default) || !Allows(ctx, "00000000-0000-4000-8000-000000000003") || Allows(ctx, BMSP) {
		t.Fatal("access union is incorrect")
	}
	if !strings.Contains(Filter(ctx, "customer_id"), " IN (") {
		t.Fatal("multi-customer filter missing")
	}
}
