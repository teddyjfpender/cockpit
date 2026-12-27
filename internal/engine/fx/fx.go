// Package fx holds shaders: functions that rewrite a finished frame, cell by cell.
//
// Contract: an effect only reads and writes the canvas it is given. It never knows what
// is drawn there, so any effect works over any screen.
package fx

import (
	"math"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
	"github.com/teddyjfpender/cockpit/internal/engine/motion"
)

// Dim pushes a frame back so that something in front of it stands out.
func Dim(c canvas.Canvas, bg canvas.RGB, k float64) {
	c.Map(func(_, _ int, cell canvas.Cell) canvas.Cell {
		cell.Fg = canvas.Mix(cell.Fg, bg, k)
		cell.Bg = canvas.Mix(cell.Bg, bg, k)
		cell.Attr &^= canvas.Bold
		return cell
	})
}

// PowerOn opens the frame like a cathode-ray tube: a point, a line, then the picture.
func PowerOn(c canvas.Canvas, bg, beam canvas.RGB, t float64) {
	if t >= 1 {
		return
	}
	wide := motion.OutExpo(t / 0.45)
	tall := motion.OutCubic((t - 0.35) / 0.65)
	hw := wide * float64(c.W) / 2
	hh := max(tall*float64(c.H)/2, 0.5)
	heat := 1 - tall
	c.Map(func(x, y int, cell canvas.Cell) canvas.Cell {
		dx := math.Abs(float64(x) + 0.5 - float64(c.W)/2)
		dy := math.Abs(float64(y) + 0.5 - float64(c.H)/2)
		if dx > hw || dy > hh {
			return canvas.Cell{Bg: bg}
		}
		cell.Fg = canvas.Mix(cell.Fg, beam, heat)
		cell.Bg = canvas.Mix(cell.Bg, beam, heat*heat*0.8)
		return cell
	})
}
