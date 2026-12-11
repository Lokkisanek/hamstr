package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTakeDirFlag(t *testing.T) {
	cases := []struct {
		in   []string
		rest []string
		dir  string
	}{
		{[]string{"run", "--log", "x"}, []string{"run", "--log", "x"}, ""},
		{[]string{"run", "--dir", "/a b", "--log", "x"}, []string{"run", "--log", "x"}, "/a b"},
		{[]string{"--dir=/c", "status"}, []string{"status"}, "/c"},
	}
	for _, c := range cases {
		rest, dir := takeDirFlag(c.in)
		if !slices.Equal(rest, c.rest) || dir != c.dir {
			t.Errorf("takeDirFlag(%q) = %q, %q", c.in, rest, dir)
		}
	}
}

func TestRotatingLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "agent.log")
	l, err := openLog(path)
	if err != nil {
		t.Fatal(err)
	}
	line := []byte(strings.Repeat("x", 1023) + "\n")
	for range (maxLogSize / len(line)) + 10 {
		if _, err := l.Write(line); err != nil {
			t.Fatal(err)
		}
	}
	l.Close()
	cur, _ := os.Stat(path)
	old, err := os.Stat(path + ".1")
	if err != nil || cur.Size() >= maxLogSize || old.Size() > maxLogSize {
		t.Fatalf("rotation: current %v, old %v, %v", cur.Size(), old, err)
	}
}
