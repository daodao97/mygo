//go:build darwin && !ios

package darwin

import "testing"

func TestTabletTilt(t *testing.T) {
	for _, c := range []struct {
		tilt NSPoint
		x, y int
	}{
		{NSPoint{}, 0, 0},
		{NSPoint{X: 0.5}, 45, 0}, // leaning right
		{NSPoint{X: -1}, -90, 0},
		{NSPoint{Y: 0.5}, 0, -45}, // away from the user
		{NSPoint{Y: -1}, 0, 90},   // toward the user
		{NSPoint{X: 2, Y: 2}, 90, -90},
	} {
		if x, y := tabletTilt(c.tilt); x != c.x || y != c.y {
			t.Errorf("tabletTilt(%v) = %d, %d, want %d, %d", c.tilt, x, y, c.x, c.y)
		}
	}
}

func TestNormalizeTabletTwist(t *testing.T) {
	for _, c := range []struct {
		degrees float64
		want    int
	}{
		{-1, 359}, {0, 0}, {90, 90}, {359, 359}, {360, 0}, {721, 1}, {359.6, 0},
	} {
		if got := normalizeTwist(c.degrees); got != c.want {
			t.Errorf("normalizeTwist(%v) = %d, want %d", c.degrees, got, c.want)
		}
	}
}
