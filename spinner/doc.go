// Package spinner provides looping terminal animations and a single-line
// indicator for work with no known completion percentage.
//
// Use [Start] to animate a label on a terminal. Defer [Spinner.Stop] so
// the line is cleared and the cursor restored, even on an early return.
// Use [Spinner.Finish] to leave a result in the scrollback. A pipe or file
// receives just that result.
//
// For output already redrawn by a live block or widget, use
// [Animation.Frame] with the elapsed time in the existing redraw loop.
package spinner
