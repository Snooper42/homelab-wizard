package logwatch

import (
	"os"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestFoundIsKeptForThisAccountOnly(t *testing.T) {
	root := t.TempDir()
	if f := Load(root); !f.At.IsZero() || f.Words("ntfy") != "" {
		t.Errorf("before the first look: %+v", f)
	}
	want := Found{At: time.Date(2026, 12, 24, 1, 0, 0, 0, time.UTC),
		Apps: map[string][]Problem{"nginx-proxy-manager": {{Known: "cloudflare-token", Title: "Cloudflare refused the token", Count: 24}}, "ntfy": {{Text: "no idea", Count: 11}}},
		Keys: map[string]string{"CLOUDFLARE_API_TOKEN": "turned away"}}
	if err := want.Save(root); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path(root)); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Errorf("%v, %v", info, err)
	}
	got := Load(root)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read back %+v", got)
	}
	for app, words := range map[string]string{"nginx-proxy-manager": "Cloudflare refused the token", "ntfy": "Same error, 11 times", "vikunja": ""} {
		if got.Words(app) != words {
			t.Errorf("%s: %q", app, got.Words(app))
		}
	}
	if err := os.WriteFile(path(root), []byte("{half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if f := Load(root); len(f.Apps) > 0 {
		t.Errorf("a broken file: %+v", f)
	}
}

// A site that asked for a pause, or a copy TorBox refused, needs nobody; a problem that does is never hidden behind one.
func TestSettles(t *testing.T) {
	slow := Problem{Known: "too-many", Title: "A site asked it to slow down", Count: 40}
	copy := Problem{Known: "torbox-refused", Title: "A copy wasn't taken; another is tried", Count: 30}
	full := Problem{Known: "disk-full", Title: "The disk is full", Count: 5}
	f := Found{Apps: map[string][]Problem{"radarr": {slow, {Text: "no idea", Count: 50}}, "sonarr": {copy, slow, full}, "ntfy": {{Text: "no idea", Count: 11}}}}
	for app, want := range map[string]struct {
		words   string
		settles bool
	}{
		"radarr": {"A site asked it to slow down", true}, "sonarr": {"The disk is full", false},
		"ntfy": {"Same error, 11 times", false}, "vikunja": {"", false},
	} {
		if f.Words(app) != want.words || f.Settles(app) != want.settles {
			t.Errorf("%s: %q, settles %v", app, f.Words(app), f.Settles(app))
		}
	}
	for _, id := range settles {
		if !slices.ContainsFunc(list, func(k known) bool { return k.id == id && !k.tell && k.fix == nil }) {
			t.Errorf("%s settles by itself, yet it alerts, has a fix, or isn't known", id)
		}
	}
}

func TestFoundThatCannotBeKeptSaysSo(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/data", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (Found{}).Save(root); err == nil {
		t.Error("no error")
	}
}

// What was put right goes at once, from the last look and from the log it still stands in, and is back once it's said again.
func TestPutRight(t *testing.T) {
	root, now := t.TempDir(), time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	renewal := Problem{Known: "certificate-renewal", Title: "Certificate not renewed", Last: now.Add(-time.Hour)}
	token := Problem{Known: "cloudflare-token", Title: "Cloudflare refused the token", Last: now.Add(-time.Hour)}
	other := Problem{Text: "no idea", Count: 11, Last: now.Add(-time.Hour)}
	f := Found{At: now, Apps: map[string][]Problem{"proxy": {renewal, token, other}, "ntfy": {renewal}}, Right: map[string]time.Time{"old/one": now.Add(-49 * time.Hour)}}
	if err := f.Save(root); err != nil {
		t.Fatal(err)
	}
	if err := PutRight(root, "proxy", now, "certificate-renewal", "cloudflare-token"); err != nil {
		t.Fatal(err)
	}
	got := Load(root)
	if got.Words("proxy") != "Same error, 11 times" || got.Words("ntfy") != "Certificate not renewed" {
		t.Errorf("left: %+v", got.Apps)
	}
	if _, ok := got.Right["old/one"]; ok || len(got.Right) != 2 {
		t.Errorf("kept as put right: %v", got.Right)
	}
	again := renewal
	again.Last = now.Add(time.Minute)
	if left := got.Still("proxy", []Problem{renewal, again, other}); !reflect.DeepEqual(left, []Problem{again, other}) {
		t.Errorf("still there: %+v", left)
	}
	if err := PutRight(root, "ntfy", now, "certificate-renewal"); err != nil {
		t.Fatal(err)
	}
	if _, ok := Load(root).Apps["ntfy"]; ok {
		t.Error("an app with nothing left is still in the list")
	}
}
