package imagecheck

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

// Two real images from Dec 31, 2026, with two made up beside them: one an update helps, one that failed to scan.
const sample = `{"version":1,"madeAt":"2026-12-31T06:49:11Z","images":[
{"image":"docker.io/gotson/komga:latest","platforms":{"arm64":{"newest":"sha256:16","builds":[
 {"index":"sha256:35","digest":"sha256:16","checkedAt":"2026-12-31T06:42:17Z","critical":44,"fixedByUpdate":[]},
 {"index":"sha256:ba","digest":"sha256:b6","checkedAt":"2026-12-31T06:42:30Z","critical":25,"fixedByUpdate":["CVE-2023-24538"]}]}}},
{"image":"docker.io/postgis/postgis:17-3.5-alpine","platforms":{"amd64":{"newest":"sha256:1e","builds":[
 {"index":"sha256:89","digest":"sha256:1e","checkedAt":"2026-12-31T06:43:35Z","critical":2,"fixedByUpdate":[]}]}}},
{"image":"docker.io/library/postgres:18","platforms":{"amd64":{"newest":"sha256:a1","builds":[
 {"index":"sha256:a0","digest":"sha256:a1","checkedAt":"2026-12-31T06:43:35Z","critical":0,"fixedByUpdate":[]},
 {"index":"sha256:b0","digest":"sha256:b1","checkedAt":"2026-12-31T06:43:35Z","critical":3,"fixedByUpdate":["CVE-1","CVE-2"]},
 {"index":"sha256:c0","digest":"sha256:c1","checkedAt":"2026-12-01T06:43:35Z","critical":3,"fixedByUpdate":["CVE-1"]},
 {"index":"sha256:d0","digest":"sha256:d1","notScanned":true,"why":"it timed out"}]}}},
{"image":"docker.io/library/redis:8","platforms":{"amd64":{"newest":"sha256:e1","builds":[
 {"index":"sha256:e0","digest":"sha256:e1","checkedAt":"2026-12-01T06:43:35Z","critical":0},
 {"index":"sha256:f0","digest":"sha256:f1","checkedAt":"2026-12-31T06:43:35Z","critical":3,"fixedByUpdate":["CVE-1"]}]}}},
{"image":"ghcr.io/some/app:latest","notScanned":true,"why":"refused"}]}`

func TestOf(t *testing.T) {
	l, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, ref string
		digests   []string
		checked   bool
		fixes     string
	}{
		{"an update closes holes", "postgres:18", []string{"postgres@sha256:b0"}, true, "CVE-1 CVE-2"},
		{"by the platform's own digest", "docker.io/postgres:18@sha256:zz", []string{"sha256:b1"}, true, "CVE-1 CVE-2"},
		{"by the platform's own digest, spelled in full", "docker.io/library/postgres:18", []string{"sha256:b1"}, true, "CVE-1 CVE-2"},
		{"already the newest", "postgres:18", []string{"postgres@sha256:a0"}, true, ""},
		{"the newest has more holes than this one", "gotson/komga", []string{"gotson/komga@sha256:ba"}, true, ""},
		{"holes no update closes; another platform's build", "postgis/postgis:17-3.5-alpine", []string{"postgis/postgis@sha256:89"}, true, ""},
		{"looked at too long ago", "postgres:18", []string{"postgres@sha256:c0"}, false, ""},
		{"the newest was looked at too long ago", "redis:8", []string{"redis@sha256:f0"}, true, ""},
		{"that build failed", "postgres:18", []string{"postgres@sha256:d0"}, false, ""},
		{"that image failed", "ghcr.io/some/app:latest", []string{"ghcr.io/some/app@sha256:b0"}, false, ""},
		{"a build it never saw", "postgres:18", []string{"postgres@sha256:ff"}, false, ""},
		{"another tag, the same build", "postgres:17", []string{"postgres@sha256:b0"}, false, ""},
		{"built on this computer", "homelab/own:latest", nil, false, ""},
		{"no digest", "postgres:18", []string{"", "postgres@"}, false, ""},
	} {
		got := l.Of(c.ref, c.digests, now)
		if got.Checked != c.checked || strings.Join(got.Fixes, " ") != c.fixes {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	// A list no longer kept up says nothing, nor one from a clock far ahead.
	for _, at := range []time.Time{now.Add(22 * 24 * time.Hour), now.Add(-3 * 24 * time.Hour)} {
		if got := l.Of("postgres:18", []string{"sha256:b0"}, at); got.Checked {
			t.Errorf("at %s: %+v", at, got)
		}
	}
}

func TestParseRefusesWhatItDoesntKnow(t *testing.T) {
	for _, data := range []string{``, `{}`, `[]`, `{"version":2,"images":[{"image":"x"}]}`, `{"version":1,"images":[]}`} {
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%q taken", data)
		}
	}
}

func TestFullName(t *testing.T) {
	var got []string
	for _, ref := range []string{"postgres:16", "gotson/komga", "ghcr.io/a/b:1", "localhost:5000/a", "lscr.io/linuxserver/x:latest@sha256:1"} {
		got = append(got, fullName(ref))
	}
	want := []string{"docker.io/library/postgres:16", "docker.io/gotson/komga:latest", "ghcr.io/a/b:1", "localhost:5000/a:latest", "lscr.io/linuxserver/x:latest"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
