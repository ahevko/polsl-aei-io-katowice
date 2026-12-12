package security

import (
	"testing"
)

func TestPBKDF2Hasher(t *testing.T) {
	h := &PBKDF2Hasher{Iterations: 1000, SaltLen: 16, KeyLen: 32}
	a, _ := h.Hash("haslo1234")
	b, _ := h.Hash("haslo1234")
	if a == b {
		t.Error("ta sama wartość skrótu - sól nie działa")
	}
	if !h.Verify("haslo1234", a) || h.Verify("haslo1235", a) || h.Verify("haslo1234", "zepsuty") {
		t.Error("weryfikacja hasła działa niepoprawnie")
	}
}

func TestTokens(t *testing.T) {
	a, _ := NewToken()
	b, _ := NewToken()
	if len(a) != 64 || a == b {
		t.Fatal("token losowy, 64 znaki hex")
	}
	if HashToken(a) == a || HashToken(a) != HashToken(a) || len(HashToken(a)) != 64 {
		t.Fatal("skrót tokenu")
	}
}
