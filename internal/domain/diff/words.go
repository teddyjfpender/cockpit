package diff

import (
	"slices"
	"unicode"
)

// wordLimit bounds the comparison, which is quadratic in the number of words.
const wordLimit = 160

// markWords finds runs of removed lines followed by as many or fewer added lines, pairs
// them in order, and marks what differs within each pair.
func markWords(lines []Line) {
	for i := 0; i < len(lines); {
		if lines[i].Op != Del {
			i++
			continue
		}
		d := i
		for i < len(lines) && lines[i].Op == Del {
			i++
		}
		a := i
		for i < len(lines) && lines[i].Op == Add {
			i++
		}
		for k := range min(a-d, i-a) {
			lines[d+k].Words, lines[a+k].Words = compare(lines[d+k].Text, lines[a+k].Text)
		}
	}
}

// split cuts a line into identifiers, runs of blanks, and single other characters.
func split(s string) []Span {
	class := func(r rune) int {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			return 1
		case unicode.IsSpace(r):
			return 2
		}
		return 0
	}
	var out []Span
	last := -1
	for i, r := range s {
		c := class(r)
		if c != 0 && c == last {
			out[len(out)-1].To = i + len(string(r))
			continue
		}
		out = append(out, Span{i, i + len(string(r))})
		last = c
	}
	return out
}

// compare marks the words of a and b outside their longest common subsequence. Lines
// that share too little get no marks: colouring all of a line says nothing.
func compare(a, b string) (da, db []Span) {
	wa, wb := split(a), split(b)
	if len(wa) == 0 || len(wb) == 0 || len(wa) > wordLimit || len(wb) > wordLimit {
		return nil, nil
	}
	n := len(wb) + 1
	lcs := make([]int, (len(wa)+1)*n)
	for i, v := range slices.Backward(wa) {
		for j, w := range slices.Backward(wb) {
			if a[v.From:v.To] == b[w.From:w.To] {
				lcs[i*n+j] = lcs[(i+1)*n+j+1] + 1
			} else {
				lcs[i*n+j] = max(lcs[(i+1)*n+j], lcs[i*n+j+1])
			}
		}
	}
	if lcs[0]*5 < max(len(wa), len(wb))*2 {
		return nil, nil
	}
	i, j := 0, 0
	for i < len(wa) && j < len(wb) {
		switch {
		case a[wa[i].From:wa[i].To] == b[wb[j].From:wb[j].To]:
			i, j = i+1, j+1
		case lcs[(i+1)*n+j] >= lcs[i*n+j+1]:
			da = join(da, wa[i])
			i++
		default:
			db = join(db, wb[j])
			j++
		}
	}
	for ; i < len(wa); i++ {
		da = join(da, wa[i])
	}
	for ; j < len(wb); j++ {
		db = join(db, wb[j])
	}
	return da, db
}

func join(s []Span, w Span) []Span {
	if k := len(s) - 1; k >= 0 && s[k].To == w.From {
		s[k].To = w.To
		return s
	}
	return append(s, w)
}
