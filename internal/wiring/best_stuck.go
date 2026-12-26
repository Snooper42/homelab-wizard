package wiring

import "time"

// NotArriving is how many of what's asked for was sent several times over and never came, or was turned down each
// time, while nothing else came either: then no release is to blame, but the way in (Decypharr, or TorBox).
func (b *Best) NotArriving(f Filed, now time.Time) int {
	if !b.On || (&Wirer{Filed: &f}).filedLately(now) {
		return 0
	}
	n := 0
	for _, t := range b.Titles {
		if len(t.Sent) > 0 && t.Never >= neverMax || t.Turned >= neverMax {
			n++
		}
	}
	return n
}
