package main

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// nightOf runs the nightly update over three apps of one project, and returns its alert and what was asked of Docker.
func nightOf(t *testing.T, gluetun string) (alert, calls string) {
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
	root, _ := clitest.RepoCopy(t, "TUNNEL_TOKEN=", "UPDATES_HELD=gluetun")
	out, _ := homelabCmd(t, root, "", "update", "--all", "--nightly", "--apply")
	if len(shown) != 1 {
		t.Fatalf("%d alerts: %q\n%s", len(shown), shown, out)
	}
	return shown[0], clitest.ReadCalls(t, log)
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
