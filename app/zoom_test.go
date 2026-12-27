package main

import "testing"

func TestZoomed(t *testing.T) {
	for name, c := range map[string]struct{ x, screenX, screenW, wantX, wantW float64 }{
		"a laptop is filled":                 {200, 0, 1728, 0, 1728},
		"an ultrawide keeps its place":       {700, 0, 3440, 700, zoomWidth},
		"too far right comes back whole":     {3000, 0, 3440, 3440 - zoomWidth, zoomWidth},
		"off the left comes back whole":      {-300, 0, 3440, 0, zoomWidth},
		"a second screen, left of the first": {-2500, -3440, 3440, -2500, zoomWidth},
		"a Dock at the side is left alone":   {0, 80, 3360, 80, zoomWidth},
	} {
		if x, w := zoomed(c.x, c.screenX, c.screenW); x != c.wantX || w != c.wantW {
			t.Errorf("%s: %v wide at %v, want %v at %v", name, w, x, c.wantW, c.wantX)
		}
	}
}
