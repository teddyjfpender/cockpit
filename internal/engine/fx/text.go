package fx

import "github.com/teddyjfpender/cockpit/internal/engine/motion"

// cipher is what letters look like before they are decoded. All are one cell wide.
var cipher = []rune("▖▗▘▙▚▛▜▝▞▟#%&*+=<>/\\01")

// Decode reveals text from left to right, with a few unsettled letters at the edge.
// t runs from 0 (nothing) to 1 (the text itself).
func Decode(s string, t, now float64) string {
	if t >= 1 {
		return s
	}
	rs := []rune(s)
	edge := t * float64(len(rs)+6)
	for i, r := range rs {
		switch d := edge - float64(i); {
		case d >= 6 || r == ' ':
		case d <= 0:
			rs[i] = ' '
		default:
			rs[i] = cipher[int(motion.Hash(i, int(now*24))*float64(len(cipher)))]
		}
	}
	return string(rs)
}
