package diff

import "time"

// Thread is what reviewers say about one line of a change.
type Thread struct {
	Path     string
	Line     int  // 0 if the line is no longer part of the change, or File is set
	File     bool // it is about the whole file
	Old      bool // the line is on the old side
	Resolved bool
	Remarks  []Remark
	More     int // remarks that were not read
}

// Remark is one message in a thread.
type Remark struct {
	Author, Body string
	At           time.Time
}

// At reports whether the thread is about this line.
func (t *Thread) At(l *Line) bool {
	switch {
	case l == nil || t.Line == 0:
		return false
	case t.Old:
		return l.Old == t.Line && l.Op != Add
	}
	return l.New == t.Line && l.Op != Del
}
