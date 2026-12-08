package webhook

import (
	"bmsp-soar-middleware/internal/platform/tenant"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCaptureCustomerIsolation(t *testing.T) {
	s := NewService(nil)
	token := strings.Repeat("a", 32)
	own := tenant.With(context.Background(), tenant.Default, false)
	other := tenant.With(context.Background(), "00000000-0000-4000-8000-000000000003", false)
	if _, err := s.startCapture(own, token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.startCapture(other, token); !errors.Is(err, ErrToken) {
		t.Fatal("other customer overwrote draft")
	}
	if _, err := s.captureInput(token, "POST", "text/plain", []byte("private")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.captureState(other, token); !errors.Is(err, ErrToken) {
		t.Fatal("other customer read sample")
	}
	if err := s.stopCapture(other, token); !errors.Is(err, ErrToken) {
		t.Fatal("other customer stopped capture")
	}
	state, err := s.captureState(own, token)
	if err != nil || state.Sample.Body != "private" {
		t.Fatal("owner lost sample")
	}
	if _, err := s.captureState(tenant.With(context.Background(), tenant.BMSP, true), token); err != nil {
		t.Fatal("global customer cannot inspect draft")
	}
}
