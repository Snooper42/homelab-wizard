package backupcmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/secondcopy"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestSecondCopyCommand(t *testing.T) {
	dir := t.TempDir()
	library, to := filepath.Join(dir, "library"), filepath.Join(dir, "drive", secondcopy.Folder)
	if err := os.MkdirAll(filepath.Join(library, "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"one.flac", "two.flac"} {
		if err := os.WriteFile(filepath.Join(library, "music", f), []byte(f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("MEDIA_ROOT="+filepath.ToSlash(library)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	h := &Cmd{Homelab: &cli.Homelab{Root: dir, EnvFile: filepath.Join(dir, ".env"), UI: &ui.UI{Out: &out}}}
	run := func(args ...string) (string, error) {
		out.Reset()
		err := h.SecondCopy(context.Background(), args)
		return out.String(), err
	}
	for _, bad := range [][]string{{"on"}, {"on", "Spare"}, {"sideways"}, {"stop", "x"}, {"--let-go"}, {"off", "--let-go"}} {
		if _, err := run(bad...); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%v: %v", bad, err)
		}
	}
	if said, err := run(); err != nil || !strings.Contains(said, "off") || !strings.Contains(said, "could copy music") {
		t.Errorf("%v\n%s", err, said)
	}
	if _, err := run("run"); err == nil {
		t.Error("it ran while off")
	}
	if _, err := run("on", "--apply", "No such drive", "music"); err == nil || !strings.Contains(err.Error(), "no drive") {
		t.Errorf("%v", err)
	}
	if _, err := run("on", "--apply", "--", "--spare", "music"); err == nil || !strings.Contains(err.Error(), `no drive "--spare"`) {
		t.Errorf("a drive named like a flag: %v", err)
	}
	// Turned on, as the drive picked would leave it.
	id, err := secondcopy.Start(to)
	if err != nil {
		t.Fatal(err)
	}
	if err := secondcopy.Change(dir, func(s *secondcopy.State) { s.To, s.ID, s.Folders, s.Since = to, id, []string{"music"}, time.Now() }); err != nil {
		t.Fatal(err)
	}
	if said, err := run("run"); err != nil || !strings.Contains(said, "2 files") {
		t.Errorf("%v\n%s", err, said)
	}
	if b, err := os.ReadFile(filepath.Join(to, "music", "one.flac")); err != nil || string(b) != "one.flac" {
		t.Errorf("%q %v", b, err)
	}
	if said, err := run(); err != nil || !strings.Contains(said, "last made") || !strings.Contains(said, to) {
		t.Errorf("%v\n%s", err, said)
	}
	h.UI.JSON = true
	if said, err := run(); err != nil || !strings.Contains(said, `"folders"`) {
		t.Errorf("%v\n%s", err, said)
	}
	h.UI.JSON = false
	if _, err := run("off", "--apply"); err != nil || secondcopy.Load(dir).On() {
		t.Errorf("still on: %v", err)
	}
	if _, err := os.Stat(filepath.Join(to, "music", "one.flac")); err != nil {
		t.Error("turning it off removed the copy")
	}
	// What a run couldn't do is said.
	out.Reset()
	h.secondCopyWent(secondcopy.Result{Files: 3, Skipped: []string{"tv"}, Held: []secondcopy.Gone{{Folder: "music", Files: 400}}, Failed: 1, Named: []secondcopy.FailedFile{{Path: "music/a", Why: "input/output error"}}})
	for _, want := range []string{"tv is empty", "400 files are gone from music", "--let-go", "music/a: input/output error"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}
}
