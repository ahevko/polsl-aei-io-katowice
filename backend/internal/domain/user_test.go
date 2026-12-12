package domain

import (
	"errors"
	"testing"
	"time"
)

func TestNotificationSettings(t *testing.T) {
	u, _ := NewUser("a@example.com", "hash", "pl", time.Now())
	if !u.NotifyEnabled || !u.NotifyEmail || !u.NotifyPush || len(u.ReminderDays) != 2 {
		t.Fatalf("ustawienia domyślne: %+v", u)
	}
	if err := u.UpdateNotificationSettings(true, []int{1, 7, 1, 3}, true, false); err != nil {
		t.Fatal(err)
	}
	if got := u.ReminderDays; len(got) != 3 || got[0] != 7 || got[2] != 1 || u.NotifyPush {
		t.Fatalf("po zmianie: %+v", u)
	}
	for _, bad := range [][]int{{0}, {15}, {1, 2, 3, 4}} {
		if err := u.UpdateNotificationSettings(true, bad, true, true); !errors.Is(err, ErrValidation) {
			t.Errorf("%v powinno być odrzucone", bad)
		}
	}
	if err := u.UpdateNotificationSettings(true, nil, true, true); !errors.Is(err, ErrValidation) {
		t.Error("włączone bez dni")
	}
	if err := u.UpdateNotificationSettings(true, []int{3}, false, false); !errors.Is(err, ErrValidation) {
		t.Error("włączone bez kanału")
	}
	if err := u.UpdateNotificationSettings(false, nil, false, false); err != nil || u.NotifyEnabled {
		t.Errorf("wyłączenie: %v", err)
	}
}

func TestPasswordPolicy(t *testing.T) {
	cases := map[string]string{
		"krotkie1":         "",
		"abc1":             "password_short",
		"tylkolitery":      "password_weak",
		"12345678901":      "password_weak",
		"Password1":        "password_common",
		"jankowalski2026!": "password_contains_email",
	}
	for pw, reason := range cases {
		err := ValidatePassword(pw, "jankowalski@example.com")
		var ve *ValidationError
		switch {
		case reason == "" && err != nil:
			t.Errorf("%q: nieoczekiwany błąd %v", pw, err)
		case reason != "" && (!errors.As(err, &ve) || ve.Reason != reason):
			t.Errorf("%q: oczekiwano %s, got %v", pw, reason, err)
		}
	}
}

func TestPriceLimit(t *testing.T) {
	m, _ := NewMoney(100_000.01, PLN)
	_, err := NewSubscription("u1", "Drogie", m, Monthly, time.Now(), []string{"x"}, time.Now())
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Field != "amount" || ve.Reason != "amount_max" {
		t.Fatalf("oczekiwano błędu kwoty: %v", err)
	}
}

func TestAdminCannotBeBlocked(t *testing.T) {
	a, _ := NewAdmin("root@example.com", "h", time.Now())
	if err := a.Block(); !errors.Is(err, ErrInvalidState) {
		t.Fatal("administratora nie można zablokować")
	}
	u, _ := NewUser("x@example.com", "h", "xx", time.Now())
	if u.Language != DefaultLanguage {
		t.Fatal("nieznany język -> domyślny")
	}
}
