package bigtext

import (
	"math/bits"
	"strings"

	"github.com/mittwald/cli-kit/term"
)

// Font selects how the pixels of a letter occupy terminal cells.
type Font string

// BannerHeight includes the row of shadow below the letters.
const BannerHeight = 6

const (
	// Large draws seven rows of double-width blocks.
	Large Font = "large"
	// Banner draws six rows with a solid face and a double-line shadow.
	Banner Font = "banner"
	// Solid draws the five-row face of Banner without the shadow.
	Solid Font = "solid"
	// Mini packs the solid face into three rows.
	Mini Font = "mini"
	// Matrix draws a seven-row dot matrix.
	Matrix Font = "matrix"
	// Block draws four rows of half blocks.
	Block Font = "block"
	// Compact draws four rows of quarter blocks.
	Compact Font = "compact"
	// Dots draws two rows of braille dots.
	Dots Font = "dots"
)

// Fonts lists the choices in display order.
var Fonts = []Font{Banner, Block, Large, Solid, Mini, Compact, Matrix, Dots}

// Height returns the font's natural height in rows.
func (f Font) Height() int {
	switch f {
	case Large, Matrix:
		return 7
	case Solid:
		return 5
	case Block, Compact:
		return 4
	case Mini:
		return 3
	case Dots:
		return 2
	default:
		return BannerHeight
	}
}

// Options configures Render. A zero width or height leaves that dimension
// unrestricted. The default font is Banner.
type Options struct {
	Font          Font
	Width, Height int
}

// Render turns a single line into a heading. When space is tight it tries
// successively smaller fonts, then plain text. The font covers printable
// ASCII in capitals and German umlauts. Other scripts keep the entire
// original label in plain text. Empty input produces no rows.
func Render(text string, opts Options) []string {
	text = term.PlainLine(text)
	if text == "" {
		return nil
	}
	plain := func() []string {
		if opts.Width > 0 {
			text = term.Truncate(text, opts.Width)
		}
		return []string{text}
	}
	caps := strings.ToUpper(strings.ReplaceAll(text, "ß", "SS"))
	fits := func(width, height int) bool {
		return (opts.Width <= 0 || width <= opts.Width) && (opts.Height <= 0 || height <= opts.Height)
	}
	font := opts.Font
	if font == "" {
		font = Banner
	}
	if font == Banner || font == Solid || font == Mini {
		face := font
		if face == Banner && opts.Height == 5 {
			face = Solid
		}
		if opts.Height == 3 {
			face = Mini
		}
		if fits(0, face.Height()) {
			if rows := faceRows(caps, opts.Width, face); rows != nil {
				return rows
			}
		}
	}
	var columns []byte
	for _, r := range caps {
		g, ok := glyphs[r]
		if !ok {
			return plain()
		}
		if len(columns) > 0 {
			columns = append(columns, 0)
		}
		var used byte
		for _, row := range g {
			used |= row
		}
		width := bits.Len8(used)
		if r == ' ' {
			width = 3
		}
		for x := width - 1; x >= 0; x-- {
			var col byte
			for y, row := range g {
				col |= ((row >> x) & 1) << y
			}
			columns = append(columns, col)
		}
		// Even the narrowest font needs one cell per pair of columns.
		if opts.Width > 0 && (len(columns)+1)/2 > opts.Width {
			return plain()
		}
	}

	w := len(columns)
	switch font {
	case Large, Matrix:
		columnsPerPixel := 1
		if font == Large {
			columnsPerPixel = 2
		}
		if fits(w*columnsPerPixel, font.Height()) {
			return render(columns, font)
		}
		fallthrough
	case Banner, Solid, Block:
		if fits(w, 4) {
			return render(columns, Block)
		}
		fallthrough
	case Compact:
		if fits((w+1)/2, 4) {
			return render(columns, Compact)
		}
		fallthrough
	case Mini, Dots:
		if fits((w+1)/2, 2) {
			return render(columns, Dots)
		}
	}
	return plain()
}

var (
	halves   = []rune(" ▀▄█")
	quarters = []rune(" ▘▖▌▝▀▞▛▗▚▄▙▐▜▟█")
)

func render(columns []byte, font Font) []string {
	rows := make([]string, font.Height())
	columns = append(columns, 0) // Right half of an odd final column.
	for y := range rows {
		var line strings.Builder
		for x := 0; x < len(columns)-1; x++ {
			left, right := columns[x], columns[x+1]
			switch font {
			case Large:
				line.WriteString([2]string{"  ", "██"}[left>>y&1])
			case Matrix:
				line.WriteString([2]string{" ", "●"}[left>>y&1])
			case Block:
				line.WriteRune(halves[left>>(2*y)&3])
			case Compact:
				line.WriteRune(quarters[(left>>(2*y)&3)|(right>>(2*y)&3)<<2])
				x++
			case Dots:
				// Braille numbers the top three dots of each column
				// first, then the bottom pair.
				l, r := left>>(4*y)&15, right>>(4*y)&15
				dots := (l & 7) | (r&7)<<3 | (l&8)<<3 | (r&8)<<4
				if dots == 0 {
					line.WriteByte(' ')
				} else {
					line.WriteRune(0x2800 + rune(dots))
				}
				x++
			}
		}
		rows[y] = strings.TrimRight(line.String(), " ")
	}
	return rows
}
