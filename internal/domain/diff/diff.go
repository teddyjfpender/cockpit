// Package diff turns unified patches into something that can be drawn: files, hunks and
// numbered lines, with the words that changed inside a replaced line.
package diff

import (
	"path"
	"strconv"
	"strings"
)

// Status is what happened to a file.
type Status uint8

// File statuses.
const (
	Modified Status = iota
	Added
	Removed
	Renamed
)

// String is the single letter shown for a status.
func (s Status) String() string { return [...]string{"M", "A", "D", "R"}[s] }

// Op is what a line does.
type Op uint8

// Line operations.
const (
	Same Op = iota
	Add
	Del
)

// Span is a byte range within a line.
type Span struct{ From, To int }

// Line is one line of a hunk. Old and New are 1-based, or 0 where the line is absent.
type Line struct {
	Op       Op
	Old, New int
	Text     string
	Words    []Span // changed parts, when the line replaces a similar one
}

// Hunk is one run of changes with its context.
type Hunk struct {
	OldStart, NewStart int
	Section            string // the function or heading git found above it
	Lines              []Line
}

// File is one file of a change.
type File struct {
	Path, OldPath        string
	Status               Status
	Additions, Deletions int
	Hunks                []Hunk
	Note                 string // why there are no hunks, when there are none
}

// Dir is the directory part of the path, with a final slash.
func (f File) Dir() string { d, _ := path.Split(f.Path); return d }

// Base is the file's own name.
func (f File) Base() string { return path.Base(f.Path) }

// Rows is how many lines the file's hunks draw, with one header each.
func (f File) Rows() int {
	n := 0
	for _, h := range f.Hunks {
		n += len(h.Lines) + 1
	}
	return n
}

// ParseHunks reads the body of one file's patch, from its first @@ line. Lines that make
// no sense are skipped, so a truncated patch still shows what it holds.
func ParseHunks(patch string) []Hunk {
	var out []Hunk
	var cur *Hunk
	oldN, newN := 0, 0
	patch = strings.ToValidUTF8(patch, "\ufffd") // sources come in every encoding
	for line := range strings.SplitSeq(strings.TrimSuffix(patch, "\n"), "\n") {
		if strings.HasPrefix(line, "@@") {
			h, ok := parseHeader(line)
			if !ok {
				continue
			}
			out = append(out, h)
			cur = &out[len(out)-1]
			oldN, newN = h.OldStart, h.NewStart
			continue
		}
		if cur == nil {
			continue
		}
		op, text := byte(' '), ""
		if line != "" {
			op, text = line[0], line[1:]
		}
		switch op {
		case '+':
			cur.Lines = append(cur.Lines, Line{Op: Add, New: newN, Text: text})
			newN++
		case '-':
			cur.Lines = append(cur.Lines, Line{Op: Del, Old: oldN, Text: text})
			oldN++
		case ' ':
			cur.Lines = append(cur.Lines, Line{Old: oldN, New: newN, Text: text})
			oldN, newN = oldN+1, newN+1
		}
	}
	for i := range out {
		markWords(out[i].Lines)
	}
	return out
}

// parseHeader reads "@@ -a,b +c,d @@ section".
func parseHeader(s string) (Hunk, bool) {
	body, section, ok := strings.Cut(strings.TrimPrefix(s, "@@"), "@@")
	f := strings.Fields(body)
	if !ok || len(f) != 2 || f[0][0] != '-' || f[1][0] != '+' {
		return Hunk{}, false
	}
	start := func(s string) (int, bool) {
		n, _, _ := strings.Cut(s[1:], ",")
		v, err := strconv.Atoi(n)
		return v, err == nil
	}
	o, ok1 := start(f[0])
	n, ok2 := start(f[1])
	return Hunk{OldStart: o, NewStart: n, Section: strings.TrimSpace(section)}, ok1 && ok2
}

// Parse reads a whole multi-file patch, as git writes it.
func Parse(patch string) []File {
	var out []File
	for i, part := range strings.Split("\n"+patch, "\ndiff --git ") {
		if i == 0 {
			continue
		}
		out = append(out, parseFile(part))
	}
	return out
}

func parseFile(s string) File {
	head, body, _ := strings.Cut(s, "\n@@")
	var f File
	first, rest, _ := strings.Cut(head, "\n")
	if a, b, ok := strings.Cut(first, " b/"); ok {
		f.OldPath, f.Path = strings.TrimPrefix(a, "a/"), b
	}
	for l := range strings.SplitSeq(rest, "\n") {
		switch {
		case strings.HasPrefix(l, "new file"):
			f.Status = Added
		case strings.HasPrefix(l, "deleted file"):
			f.Status = Removed
		case strings.HasPrefix(l, "rename from "):
			f.Status = Renamed
		case strings.HasPrefix(l, "Binary files"):
			f.Note = "Binary file"
		}
	}
	if body != "" {
		f.Hunks = ParseHunks("@@" + body)
	}
	f.Additions, f.Deletions = Count(f.Hunks)
	return f
}

// Count sums the added and removed lines.
func Count(hs []Hunk) (added, removed int) {
	for _, h := range hs {
		for _, l := range h.Lines {
			switch l.Op {
			case Add:
				added++
			case Del:
				removed++
			case Same:
			}
		}
	}
	return added, removed
}
