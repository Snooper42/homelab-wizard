package docker

import (
	"testing"
	"time"
)

// What Docker itself did (29.10, Dec 27): a container in another's network
// stays in the old one when that is made again or started again, and one
// restarted plainly after it was replaced stops with "joining network
// namespace".
func TestCutOff(t *testing.T) {
	early, late := time.Now().Add(-time.Hour), time.Now()
	vpn := Container{ID: "aaaa1111", Name: "vpn", Running: true, State: "running", StartedAt: early}
	rider := func(mode string, at time.Time) Container {
		return Container{ID: "bbbb", Name: "app", NetworkMode: mode, Running: true, State: "running", StartedAt: at}
	}
	again := vpn
	again.StartedAt = late
	down := again
	down.Running, down.State = false, "exited"
	made := rider("container:aaaa1111", time.Time{})
	made.Running, made.State = false, "created"
	refused := made
	refused.State, refused.NetworkMode, refused.Error = "exited", "container:ffff", "joining network namespace of container: No such container: ffff"
	byHand := made
	byHand.State = "exited"
	for name, c := range map[string]struct {
		vpn, app Container
		want     bool
	}{
		"as they started":                 {vpn, rider("container:aaaa1111", late), false},
		"replaced":                        {vpn, rider("container:ffff", late), true},
		"started again after it":          {again, rider("container:aaaa1111", early), true},
		"stopped: nothing to join":        {down, rider("container:aaaa1111", early), false},
		"made for it, never started":      {vpn, made, true},
		"couldn't join the old one":       {vpn, refused, true},
		"stopped for a reason of its own": {vpn, byHand, false},
		"a network of its own":            {again, rider("homelab", early), false},
		"named, not by its id":            {vpn, rider("container:vpn", late), false},
	} {
		if got := CutOff([]Container{c.vpn, c.app}); (len(got) == 1) != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
