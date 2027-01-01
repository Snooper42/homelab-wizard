package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// nightOf runs the nightly update over three apps of one project, and returns its alert and what was asked of Docker.
func nightOf(t *testing.T, gluetun string) (alert, calls string) {
	t.Helper()
	alert, calls, _ = nightIn(t, gluetun, "gluetun")
	return alert, calls
}

// nightIn is nightOf with these apps' nightly updates off, and the homelab it ran in.
func nightIn(t *testing.T, gluetun, held string, before ...func(root string)) (alert, calls, root string) {
	t.Helper()
	var shown []string
	saved := cli.DesktopNotify
	cli.DesktopNotify = func(_ context.Context, title, body string) error {
		shown = append(shown, title+"\n"+body)
		return nil
	}
	t.Cleanup(func() { cli.DesktopNotify = saved })
	const media = "homelab_media_automation"
	log := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "gluetun", Image: "qmcgaw/gluetun:latest", ImageID: "sha256:g1", Running: true, Health: gluetun, Project: media, Service: "gluetun"},
		{Name: "qbittorrent", Image: "x", ImageID: "sha256:q1", Running: true, Health: "healthy", Project: media, Service: "qbittorrent"},
		{Name: "radarr", Image: "x", ImageID: "sha256:r1", Running: true, Health: "healthy", Project: media, Service: "radarr"},
		{Name: "tdarr", Image: "x", ImageID: "sha256:t1", Running: true, Health: "healthy", Project: media, Service: "tdarr"},
	})
	root, _ = clitest.RepoCopy(t, "TUNNEL_TOKEN=", "UPDATES_HELD="+held)
	for _, do := range before {
		do(root)
	}
	out, _ := homelabCmd(t, root, "", "update", "--all", "--nightly", "--apply")
	if len(shown) != 1 {
		t.Fatalf("%d alerts: %q\n%s", len(shown), shown, out)
	}
	return shown[0], clitest.ReadCalls(t, log), root
}

// The owner's Home, Jan 1: "The nightly update did not finish … Not updated 6 apps", and no word of why. Compose
// fetches a project's images together, so one that can't be fetched held back every app beside it.
func TestOneImageNotFetchedHoldsBackNoOtherApp(t *testing.T) {
	t.Setenv("FAKE_PULL_FAILS", "radarr=Error response from daemon: toomanyrequests: You have reached your pull rate limit")
	alert, _ := nightOf(t, "healthy")
	if !regexp.MustCompile(`Updated: [^.]*qBittorrent`).MatchString(alert) || !regexp.MustCompile(`Updated: [^.]*Tdarr`).MatchString(alert) {
		t.Errorf("the apps beside it weren't updated:\n%s", alert)
	}
	if !strings.HasPrefix(alert, "Homelab: 1 app wasn't updated\n") || !strings.Contains(alert, "\nRadarr: too many downloads today") {
		t.Errorf("not said which, and why:\n%s", alert)
	}
}

// The same as they start: one that can't on its new image goes back, and the apps beside it stay on theirs.
func TestOneAppNotStartingHoldsBackNoOtherApp(t *testing.T) {
	t.Setenv("FAKE_UP_FAILS", "radarr")
	alert, calls := nightOf(t, "healthy")
	if !regexp.MustCompile(`Updated: [^.]*qBittorrent`).MatchString(alert) || !regexp.MustCompile(`Updated: [^.]*Tdarr`).MatchString(alert) {
		t.Errorf("the apps beside it weren't updated:\n%s", alert)
	}
	if strings.Count(alert, "Radarr") != 1 || !strings.Contains(alert, "\nRadarr: its new version didn't start, so the old one is back. Nightly updates are off for it: turn them on from its page.") {
		t.Errorf("not said which, and why:\n%s", alert)
	}
	back := ""
	for _, l := range strings.Split(calls, "\n") {
		if strings.Contains(l, "--force-recreate") {
			back += l + "\n"
		}
	}
	if !strings.Contains(back, "radarr") || strings.Contains(back, "tdarr") || strings.Contains(back, "qbittorrent") {
		t.Errorf("put back on their old image:\n%s", back)
	}
}

// Apps behind a VPN that is down are left as they are: said together, with what to put right first.
func TestTheNightSaysTheVPNWasDown(t *testing.T) {
	alert, _ := nightOf(t, "unhealthy")
	if !strings.Contains(alert, "\nqBittorrent: the VPN isn't connected, so fix Gluetun first") || !strings.Contains(alert, "\nTo try again: Home › More… › Update apps.") {
		t.Errorf("not said why, or what to do:\n%s", alert)
	}
	if regexp.MustCompile(`homelab update|did not finish|compose|exit status`).MatchString(alert) {
		t.Errorf("a command's words:\n%s", alert)
	}
}

// ups are the calls that start an app on its new image, each naming every app it starts.
func ups(calls string) (out []string) {
	for _, l := range strings.Split(calls, "\n") {
		if strings.Contains(l, " up --detach ") && !strings.Contains(l, "--force-recreate") {
			out = append(out, l)
		}
	}
	return out
}

// Compose's up of an app starts what it needs too, on its new image: with Gluetun's data not copied, an app behind it
// isn't started on its own either, and both run on as they were. The apps that need neither are updated.
func TestNoAppIsMovedPastACopyThatFailed(t *testing.T) {
	t.Setenv("FAKE_FAILS", " stop gluetun")
	earlier := ""
	alert, calls, root := nightIn(t, "healthy", "", func(root string) {
		cp := backup.NewCopy(filepath.Join(root, "recovery-staging"), "qbittorrent", "sha256:q0", time.Now().Add(-48*time.Hour))
		if err := errors.Join(os.MkdirAll(cp.Dir, 0o700), cp.Save()); err != nil {
			t.Fatal(err)
		}
		earlier = cp.Dir
	})
	if len(ups(calls)) == 0 {
		t.Fatalf("nothing updated:\n%s", calls)
	}
	for _, l := range ups(calls) {
		if strings.Contains(l, "gluetun") || strings.Contains(l, "qbittorrent") {
			t.Errorf("moved past the copy that failed: %s", l)
		}
	}
	if !strings.Contains(calls, " start gluetun") || strings.Contains(calls, " stop qbittorrent") {
		t.Errorf("Gluetun not started again, or qBittorrent stopped for nothing:\n%s", calls)
	}
	// Its copy from its last update is still the one to go back to, and no other was made.
	if cs := backup.Copies(filepath.Join(root, "recovery-staging"), "qbittorrent"); len(cs) != 1 || cs[0].Dir != earlier {
		t.Errorf("qBittorrent's copies: %+v, want the one from before, %s", cs, earlier)
	}
	if !strings.Contains(alert, "\nqBittorrent: it needs Gluetun, which wasn't updated.") || !regexp.MustCompile(`Updated: [^.]*Radarr`).MatchString(alert) {
		t.Errorf("the alert:\n%s", alert)
	}
	if held := updates.Held(envMapOf(t, root)); len(held) != 0 {
		t.Errorf("nightly updates turned off for %v", held)
	}
}

// Gluetun's own new version not starting: nothing behind it is started on a VPN that is down. It goes back after Gluetun
// has, and keeps its nightly updates, as its own new version was never shown to be bad.
func TestNoAppIsStartedBehindAVPNThatIsDown(t *testing.T) {
	t.Setenv("FAKE_UP_FAILS", "gluetun")
	alert, calls, root := nightIn(t, "healthy", "")
	for _, l := range ups(calls) {
		if strings.Contains(l, "qbittorrent") && !strings.Contains(l, "gluetun") {
			t.Errorf("started behind a VPN that is down: %s", l)
		}
	}
	vpn, behind := strings.Index(calls, "--force-recreate gluetun"), strings.Index(calls, "--force-recreate qbittorrent")
	if vpn < 0 || behind < vpn {
		t.Errorf("put back in the wrong order, or not at all (%d, %d):\n%s", vpn, behind, calls)
	}
	if held := updates.Held(envMapOf(t, root)); !slices.Equal(held, []string{"gluetun"}) {
		t.Errorf("nightly updates off for %v, want Gluetun's alone", held)
	}
	if !strings.Contains(alert, "\nqBittorrent: it needs Gluetun, which wasn't updated.") {
		t.Errorf("the alert:\n%s", alert)
	}
}

// Gluetun's new version starts but isn't connected: Compose says so of the app behind it, whose own fault it is not.
func TestAnAppWhoseVPNIsntWellKeepsItsNightlyUpdates(t *testing.T) {
	t.Setenv("FAKE_UP_FAILS", "qbittorrent=dependency failed to start: container gluetun is unhealthy")
	alert, _, root := nightIn(t, "healthy", "")
	if held := updates.Held(envMapOf(t, root)); len(held) != 0 {
		t.Errorf("nightly updates turned off for %v", held)
	}
	if !strings.Contains(alert, "\nqBittorrent: an app it needs isn't running well.") {
		t.Errorf("the alert:\n%s", alert)
	}
}

// History tells who turned an app's nightly updates off: a person, or an update that did not start.
func TestHistorySaysWhoTurnedNightlyUpdatesOff(t *testing.T) {
	t.Setenv("FAKE_UP_FAILS", "radarr")
	_, _, root := nightIn(t, "healthy", "gluetun")
	homelabCmd(t, root, "", "updates", "hold", "tdarr")
	homelabCmd(t, root, "", "updates", "release", "tdarr")
	homelabCmd(t, root, "", "updates", "hold", "tdarr")
	plan, _ := homelabCmd(t, root, "", "update", "--all", "--json")
	if !strings.Contains(plan, `{"id":"radarr","name":"Radarr","byUpdate":true}`) || !strings.Contains(plan, `{"id":"tdarr","name":"Tdarr"}`) || !strings.Contains(plan, `{"id":"gluetun","name":"Gluetun"}`) {
		t.Errorf("who turned each off, in the plan:\n%s", plan)
	}
	said := func(app string) (out []string) {
		es, err := history.List(root, history.Filter{App: app})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range es {
			if e.Kind != "update" {
				out = append(out, e.Text)
			}
		}
		return out
	}
	if got := said("radarr"); !slices.Equal(got, []string{"Went back to the version from before its update, which did not start"}) {
		t.Errorf("Radarr: %q", got)
	}
	if got := said("tdarr"); !slices.Equal(got, []string{history.UpdatesOff, history.UpdatesOn, history.UpdatesOff}) {
		t.Errorf("Tdarr: %q", got)
	}
}
