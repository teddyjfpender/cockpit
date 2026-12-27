package canvas

import (
	"fmt"
	"image/color"
)

// RGB is a 24-bit colour. It is comparable and small, so cells can hold it by value.
type RGB struct{ R, G, B uint8 }

// Hex builds a colour from a 0xRRGGBB literal.
func Hex(v uint32) RGB {
	return RGB{uint8(v >> 16 & 0xff), uint8(v >> 8 & 0xff), uint8(v & 0xff)}
}

// From converts any [color.Color], dropping its alpha.
func From(c color.Color) RGB {
	r, g, b, _ := c.RGBA()
	return RGB{uint8(r >> 8 & 0xff), uint8(g >> 8 & 0xff), uint8(b >> 8 & 0xff)}
}

// Color converts to the standard library's colour, for Lip Gloss and friends.
func (c RGB) Color() color.Color { return color.RGBA{c.R, c.G, c.B, 0xff} }

// String is the #rrggbb form.
func (c RGB) String() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// Luma is the perceived brightness, 0 to 1.
func (c RGB) Luma() float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
}

// Mix moves a towards b by t, clamped to 0..1.
func Mix(a, b RGB, t float64) RGB {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	k := int32(t * 256)
	return RGB{lerp8(a.R, b.R, k), lerp8(a.G, b.G, k), lerp8(a.B, b.B, k)}
}

func lerp8(a, b uint8, k int32) uint8 {
	return uint8((int32(a) + ((int32(b)-int32(a))*k)>>8) & 0xff)
}

// Ramp samples evenly spaced stops at t, 0 to 1.
func Ramp(stops []RGB, t float64) RGB {
	switch {
	case len(stops) == 0:
		return RGB{}
	case t <= 0 || len(stops) == 1:
		return stops[0]
	case t >= 1:
		return stops[len(stops)-1]
	}
	p := t * float64(len(stops)-1)
	i := int(p)
	return Mix(stops[i], stops[i+1], p-float64(i))
}
