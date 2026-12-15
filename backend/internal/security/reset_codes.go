package security

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"sync"
	"time"
)

// ResetCodeStore - jednorazowe kody do resetu hasła (UC "Zresetuj hasło").
// Kod ma 6 cyfr, jest ważny przez ttl i pozwala na kilka prób.
type ResetCodeStore struct {
	mu          sync.Mutex
	codes       map[string]resetCode // userID -> kod
	ttl         time.Duration
	maxAttempts int
}

type resetCode struct {
	code     string
	expires  time.Time
	attempts int
}

func NewResetCodeStore(ttl time.Duration) *ResetCodeStore {
	return &ResetCodeStore{codes: map[string]resetCode{}, ttl: ttl, maxAttempts: 5}
}

// Issue generuje nowy kod dla użytkownika (poprzedni przestaje działać).
func (s *ResetCodeStore) Issue(userID string) (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	s.mu.Lock()
	s.codes[userID] = resetCode{code: code, expires: time.Now().Add(s.ttl)}
	s.mu.Unlock()
	return code, nil
}

// Verify sprawdza kod; poprawny kod jest zużywany.
func (s *ResetCodeStore) Verify(userID, code string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	rc, ok := s.codes[userID]
	if !ok || time.Now().After(rc.expires) || rc.attempts >= s.maxAttempts {
		delete(s.codes, userID)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(rc.code), []byte(code)) != 1 {
		rc.attempts++
		s.codes[userID] = rc
		return false
	}
	delete(s.codes, userID)
	return true
}
