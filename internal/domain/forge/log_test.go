package forge

import (
	"strings"
	"testing"
)

func TestParseLog(t *testing.T) {
	l := ParseLog("\ufeff2026-01-02T03:04:05.1234567Z ##[group]Run make test\r\n"+
		"2026-01-02T03:04:05.2234567Z \x1b[36;1mmake test\x1b[0m\n"+
		"2026-01-02T03:04:05.2234567Z ##[endgroup]\n"+
		"2026-01-02T03:04:06Z  10%\r 50%\r100%\n"+
		"2026-01-02T03:04:06Z a\u202eb\x1b]0;title\x07\tc\n"+
		"2026-01-02T03:04:06Z --- FAIL: TestX\n"+
		"2026-01-02T03:04:07Z \n"+
		"2026-01-02T03:04:07Z ##[error]Process completed with exit code 2.\n", false)
	want := []LogLine{
		{Began, "Run make test"},
		{Said, "make test"},
		{Said, "100%"},
		{Said, "ab    c"},
		{Suspect, "--- FAIL: TestX"},
		{Said, ""},
		{Broke, "Process completed with exit code 2."},
	}
	if len(l.Lines) != len(want) || l.Cut {
		t.Fatalf("got %+v", l)
	}
	for i, w := range want {
		if l.Lines[i] != w {
			t.Errorf("line %d is %+v, want %+v", i, l.Lines[i], w)
		}
	}
	if e := l.Errors(); len(e) != 1 || e[0] != 6 {
		t.Errorf("errors %v", e)
	}
	if a := l.Around(60); !strings.HasPrefix(a, "--- FAIL") || !strings.HasSuffix(a, "code 2.") {
		t.Errorf("around it: %q", a)
	}
}

func TestALongLogKeepsItsEnd(t *testing.T) {
	l := ParseLog(strings.Repeat("x\n", logLines+5)+"last", false)
	if !l.Cut || len(l.Lines) != logLines || l.Lines[logLines-1].Text != "last" {
		t.Errorf("%d lines, cut %v", len(l.Lines), l.Cut)
	}
	if l := ParseLog("half a line\nwhole", true); len(l.Lines) != 1 || l.Lines[0].Text != "whole" {
		t.Errorf("got %+v", l)
	}
	if l := ParseLog("", false); len(l.Lines) != 0 || l.Around(10) != "" {
		t.Errorf("got %+v", l)
	}
}
