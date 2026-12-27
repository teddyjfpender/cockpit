package kit

import (
	"strings"
	"unicode"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/theme"
	"github.com/teddyjfpender/cockpit/internal/ui/frame"
)

// BigH is the height of [Big] letters in rows.
const BigH = 3

// Each letter is five rows of up to five pixels.
var letters = map[rune]string{
	'0': "███ █ █ █ █ █ █ ███", '1': "██. .█. .█. .█. ███", '2': "███ ..█ ███ █.. ███", '3': "███ ..█ .██ ..█ ███", '4': "█.█ █.█ ███ ..█ ..█",
	'5': "███ █.. ███ ..█ ███", '6': "███ █.. ███ █.█ ███", '7': "███ ..█ ..█ .█. .█.", '8': "███ █.█ ███ █.█ ███", '9': "███ █.█ ███ ..█ ███",
	'A': "███ █.█ ███ █.█ █.█", 'B': "██. █.█ ██. █.█ ██.", 'C': "███ █.. █.. █.. ███", 'D': "██. █.█ █.█ █.█ ██.", 'E': "███ █.. ██. █.. ███",
	'F': "███ █.. ██. █.. █..", 'G': "███ █.. █.█ █.█ ███", 'H': "█.█ █.█ ███ █.█ █.█", 'I': "███ .█. .█. .█. ███", 'J': "..█ ..█ ..█ █.█ ███",
	'K': "█.█ █.█ ██. █.█ █.█", 'L': "█.. █.. █.. █.. ███", 'M': "█...█ ██.██ █.█.█ █...█ █...█", 'N': "█..█ ██.█ █.██ █..█ █..█", 'O': "███ █.█ █.█ █.█ ███",
	'P': "███ █.█ ███ █.. █..", 'Q': "███ █.█ █.█ ███ ..█", 'R': "███ █.█ ██. █.█ █.█", 'S': "███ █.. ███ ..█ ███", 'T': "███ .█. .█. .█. .█.",
	'U': "█.█ █.█ █.█ █.█ ███", 'V': "█.█ █.█ █.█ █.█ .█.", 'W': "█...█ █...█ █.█.█ ██.██ █...█", 'X': "█.█ █.█ .█. █.█ █.█", 'Y': "█.█ █.█ .█. .█. .█.",
	'Z': "███ ..█ .█. █.. ███", '.': ". . . . █", ',': ". . . █ █", '-': "... ... ███ ... ...", '+': "... .█. ███ .█. ...", '×': "... █.█ .█. █.█ ...",
	'%': "█..█ ...█ .██. █... █..█", '$': ".█. ███ ██. .██ ███", '/': "..█ ..█ .█. █.. █..", ':': ". █ . █ .", ' ': ".. .. .. .. ..",
}

func glyph(r rune) []string {
	if r == '0' {
		return []string{"███", "█.█", "█.█", "█.█", "███"}
	}
	g, ok := letters[unicode.ToUpper(r)]
	if !ok {
		g = letters[' ']
	}
	return strings.Fields(g)
}

// BigWidth is how many columns a text takes in big letters.
func BigWidth(s string) int {
	w := 0
	for _, r := range s {
		w += canvas.Width(strings.ReplaceAll(glyph(r)[0], "█", ".")) + 1
	}
	return max(w-1, 0)
}

// UpDown is the colour of a number that is better above base and worse below it. A number
// without a direction is Bright, which is white on dark themes and black on light ones.
func UpDown(th *theme.Theme, v, base float64) canvas.RGB {
	switch {
	case v > base:
		return th.Good
	case v < base:
		return th.Bad
	}
	return th.Bright
}

// Big writes big letters, three rows high, made of half blocks. They have one colour: a
// colour says something, and a gradient over a number would say nothing.
func Big(f *frame.Frame, x, y int, s string, col canvas.RGB) int {
	for _, r := range s {
		g := glyph(r)
		rows := make([][]rune, 6)
		for i := range 5 {
			rows[i] = []rune(g[i])
		}
		w := len(rows[0])
		for row := range BigH {
			for i := range w {
				up := rows[row*2][i] == '█'
				down := rows[row*2+1] != nil && rows[row*2+1][i] == '█'
				mark := rune(0)
				switch {
				case up && down:
					mark = '█'
				case up:
					mark = '▀'
				case down:
					mark = '▄'
				}
				if mark != 0 {
					f.Put(x+i, y+row, mark, col)
				}
			}
		}
		x += w + 1
	}
	return x
}
