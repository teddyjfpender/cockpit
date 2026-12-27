package theme

import (
	"charm.land/tone"

	"github.com/teddyjfpender/cockpit/internal/engine/canvas"
)

var hex = canvas.Hex

func ramp(a, b, c, d, e uint32) [5]canvas.RGB {
	return [5]canvas.RGB{hex(a), hex(b), hex(c), hex(d), hex(e)}
}

// onDark and onLight are Perseverance's line colours for dark and bright sheets, with
// three more for the lines that only the full stack has.
var (
	onDark = [len(routes)]canvas.RGB{
		hex(0xF0463C), hex(0x2FB4EE), hex(0xF4F4F4), hex(0x35C46A), hex(0xFF8B1F), hex(0x12C2C5), hex(0x7AA2FF), hex(0xEA64AC),
		hex(0xDE932F), hex(0xF7AFC2), hex(0xA8B0B8), hex(0xAD93EC), hex(0x8FC91C), hex(0xE2C044), hex(0xFFD60A), hex(0x5FE0C8), hex(0xFF6B8A),
	}
	onLight = [len(routes)]canvas.RGB{
		hex(0xD91E14), hex(0x0079AD), hex(0x111111), hex(0x00702A), hex(0xC75F00), hex(0x007F82), hex(0x003688), hex(0x9B0056),
		hex(0x8F4E00), hex(0xB8506D), hex(0x5E666E), hex(0x5C429A), hex(0x4A7D00), hex(0x7D6400), hex(0x9A7400), hex(0x007A66), hex(0xB81E48),
	}
)

func charm(k tone.Key) canvas.RGB { return canvas.From(k) }

// All lists the themes. The first one is the default.
var All = []*Theme{
	{
		ID: "dusk", Name: "Jezero dusk", Blurb: "Sunset on Mars: rust all day, blue around the sun",
		BG: hex(0x0E0A09), Raise: hex(0x261A15), Line: hex(0x5A4237), Dim: hex(0xB09888), Text: hex(0xE6D8C9), Bright: hex(0xFFF7EC),
		Accent: hex(0x79C2F7), Ink: hex(0x04121D), Good: hex(0x8FD694), Warn: hex(0xFFC457), Bad: hex(0xFF6A55),
		Heat: ramp(0x3A231B, 0x8A3B22, 0xDB6530, 0xF9AE6B, 0xA9DBFF), Routes: onDark,
	},
	{
		ID: "interchange", Name: "Interchange", Blurb: "The schematic's own: black, white, and only the lines in colour",
		BG: hex(0x000000), Raise: hex(0x1F1F1F), Line: hex(0x4A4A4A), Dim: hex(0x9C9C9C), Text: hex(0xDCDCDC), Bright: hex(0xFFFFFF),
		Accent: hex(0xFFD300), Ink: hex(0x000000), Good: hex(0x5CD689), Warn: hex(0xFFB020), Bad: hex(0xFF5A4F),
		Heat: ramp(0x262626, 0x5C5C5C, 0x9C9C9C, 0xDCDCDC, 0xFFFFFF), Routes: onDark,
	},
	{
		ID: "blueprint", Name: "Blueprint", Blurb: "White ink on drafting blue",
		BG: hex(0x0A2350), Raise: hex(0x173A78), Line: hex(0x4A72B4), Dim: hex(0xA3C0EC), Text: hex(0xDDE9FF), Bright: hex(0xFFFFFF),
		Accent: hex(0xFFE27A), Ink: hex(0x1B1600), Good: hex(0x8CF0B4), Warn: hex(0xFFC46B), Bad: hex(0xFF9C8F),
		Heat: ramp(0x1C4388, 0x3E74C8, 0x7FB0F5, 0xC4DCFF, 0xFFFFFF),
		Routes: [len(routes)]canvas.RGB{
			hex(0xFF8278), hex(0x63CBFF), hex(0xFFFFFF), hex(0x62E294), hex(0xFFA552), hex(0x4FE3E6), hex(0xA6C0FF), hex(0xFF94CC),
			hex(0xF2B264), hex(0xFFC4D3), hex(0xC4CED9), hex(0xCDB9FF), hex(0xB4EA4E), hex(0xF2D368), hex(0xFFE042), hex(0x86F5E0), hex(0xFF9DB2),
		},
	},
	{
		ID: "phosphor", Name: "Phosphor", Blurb: "Green and white on black, at the highest contrast",
		BG: hex(0x000000), Raise: hex(0x07331A), Line: hex(0x188A46), Dim: hex(0x40D070), Text: hex(0x70FF96), Bright: hex(0xFFFFFF),
		Accent: hex(0x70FF96), Ink: hex(0x000000), Good: hex(0x70FF96), Warn: hex(0xF4F45A), Bad: hex(0xFF7A5C),
		Heat: ramp(0x0B4420, 0x107036, 0x24BE5C, 0x70FF96, 0xFFFFFF), Routes: onDark,
	},
	{
		ID: "abyss", Name: "Abyss", Blurb: "Living light in deep water",
		BG: hex(0x020B14), Raise: hex(0x0B2A3F), Line: hex(0x215470), Dim: hex(0x7FAFC4), Text: hex(0xC4E6F0), Bright: hex(0xF2FEFF),
		Accent: hex(0x3DF5C4), Ink: hex(0x00211A), Good: hex(0x5EEB9B), Warn: hex(0xFFD166), Bad: hex(0xFF7D8E),
		Heat: ramp(0x0A2B40, 0x0F6488, 0x18A6B8, 0x3DF5C4, 0xE6FFF7), Routes: onDark,
	},
	{
		ID: "cobra", Name: "Red cobra", Blurb: "After the emblem of cairo-vm-c",
		BG: hex(0x0C0506), Raise: hex(0x33100F), Line: hex(0x702824), Dim: hex(0xCB9A8E), Text: hex(0xF2DFCF), Bright: hex(0xFFFAF0),
		Accent: hex(0xFF5545), Ink: hex(0x1E0000), Good: hex(0xB6D66A), Warn: hex(0xFFC52E), Bad: hex(0xFF8FA0),
		Heat: ramp(0x3D1210, 0x8E1F18, 0xF03A2A, 0xFFB02E, 0xFFF3B8), Routes: onDark,
	},
	{
		ID: "charm", Name: "Charmtone", Blurb: "The house colours of the libraries underneath",
		BG: hex(0x15121C), Raise: hex(0x322B45), Line: hex(0x574E70), Dim: hex(0xA99FC2), Text: hex(0xDFDBEA), Bright: hex(0xFFFAF1),
		Accent: charm(tone.Dolly), Ink: hex(0x22002A), Good: charm(tone.Julep), Warn: charm(tone.Citron), Bad: hex(0xFF7598),
		Heat:   [5]canvas.RGB{hex(0x2E2646), charm(tone.Charple), charm(tone.Violet), charm(tone.Dolly), hex(0xFFE9FF)},
		Routes: onDark,
	},
	{
		ID: "timetable", Name: "Timetable", Blurb: "Black ink on a printed sheet, for bright rooms", Light: true,
		BG: hex(0xF7F7F4), Raise: hex(0xDFE3EC), Line: hex(0xA9ABB0), Dim: hex(0x5A5C63), Text: hex(0x26272B), Bright: hex(0x000000),
		Accent: hex(0x0019A8), Ink: hex(0xFFFFFF), Good: hex(0x00652B), Warn: hex(0x8A4B00), Bad: hex(0xB80F0A),
		Heat: ramp(0xD5DBEA, 0x9DB0DC, 0x5F7DC8, 0x2443B4, 0x000F6B), Routes: onLight,
	},
}
