//go:build linux

package service

import (
	"strings"
	"testing"
)

func TestUnit(t *testing.T) {
	s := Spec{Exe: "/home/ada/.config/hamstr-agent/bin/hamstr-agent", LogFile: `/home/ada/my "logs"/100%.log`}
	u := Unit(s, false)
	want := `ExecStart="/home/ada/.config/hamstr-agent/bin/hamstr-agent" "run" "--log" "/home/ada/my \"logs\"/100%%.log"`
	if !strings.Contains(u, want) {
		t.Errorf("ExecStart quoting:\n%s", u)
	}
	if !strings.Contains(u, "WantedBy=default.target") || !strings.Contains(Unit(s, true), "WantedBy=multi-user.target") {
		t.Errorf("targets:\n%s", u)
	}
}
