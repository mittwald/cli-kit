// Package motion shares animation patterns between terminal renderers.
package motion

import "math"

// Heat returns a looping flame intensity from zero to one. The bottom
// of the flame (height zero) stays hotter as the tips move upward.
func Heat(phase, column, height float64) float64 {
	t := 2*math.Pi*phase - height*2
	flicker := 0.21*math.Sin(t*3+column*0.49) + 0.14*math.Sin(t*5-column*1.1) +
		0.10*math.Sin(t*7+column*0.23)
	return min(1, max(0, 0.8-0.58*height+flicker))
}
