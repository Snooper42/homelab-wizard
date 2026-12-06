package main

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Your own app's settings may be passwords: the web page's AddCustom is
// https only, as Plan and Install are (Q review of #911), and sends them to
// homelab custom add on its input (custom.AddArgs).
func TestWebAddCustomIsHTTPSOnly(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AddCustom", "ReadCompose"} {
		m := h.webInstallMethods()[name]
		if !m.Change || !m.Private {
			t.Errorf("%s: Change %v, Private %v; want both", name, m.Change, m.Private)
		}
	}
}

// A stack you made, from the web page or a mirror: kept, then the catalog has
// it as yours; removed, its apps stay installable. Both are changes.
func TestWebSaveAndRemoveStack(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	methods := h.webInstallMethods()
	save, remove := methods["SaveStack"], methods["RemoveStack"]
	if !save.Change || !remove.Change {
		t.Fatalf("SaveStack %v, RemoveStack %v: want both changes", save.Change, remove.Change)
	}
	got, _, err := save.Call(context.Background(), []json.RawMessage{json.RawMessage(`{"name":"Cloud","apps":["nextcloud","vaultwarden"]}`), json.RawMessage(`""`)})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.(api.Catalog).Presets, func(p api.Preset) bool { return p.ID == "cloud" && p.Own && p.Token == "@cloud" }) {
		t.Fatal("the saved stack is not in the catalog as yours")
	}
	if _, _, err := save.Call(context.Background(), []json.RawMessage{json.RawMessage(`{"name":"Nextcloud","apps":["vaultwarden"]}`)}); err == nil {
		t.Fatal("a stack named as an app was kept")
	}
	got, _, err = remove.Call(context.Background(), []json.RawMessage{json.RawMessage(`"cloud"`)})
	if err != nil {
		t.Fatal(err)
	}
	cat := got.(api.Catalog)
	if slices.ContainsFunc(cat.Presets, func(p api.Preset) bool { return p.ID == "cloud" }) {
		t.Fatal("the removed stack is still there")
	}
	if !slices.ContainsFunc(cat.Apps, func(a api.App) bool { return a.ID == "nextcloud" }) {
		t.Fatal("removing the stack took its app out of the catalog")
	}
}
