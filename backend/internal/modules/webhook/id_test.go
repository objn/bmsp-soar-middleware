package webhook

import (
	"context"
	"errors"
	"testing"
)

func TestUUIDIdentifiers(t *testing.T) {
	const id = "9bc2624a-893a-4241-868a-b3500a81de4b"
	service := NewService(&testStore{err: ErrNotFound})
	for _, invalid := range []string{"", "1", "-1", "9bc2624a893a4241868ab3500a81de4b", "9bc2624a-893a-4241-868a-b3500a81de4z"} {
		if validID(invalid) {
			t.Fatalf("accepted invalid id %q", invalid)
		}
		if err := service.Delete(context.Background(), invalid); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid DELETE id accepted")
		}
		if _, err := service.Sample(context.Background(), invalid); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid sample id accepted")
		}
	}
	if !validID(id) || !validID("9BC2624A-893A-4241-868A-B3500A81DE4B") {
		t.Fatal("valid UUID rejected")
	}
	if err := service.Delete(context.Background(), id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("valid UUID did not reach store: %v", err)
	}
}
