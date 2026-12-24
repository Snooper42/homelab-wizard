package logwatch

import (
	"os"
	"reflect"
	"runtime"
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

func TestFoundThatCannotBeKeptSaysSo(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(root+"/data", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (Found{}).Save(root); err == nil {
		t.Error("no error")
	}
}
