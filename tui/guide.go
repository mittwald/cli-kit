package tui

import "slices"

// Guide is a column the titles of panels line up on: the text after the
// badge of a panel's title starts at it, so the titles of the panels of a
// page read as one column with the page name in the title bar or the
// second column of a table. Hand one guide to what sets it and to the
// panels that follow it:
//
//	g := tui.NewGuide()
//	bar := tui.NewTitleBar(left, right).SetGuide(g) // the text after a Tab
//	list.SetGuide(g)                                // its second column
//	panel.SetGuide(g)                               // its title follows
//
// Of what a frame draws, the title bar's Tab sets the guide first, then
// the first table with a header, then the first panel's own title. A panel
// drawn before what sets the guide is drawn again in the same frame, once
// the guide is known. Panels without a guide, such as those of dialogs,
// keep their titles as they are.
type Guide struct {
	// at is the column of the last frame, -1 for none; offer and rank are
	// the best this frame has offered so far.
	at, offer, rank int
}

// The ranks of what offers a guide its column, the highest winning.
const (
	rankTitle = iota
	rankTable
	rankBar
)

// NewGuide returns a guide that is not set yet.
func NewGuide() *Guide { return &Guide{at: -1, offer: -1, rank: -1} }

// propose offers x, a column of the screen, at rank in the frame f draws,
// for the next frame; the first offer of the highest rank wins.
func (g *Guide) propose(f *frame, x, rank int) {
	if g == nil || f == nil {
		return
	}
	f.use(g)
	if rank > g.rank {
		g.offer, g.rank = x, rank
	}
}

// use records that the frame drew with g, so it settles g at its end.
func (f *frame) use(g *Guide) {
	if !slices.Contains(f.guides, g) {
		f.guides = append(f.guides, g)
	}
}

// settle moves the offers of the frame to the guides it drew with and
// reports whether one moved, so the frame is to be drawn again.
func (f *frame) settle() bool {
	moved := false
	for _, g := range f.guides {
		if g.offer != g.at {
			g.at, moved = g.offer, true
		}
		g.offer, g.rank = -1, -1
	}
	return moved
}

// column is how far right of x, on the canvas, the text after a title
// starts by g, or 0 where g is not set or not right of x.
func (g *Guide) column(c Canvas, x int) int {
	if g == nil || g.at <= c.x+x {
		return 0
	}
	return g.at - c.x
}
