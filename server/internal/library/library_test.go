package library

import (
	"errors"
	"slices"
	"testing"
)

func TestSplitPath(t *testing.T) {
	ok := map[string][]string{
		"":             nil,
		"/":            nil,
		"a":            {"a"},
		"/a/b c/":      {"a", "b c"},
		`win\name.txt`: {`win\name.txt`},
	}
	for in, want := range ok {
		got, err := SplitPath(in)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("SplitPath(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"..", "a/../b", "a//b", "./a", "a/."} {
		if _, err := SplitPath(in); !errors.Is(err, ErrBadPath) {
			t.Errorf("SplitPath(%q) should be refused, got %v", in, err)
		}
	}
}

func TestBaseName(t *testing.T) {
	for in, want := range map[string]string{
		"/Users/ada/Pictures":    "Pictures",
		"/Users/ada/Pictures/":   "Pictures",
		`C:\Users\ada\Documents`: "Documents",
		`C:\`:                    "C:",
		"/":                      "/",
	} {
		if got := baseName(in); got != want {
			t.Errorf("baseName(%q) = %q, want %q", in, got, want)
		}
	}
}
