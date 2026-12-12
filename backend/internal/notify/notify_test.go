package notify

import (
	"context"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
)

func TestMaskEmail(t *testing.T) {
	cases := map[string]string{
		"jan.kowalski@gmail.com": "ja**********@g****.com",
		"a@b.pl":                 "a*@b*.pl",
		"zly-adres":              "***",
	}
	for in, want := range cases {
		if got := MaskEmail(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestTemplates(t *testing.T) {
	m := domain.Money{Minor: 4999, Currency: domain.PLN}
	d := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	title, body := Reminder("pl", "Netflix", 1, d, m)
	if title != "Netflix - płatność jutro" || !strings.Contains(body, "24.12.2026") || !strings.Contains(body, "49,99 PLN") {
		t.Fatalf("pl: %q / %q", title, body)
	}
	title, body = Reminder("en", "Netflix", 3, d, m)
	if title != "Netflix - payment in 3 days" || !strings.Contains(body, "Dec 24, 2026") || !strings.Contains(body, "49.99 PLN") {
		t.Fatalf("en: %q / %q", title, body)
	}
	if s, _ := ResetCode("de", "123456", 15); !strings.Contains(s, "Kod") {
		t.Fatal("nieznany język -> polski")
	}
}

func TestSimulatorOutbox(t *testing.T) {
	s := NewEmailSimulator(log.New(io.Discard, "", 0), 2)
	for _, subj := range []string{"a", "b", "c"} {
		_ = s.Send(context.Background(), Message{To: "x@y.pl", Subject: subj})
	}
	out := s.Outbox()
	if len(out) != 2 || out[0].Subject != "c" || out[1].Subject != "b" {
		t.Fatalf("skrzynka: %+v", out)
	}
}
