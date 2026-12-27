package kit

import (
	"path"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/theme"
)

// Token is what a piece of source code is.
type Token uint8

// Tokens that get a colour of their own.
const (
	Plain Token = iota
	Keyword
	Type
	Func
	String
	Number
	Comment
	Mark
)

// Run is a stretch of a line, up to byte End, of one kind.
type Run struct {
	End   int
	Token Token
}

// Shade is the colour of a token.
func Shade(th *theme.Theme, t Token) canvas.RGB {
	switch t {
	case Keyword:
		return th.Route("piccadilly")
	case Type:
		return th.Route("dlr")
	case Func:
		return th.Bright
	case String:
		return th.Route("lioness")
	case Number:
		return th.Route("overground")
	case Comment:
		return th.Dim
	case Mark:
		return canvas.Mix(th.Text, th.Dim, 0.5)
	case Plain:
	}
	return th.Text
}

// Highlight splits lines of a file into runs. It returns nil for a language it doesn't
// know, which means: draw them plain.
func Highlight(file string, lines []string) [][]Run {
	lx := lexers.Match(path.Base(file))
	if lx == nil && strings.HasSuffix(file, ".cairo") {
		lx = lexers.Get("rust") // the closest relative
	}
	if lx == nil {
		return nil
	}
	it, err := chroma.Coalesce(lx).Tokenise(nil, strings.Join(lines, "\n")+"\n")
	if err != nil {
		return nil
	}
	out := make([][]Run, len(lines))
	row, col := 0, 0
	for _, t := range it.Tokens() {
		k := kind(t.Type)
		for i, part := range strings.Split(t.Value, "\n") {
			if i > 0 {
				row, col = row+1, 0
			}
			if part != "" && row < len(out) {
				col += len(part)
				out[row] = append(out[row], Run{col, k})
			}
		}
	}
	return out
}

func kind(t chroma.TokenType) Token {
	switch {
	case t == chroma.KeywordType || t == chroma.NameClass || t == chroma.NameBuiltin || t == chroma.CommentPreproc:
		return Type
	case t.InCategory(chroma.Keyword):
		return Keyword
	case t == chroma.NameFunction || t == chroma.NameTag:
		return Func
	case t.InSubCategory(chroma.LiteralString):
		return String
	case t.InSubCategory(chroma.LiteralNumber):
		return Number
	case t.InCategory(chroma.Comment):
		return Comment
	case t.InCategory(chroma.Operator) || t.InCategory(chroma.Punctuation):
		return Mark
	}
	return Plain
}
