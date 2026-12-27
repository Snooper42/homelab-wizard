package main

// On a screen far wider than the app's pages, the green button makes the window as wide as they need and as tall as the
// screen, as Safari's zoom does, where filling the screen left most of it empty (the owner's ultrawide, Dec 26).

const (
	// zoomWidth is the widest page (.screen, 1280) with its margins, and the sidebar.
	zoomWidth = 1600
	// zoomFrom is how wide a screen has to be: below it, what is left beside the window is no use to anything else.
	zoomFrom = 2000
)

// zoomed is where a zoomed window starts and how wide it is, on a screen's free part, from where it is now: it stays in
// its place, and moves only as far as it must to be whole.
func zoomed(x, screenX, screenW float64) (float64, float64) {
	if screenW < zoomFrom {
		return screenX, screenW
	}
	return min(max(x, screenX), screenX+screenW-zoomWidth), zoomWidth
}
