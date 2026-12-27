package theme

import (
	"math"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
)

func luminance(c canvas.RGB) float64 {
	f := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
}
