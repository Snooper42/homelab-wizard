package main

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
	"github.com/Snooper42/homelab-wizard/internal/settings"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// The owner, Nov 27, 2026: a phone or the web page must never be able to
// wipe the homelab, the apps' data, or the backups. Deleting them needs
// someone at the computer and the command's own confirmation. These tests
// hold that from three sides: no such method is served, no served code
// names a deleting command or flag, and the one action that could reach a
// volume refuses before it runs anything.
func TestNoWipeFromThePhone(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "PHONE_COMPANION=true")
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	served := h.ServeCmd().ServedMethods()
	for name := range served {
		lower := strings.ToLower(name)
		for _, bad := range []string{"uninstall", "wipe", "erase", "deletedata", "deletebackup", "deleteaside", "purge"} {
			if strings.Contains(lower, bad) {
				t.Errorf("%s is served to phones and the web page: deleting the homelab's data stays on the computer", name)
			}
		}
	}

	// Removing old containers' volumes deletes the data in them: refused,
	// with a reason, before any command is run.
	args := []json.RawMessage{json.RawMessage(`"cleanup"`), json.RawMessage(`"volumes"`), json.RawMessage(`true`)}
	for from, methods := range map[string]map[string]companion.Method{"the web page": served, "a phone": h.ServeCmd().PhoneMethods()} {
		homelab := methods["Homelab"]
		if !homelab.Change {
			t.Errorf("%s may clean up without being allowed changes", from)
		}
		_, log, err := homelab.Call(context.Background(), args)
		if err == nil || !strings.Contains(err.Error(), "on the computer") {
			t.Fatalf("cleanup --volumes from %s: %v", from, err)
		}
		if len(log) > 0 {
			t.Errorf("a command ran before the refusal: %q", log)
		}
	}
}

// Playing without Decypharr is turned on and off at the computer: it starts a job there.
func TestThePlayerIsTurnedOnAtTheComputer(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	for from, methods := range map[string]map[string]companion.Method{"the web page": h.ServeCmd().ServedMethods(), "a phone": h.ServeCmd().PhoneMethods()} {
		for _, action := range []string{"player-on", "player-off"} {
			_, log, err := methods["Homelab"].Call(context.Background(), []json.RawMessage{json.RawMessage(`"` + action + `"`), json.RawMessage(`""`), json.RawMessage(`true`)})
			if err == nil || !strings.Contains(err.Error(), "on the computer") || len(log) > 0 {
				t.Errorf("%s from %s: %v, %q", action, from, err, log)
			}
		}
	}
	// The web page may have one film tried and taken back, of one that is named; the iPhone's own app has neither.
	for _, action := range []string{"player-move", "player-back"} {
		args := []json.RawMessage{json.RawMessage(`"` + action + `"`), json.RawMessage(`""`), json.RawMessage(`true`)}
		if _, _, err := h.ServeCmd().ServedMethods()["Homelab"].Call(context.Background(), args); err == nil || !strings.Contains(err.Error(), "choose a film") {
			t.Errorf("%s of none: %v", action, err)
		}
		if _, _, err := h.ServeCmd().PhoneMethods()["Homelab"].Call(context.Background(), args); err == nil || !strings.Contains(err.Error(), "on the computer") {
			t.Errorf("%s from the iPhone's app: %v", action, err)
		}
	}
	if m := h.ServeCmd().ServedMethods()["PlayerFilms"]; m.Change || m.Member || !m.Private {
		t.Errorf("finding a film: change %v, member %v, private %v; want a look for the owner's own devices", m.Change, m.Member, m.Private)
	}
	// Settings neither shows its switch and its links' secret nor takes them: the links that need them would stop.
	list, err := settings.List(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.Key == "STREAM" || s.Key == "STREAM_SECRET" {
			t.Errorf("Settings shows %+v", s)
		}
	}
	for _, key := range []string{"STREAM", "STREAM_SECRET"} {
		if err := settings.Save(root, map[string]string{key: "off"}); err == nil {
			t.Errorf("Settings changes %s", key)
		}
	}
	// A report, a phone's log and a model never get it, though .env.example doesn't name it.
	if settings.SecretValues(root, map[string]string{"STREAM_SECRET": "made-up-secret"})["STREAM_SECRET"] == "" {
		t.Error("the links' secret isn't hidden in a report")
	}
}

// It is off in a new homelab, and one thing alone turns it on: homelab links stream --on, typed at the computer.
// The app turns it off, and the app and the web page give it one film or take one back. No install, update or Connect apps does either.
func TestOnlyItsSwitchTurnsThePlayerOn(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(schedule.Wanted(h.EnvMap())); n != 1 {
		t.Errorf("a new homelab has %d jobs, want the agent alone", n)
	}
	turns := regexp.MustCompile(`SetEnv\("STREAM"|"STREAM", "on"|"links", "stream"|player-on`)
	// Each other place that runs the command says on its line which of these it does: one film there or back, or a look.
	// Turning it off is the app's own, at the computer. What is left counts.
	film := regexp.MustCompile(`"links", "stream", ("--find="|map\[string\]string\{"player-move": "--move=", "player-back": "--back="\})`)
	off := regexp.MustCompile(`"links", "stream", "--off"`)
	left := func(file, src string) int {
		n := len(turns.FindAllString(src, -1)) - len(film.FindAllString(src, -1))
		if file == "app/actions.go" {
			n -= len(off.FindAllString(src, -1))
		}
		return n
	}
	for _, c := range []struct {
		file, line string
		want       int
	}{
		{"app/actions.go", `[]string{"links", "stream", "--off"}`, 0},
		{"internal/cli/servecmd/serve_web.go", `h.phoneRun(ctx, "links", "stream", "--off", "--apply")`, 1},
		{"internal/cli/servecmd/serve_web.go", `h.phoneRun(ctx, "links", "stream", "--on", "--apply")`, 1},
		{"app/actions.go", `[]string{"links", "stream", "--on"}`, 1},
		{"app/actions.go", `[]string{"links", "stream", flag}`, 1},
		{"web/src/screens/apppage.ts", `go().Homelab('player-on', '', true)`, 1},
	} {
		if n := left(c.file, c.line); n != c.want {
			t.Errorf("%s in %s counts %d, want %d", c.line, c.file, n, c.want)
		}
	}
	want := map[string]int{"internal/cli/linkscmd/stream.go": 2}
	got := map[string]int{}
	for _, dir := range []string{"app", "cmd", "internal", "web/src"} {
		err := filepath.WalkDir(filepath.Join(clitest.RepoDir(), dir), func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "node_modules" || d.Name() == "preview" || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if ext := filepath.Ext(p); ext != ".go" && ext != ".ts" && ext != ".tsx" || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(p)
			rel, _ := filepath.Rel(clitest.RepoDir(), p)
			if n := left(filepath.ToSlash(rel), string(src)); n != 0 {
				got[filepath.ToSlash(rel)] = n
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf("what turns it on or off: %v, want %v", got, want)
	}
}

// What phones and the web page run is in internal/cli/servecmd. None of it
// may name the commands or flags that delete data or backups, so adding one
// back is a test failure, not a review to remember.
func TestServedCodeNamesNoDeletingCommand(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(clitest.RepoDir(), "internal", "cli", "servecmd", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	deleting := regexp.MustCompile(`"(uninstall|--data|--backups|--volumes|--everything-else|--folder|prune|--delete)["=]`)
	read := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		read++
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if m := deleting.FindString(line); m != "" {
				t.Errorf("%s:%d names %s, which deletes data or backups: that stays on the computer", f, i+1, m)
			}
		}
	}
	// The code moved once (DEV-08) and this read only the tests left behind.
	if read < 10 {
		t.Errorf("read %d of what phones and the web page run: has it moved?", read)
	}
}
