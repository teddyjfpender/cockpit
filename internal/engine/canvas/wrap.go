package canvas

import "strings"

// Wrap breaks text into lines of at most w cells, at spaces where it can.
func Wrap(s string, w int) []string {
	if w <= 0 {
		return nil
	}
	var out []string
	for para := range strings.SplitSeq(s, "\n") {
		out = append(out, wrapLine(para, w)...)
	}
	return out
}

func wrapLine(s string, w int) []string {
	var out []string
	line, n := "", 0
	flush := func() { out = append(out, line); line, n = "", 0 }
	for word := range strings.FieldsSeq(s) {
		ww := Width(word)
		if n > 0 && n+1+ww > w {
			flush()
		}
		for ww > w { // a word longer than the line is cut hard
			head := hardCut(word, w)
			out = append(out, head)
			word = word[len(head):]
			ww = Width(word)
		}
		if n > 0 {
			line, n = line+" ", n+1
		}
		line, n = line+word, n+ww
	}
	flush()
	return out
}

func hardCut(s string, w int) string {
	n := 0
	for i, r := range s {
		rw := RuneWidth(r)
		if n+rw > w && i > 0 {
			return s[:i]
		}
		n += rw
	}
	return s
}
