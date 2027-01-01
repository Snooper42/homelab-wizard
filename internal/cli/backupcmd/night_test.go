package backupcmd

import (
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
)

// A night that would fill the drive is refused before anything is brought back.
func TestNoRoomForANight(t *testing.T) {
	h := &Cmd{Homelab: &cli.Homelab{Root: t.TempDir()}}
	if err := h.roomFor([]duplicati.Held{{Path: "/source/appdata/memos/a", Size: 1 << 60}}, 0); err == nil || !strings.Contains(err.Error(), "not enough room") {
		t.Errorf("an exabyte: %v", err)
	}
}

// Everything the night held must be there, as the kind of thing it was, and nothing it names may lead out.
func TestAllBack(t *testing.T) {
	dir := t.TempDir()
	const from = "/source/appdata/memos/"
	for _, e := range []duplicati.Held{{Path: from + "sub/", Dir: true}, {Path: from + "a", Size: 1}, {Path: from + "link", Link: true}} {
		if err := allBack(dir, from, []duplicati.Held{e}); err == nil || !strings.Contains(err.Error(), "not everything") {
			t.Errorf("%s missing: %v", e.Path, err)
		}
	}
	if err := allBack(dir, from, []duplicati.Held{{Path: from + "../../etc/passwd"}}); err == nil || !strings.Contains(err.Error(), "outside its folder") {
		t.Errorf("a path that leads out: %v", err)
	}
	if err := allBack(dir, from, []duplicati.Held{{Path: "/source/appdata/mealie/x"}}); err != nil {
		t.Errorf("another app's file: %v", err)
	}
	many := []duplicati.Held{{Path: from + "a"}, {Path: from + "b"}, {Path: from + "c"}, {Path: from + "d"}, {Path: from + "e"}}
	if err := allBack(dir, from, many); err == nil || !strings.HasSuffix(err.Error(), "a, b, c and 2 more") {
		t.Errorf("many missing: %v", err)
	}
}
