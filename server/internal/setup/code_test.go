package setup

import (
	"regexp"
	"strings"
	"testing"
)

func TestCodeFormatAndCheck(t *testing.T) {
	g, err := NewGuard()
	if err != nil {
		t.Fatal(err)
	}
	code := g.Code()
	if !regexp.MustCompile(`^[A-Z2-9]{4}-[A-Z2-9]{4}$`).MatchString(code) {
		t.Fatalf("unexpected code format %q", code)
	}
	for _, variant := range []string{code, strings.ToLower(code), strings.ReplaceAll(code, "-", " ")} {
		if !g.Check(variant) {
			t.Errorf("Check(%q) = false", variant)
		}
	}
}

func TestGuardLocksAfterTooManyFailures(t *testing.T) {
	g, _ := NewGuard()
	for range MaxFailedAttempts {
		g.Check("nope")
	}
	if !g.Locked() {
		t.Fatal("guard should be locked")
	}
	if g.Check(g.Code()) {
		t.Error("a locked guard must reject even the right code")
	}
}
