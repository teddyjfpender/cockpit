package forge

import (
	"regexp"
	"strings"
	"time"
	"unicode"
)

// LogKind is what a line of a log is.
type LogKind uint8

// Kinds of lines. Broke is marked by the runner itself. Suspect is a guess from the words.
const (
	Said LogKind = iota
	Began
	Command
	Warned
	Suspect
	Broke
)

// LogLine is one line, without colours, control characters or the time.
type LogLine struct {
	Kind LogKind
	Text string
}

// Log is what a job has printed.
type Log struct {
	Lines []LogLine
	Cut   bool // there was more before the first line
}

const (
	logLines = 20000 // how many are kept, from the end
	logWidth = 2000  // characters of one line
)

var (
	escapes = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b.?`)
	bad     = regexp.MustCompile(`(?i)^\s*(?:error|fatal|panic|fail(?:ed|ure)?)\b|--- FAIL|\berror(?:\[\w+\])?: `)
)

// ParseLog reads the text of a log. cut says that its beginning is missing, so that the
// first line may be half of one.
func ParseLog(s string, cut bool) Log {
	l := Log{Cut: cut}
	if cut {
		_, s, _ = strings.Cut(s, "\n")
	}
	s = strings.TrimRight(s, "\r\n")
	if s == "" {
		return l
	}
	if n := strings.Count(s, "\n") + 1; n > logLines {
		l.Cut = true
		for range n - logLines {
			_, s, _ = strings.Cut(s, "\n")
		}
	}
	for raw := range strings.SplitSeq(s, "\n") {
		if x, ok := parseLine(raw); ok {
			l.Lines = append(l.Lines, x)
		}
	}
	return l
}

func parseLine(s string) (LogLine, bool) {
	s = strings.TrimPrefix(s, "\ufeff")
	if at, rest, _ := strings.Cut(s, " "); len(at) >= len("2006-01-02T15:04:05Z") {
		if _, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(at)); err == nil {
			s = rest
		}
	}
	s = strings.TrimRight(s, "\r")
	s = s[strings.LastIndexByte(s, '\r')+1:] // a progress bar writes over itself
	s = plain(escapes.ReplaceAllString(s, ""))
	for _, m := range []struct {
		mark string
		kind LogKind
	}{{"##[group]", Began}, {"##[section]", Began}, {"##[error]", Broke}, {"##[warning]", Warned}, {"##[command]", Command}, {"[command]", Command}, {"##[notice]", Said}, {"##[debug]", Said}} {
		if rest, ok := strings.CutPrefix(s, m.mark); ok {
			return LogLine{m.kind, rest}, true
		}
	}
	if s == "##[endgroup]" {
		return LogLine{}, false
	}
	if bad.MatchString(s) {
		return LogLine{Suspect, s}, true
	}
	return LogLine{Said, s}, true
}

// plain drops what can't be seen, and keeps a line at a length that can be handled.
func plain(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= logWidth {
			b.WriteRune('…')
			break
		}
		switch {
		case r == '\t':
			b.WriteString("    ")
			n += 4
		case unicode.IsPrint(r):
			b.WriteRune(r)
			n++
		}
	}
	return strings.TrimRight(b.String(), " ")
}

// Errors lists the lines that the runner has marked as errors.
func (l Log) Errors() []int {
	var out []int
	for i, x := range l.Lines {
		if x.Kind == Broke {
			out = append(out, i)
		}
	}
	return out
}

// Around is the text before and at the first error, or the end if none is marked. It is
// at most n characters long.
func (l Log) Around(n int) string {
	end := len(l.Lines)
	if es := l.Errors(); len(es) > 0 {
		end = min(es[0]+3, end)
	}
	from, size := end, 0
	for from > 0 && size+len([]rune(l.Lines[from-1].Text))+1 <= n {
		from--
		size += len([]rune(l.Lines[from].Text)) + 1
	}
	out := make([]string, 0, end-from)
	for _, x := range l.Lines[from:end] {
		out = append(out, x.Text)
	}
	return strings.Join(out, "\n")
}
