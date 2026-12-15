package security

import (
	"testing"
	"time"
)

func TestResetCodes(t *testing.T) {
	s := NewResetCodeStore(time.Minute)
	code, _ := s.Issue("u1")
	if len(code) != 6 {
		t.Fatalf("kod: %q", code)
	}
	if s.Verify("u2", code) {
		t.Error("kod innego użytkownika")
	}
	if !s.Verify("u1", code) {
		t.Error("poprawny kod")
	}
	if s.Verify("u1", code) {
		t.Error("kod jest jednorazowy")
	}

	code, _ = s.Issue("u1")
	for i := 0; i < 5; i++ {
		s.Verify("u1", "xxxxxx")
	}
	if s.Verify("u1", code) {
		t.Error("po 5 złych próbach kod powinien być zablokowany")
	}

	expired := NewResetCodeStore(-time.Second)
	code, _ = expired.Issue("u1")
	if expired.Verify("u1", code) {
		t.Error("wygasły kod")
	}
}
