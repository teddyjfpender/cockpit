package main

import (
	"image"
	"image/color"
	"image/draw"
	"os"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/light"
)

// painter turns cells into pixels the way kitty does: text from a font, blocks and lines
// drawn to fill the cell exactly.
type painter struct {
	faces  [2]font.Face // regular, bold
	cw, ch int
	ascent int
}

func newPainter(regular, bold string, size float64) (*painter, error) {
	p := &painter{}
	for i, path := range []string{regular, bold} {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		f, err := opentype.Parse(b)
		if err != nil {
			return nil, err
		}
		p.faces[i], err = opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			return nil, err
		}
	}
	adv, _ := p.faces[0].GlyphAdvance('M')
	m := p.faces[0].Metrics()
	p.cw = adv.Round()
	p.ch = (m.Ascent + m.Descent).Ceil()
	p.ascent = m.Ascent.Ceil()
	return p, nil
}

func (p *painter) paint(c canvas.Canvas) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, c.W*p.cw, c.H*p.ch))
	for y := range c.H {
		for x := range c.W {
			cell := c.At(x, y)
			fill(img, x*p.cw, y*p.ch, p.cw, p.ch, cell.Bg.Color())
		}
	}
	for y := range c.H {
		for x := range c.W {
			cell := c.At(x, y)
			if cell.R > ' ' {
				p.glyph(img, x*p.cw, y*p.ch, cell)
			}
		}
	}
	return img
}

func fill(img draw.Image, x, y, w, h int, c color.Color) {
	draw.Draw(img, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
}

func (p *painter) glyph(img *image.RGBA, x, y int, c canvas.Cell) {
	col := c.Fg.Color()
	w, h := p.cw, p.ch
	if bits, ok := light.Bits(c.R); ok {
		braille := c.R >= 0x2800 && c.R <= 0x28ff
		for i := range 8 {
			if bits&(1<<i) == 0 {
				continue
			}
			px, py := i%2, i/2
			x0, x1 := x+px*w/2, x+(px+1)*w/2
			y0, y1 := y+py*h/4, y+(py+1)*h/4
			if braille {
				d := max(w/5, 2)
				fill(img, (x0+x1)/2-d/2, (y0+y1)/2-d/2, d, d, col)
				continue
			}
			fill(img, x0, y0, x1-x0, y1-y0, col)
		}
		return
	}
	switch {
	case c.R == '▀':
		fill(img, x, y, w, h/2, col)
		return
	case c.R >= '▁' && c.R <= '█':
		n := int(c.R-'▁') + 1
		k := h * n / 8
		fill(img, x, y+h-k, w, k, col)
		return
	case c.R >= '▉' && c.R <= '▏':
		n := 8 - int(c.R-'▉') - 1
		fill(img, x, y, w*n/8, h, col)
		return
	case c.R == '▐':
		fill(img, x+w/2, y, w-w/2, h, col)
		return
	}
	if p.line(img, x, y, c.R, col) {
		return
	}
	face := p.faces[0]
	if c.Attr&canvas.Bold != 0 {
		face = p.faces[1]
	}
	d := font.Drawer{Dst: img, Src: image.NewUniform(col), Face: face, Dot: fixed.P(x, y+p.ascent)}
	d.DrawString(string(c.R))
	if c.Attr&canvas.Underline != 0 {
		fill(img, x, y+p.ascent+2, w, 1, col)
	}
	if c.Attr&canvas.Strike != 0 {
		fill(img, x, y+h/2, w, 1, col)
	}
}

// line draws the box characters that must meet their neighbours: left, right, up and
// down, each thin or heavy.
func (p *painter) line(img *image.RGBA, x, y int, r rune, col color.Color) bool {
	arms, ok := map[rune][4]int{
		'─': {1, 1}, '━': {2, 2}, '╸': {2, 0}, '╋': {2, 2, 2, 2}, '┏': {0, 2, 0, 2}, '┓': {2, 0, 0, 2}, '┗': {0, 2, 2, 0}, '┛': {2, 0, 2, 0},
		'┣': {0, 2, 2, 2}, '┫': {2, 0, 2, 2}, '┳': {2, 2, 0, 2}, '┻': {2, 2, 2, 0}, '╹': {0, 0, 2, 0}, '╻': {0, 0, 0, 2}, '╺': {0, 2}, '│': {0, 0, 1, 1}, '┃': {0, 0, 2, 2}, '┍': {0, 2, 0, 1}, '┑': {2, 0, 0, 1}, '╰': {0, 1, 1, 0}, '╯': {1, 0, 1, 0},
		'┌': {0, 1, 0, 1}, '┐': {1, 0, 0, 1}, '└': {0, 1, 1, 0}, '┘': {1, 0, 1, 0}, '├': {0, 1, 1, 1}, '┤': {1, 0, 1, 1}, '┼': {1, 1, 1, 1}, '┴': {1, 1, 1, 0}, '┬': {1, 1, 0, 1},
	}[r]
	if !ok {
		return false
	}
	thin := max(1, p.cw/9)
	cx, cy := x+p.cw/2, y+p.ch/2
	t := func(n int) int { return thin * n }
	if n := t(arms[0]); n > 0 {
		fill(img, x, cy-n/2, p.cw/2+n/2+1, n, col)
	}
	if n := t(arms[1]); n > 0 {
		fill(img, cx-n/2, cy-n/2, p.cw-p.cw/2+n/2, n, col)
	}
	if n := t(arms[2]); n > 0 {
		fill(img, cx-n/2, y, n, p.ch/2+n/2, col)
	}
	if n := t(arms[3]); n > 0 {
		fill(img, cx-n/2, cy-n/2, n, p.ch-p.ch/2+n/2, col)
	}
	return true
}
