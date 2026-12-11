package auth

import (
	"regexp"
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=2,p=2$") {
		t.Errorf("unexpected hash format: %s", hash)
	}

	if ok, err := VerifyPassword("correct horse battery", hash); err != nil || !ok {
		t.Errorf("right password: ok=%v err=%v", ok, err)
	}
	if ok, err := VerifyPassword("wrong", hash); err != nil || ok {
		t.Errorf("wrong password: ok=%v err=%v", ok, err)
	}

	other, _ := HashPassword("correct horse battery")
	if other == hash {
		t.Error("two hashes of the same password must differ (random salt)")
	}
}

func TestVerifyPasswordRejectsGarbage(t *testing.T) {
	for _, h := range []string{"", "plain", "$argon2id$v=19$bad$x$y", "$bcrypt$a$b$c$d"} {
		if _, err := VerifyPassword("x", h); err == nil {
			t.Errorf("expected error for %q", h)
		}
	}
}

func TestSessionToken(t *testing.T) {
	token, hash, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) < 40 || HashToken(token) != hash || token == hash {
		t.Errorf("bad token/hash pair: %q %q", token, hash)
	}
}

func TestRecoveryKeyFormat(t *testing.T) {
	re := regexp.MustCompile(`^([A-Z2-7]{4}-){7}[A-Z2-7]{4}$`)
	a, _ := NewRecoveryKey()
	b, _ := NewRecoveryKey()
	if !re.MatchString(a) || a == b {
		t.Errorf("bad recovery keys: %q %q", a, b)
	}
}
