package servecmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// appMethods are the desktop app's methods, as TestBindings (app/bindings_test.go) keeps them in
// web/types/backend.d.ts: the App interface, one method a line.
func appMethods(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(clitest.RepoDir(), "web", "types", "backend.d.ts"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	start := strings.Index(s, "interface App {")
	if start < 0 {
		t.Fatal("backend.d.ts has no App interface")
	}
	// The App interface of namespace main: the one whose methods return a Promise.
	var out []string
	for _, m := range regexp.MustCompile(`(?m)^    ([A-Z][A-Za-z0-9]*)\(.*\): Promise<`).FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	if len(out) < 100 {
		t.Fatalf("read %d of the desktop app's methods from backend.d.ts: its shape changed", len(out))
	}
	return out
}

// The mirror (Homelab Wizard on another computer) is the host's app 1:1: every one of the
// desktop app's methods is served, done on the mirror's own computer, or only on the host,
// and never two of them. A method added to the app and to none of these fails here.
func TestEveryAppMethodIsServedOrHostOnly(t *testing.T) {
	served := newTestHomelab(t).ServedMethods()
	for _, name := range appMethods(t) {
		_, isServed := served[name]
		mirror, host := companion.IsOnTheMirror(name), companion.IsHostOnly(name)
		n := 0
		for _, b := range []bool{isServed, mirror, host} {
			if b {
				n++
			}
		}
		switch {
		case n == 0:
			t.Errorf("%s is neither served (serve*.go), done on the mirror (companion.OnTheMirror), nor only on the host (companion.OnlyOnHost)", name)
		case n > 1:
			t.Errorf("%s is in more than one of: served %v, on the mirror %v, only on the host %v", name, isServed, mirror, host)
		}
	}
	// Each list names only the app's methods, so a renamed one is not left behind.
	all := appMethods(t)
	for _, list := range [][]string{companion.OnTheMirror, companion.OnlyOnHost} {
		for _, name := range list {
			if !slices.Contains(all, name) {
				t.Errorf("%s is listed for the mirror but the desktop app has no such method", name)
			}
		}
	}
}

// Rule 6: taking the homelab off the host, moving it, and its own folder pickers need someone at
// the host. The server refuses them, as Only on the Mac, even to a device that may make changes
// over https, and /api/me lists them so the mirror says it before anything is pressed.
func TestTheServerRefusesWhatIsOnlyOnTheHost(t *testing.T) {
	h := newTestHomelab(t)
	store := companion.NewStore(companion.StorePath(h.Root))
	code, err := store.NewPairing("Study PC", true, "")
	if err != nil {
		t.Fatal(err)
	}
	_, token, err := store.Pair(code, "Study PC")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer((&companion.Server{Store: store, Methods: h.ServedMethods()}).Handler())
	defer srv.Close()
	for _, name := range []string{"Uninstall", "Move", "ChooseFolder", "UpgradeCheck", "TidyReveal", "FreeUpSpace", "StopFreeUpSpace", "EmptyRecycleBin"} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/call/"+name, strings.NewReader(`[]`))
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Error    string
			HostOnly bool
		}
		_ = json.NewDecoder(res.Body).Decode(&body)
		res.Body.Close()
		if res.StatusCode != http.StatusForbidden || !body.HostOnly || body.Error != companion.HostOnly(runtime.GOOS) {
			t.Errorf("%s from another computer: %d %+v, want 403 and %q", name, res.StatusCode, body, companion.HostOnly(runtime.GOOS))
		}
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var me companion.Me
	if err := json.NewDecoder(res.Body).Decode(&me); err != nil {
		t.Fatal(err)
	}
	if me.Computer == nil || !slices.Contains(me.Computer.HostOnly, "Uninstall") || slices.Contains(me.Computer.Methods, "Uninstall") {
		t.Errorf("/api/me should list Uninstall as only on the host, not as a method: %+v", me.Computer)
	}
}

func newTestHomelab(t *testing.T) *Cmd {
	t.Helper()
	root, _ := clitest.RepoCopy(t, "TZ=Europe/Lisbon", "PHONE_COMPANION=true")
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// Bonjour: the Mac's own dns-sd registers the companion under its name, with the version and the https address in its
// TXT; Avahi on Linux; nothing where there is neither (a mirror then finds it on the tailnet).
func TestBonjourCommand(t *testing.T) {
	found := func(string) (string, error) { return "/usr/bin/x", nil }
	none := func(string) (string, error) { return "", os.ErrNotExist }
	txt := []string{"v=1.2.3", "secure=https://homelab.example.com"}
	if got := strings.Join(bonjourCommand("darwin", "Mac mini", 8099, txt, found), "|"); got != "/usr/bin/x|-R|Mac mini|_homelab-wizard._tcp|local|8099|v=1.2.3|secure=https://homelab.example.com" {
		t.Errorf("a Mac: %s", got)
	}
	if got := strings.Join(bonjourCommand("linux", "nas", 8099, txt[:1], found), "|"); got != "/usr/bin/x|nas|_homelab-wizard._tcp|8099|v=1.2.3" {
		t.Errorf("Linux: %s", got)
	}
	for _, goos := range []string{"darwin", "linux", "windows"} {
		if got := bonjourCommand(goos, "x", 8099, nil, none); got != nil {
			t.Errorf("%s without Bonjour: %v", goos, got)
		}
	}
	if got := bonjourCommand("windows", "x", 8099, nil, found); got != nil {
		t.Errorf("Windows: %v", got)
	}
}

// Bonjour points a mirror at the companion only where the home network reaches it.
func TestOnTheWiFi(t *testing.T) {
	for binds, want := range map[string]bool{"0.0.0.0": true, "192.168.1.10": true, "127.0.0.1": false, "127.0.0.1,172.17.0.1": false, "127.0.0.1,10.0.0.5": true} {
		if got := onTheWiFi(strings.Split(binds, ",")); got != want {
			t.Errorf("%s: %v, want %v", binds, got, want)
		}
	}
}

// /api/hello says the computer's name and version to anyone at home or on the tailnet, nothing of the household's,
// and nothing to the internet.
func TestHelloSaysOnlyTheName(t *testing.T) {
	h := newTestHomelab(t)
	srv := httptest.NewServer((&companion.Server{Store: companion.NewStore(companion.StorePath(h.Root)), Methods: h.ServedMethods(), Version: "1.2.3", Name: "Mac mini"}).Handler())
	defer srv.Close()
	res, err := http.Get(srv.URL + "/api/hello")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	_ = json.NewDecoder(res.Body).Decode(&got)
	res.Body.Close()
	if got["app"] != "homelab-wizard" || got["name"] != "Mac mini" || got["version"] != "1.2.3" || len(got) != 4 {
		t.Errorf("hello: %v", got)
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/hello", nil)
	req.Header.Set("Cf-Connecting-Ip", "203.0.113.9")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode == http.StatusOK {
		t.Error("hello answered through Cloudflare")
	}
}

// What the mirror needs beside the web page's: a change only from a device that may make them, the household's
// devices and its week only over https.
func TestMirrorMethodsFlags(t *testing.T) {
	m := newTestHomelab(t).mirrorMethods()
	for _, name := range []string{"MarkSetupDone", "SkipSetupStep", "StartAgent"} {
		if !m[name].Change {
			t.Errorf("%s changes something: only a device allowed to change things", name)
		}
	}
	// Ad blocking for the whole house: a device that may make changes, over https (so never a wall screen).
	if p := m["PauseAdBlocking"]; !p.Change || !p.Private || p.Own {
		t.Errorf("PauseAdBlocking: %+v", p)
	}
	for _, name := range []string{"HomeDNS", "AdBlocking", "PauseAdBlocking", "Notes", "Weekly"} {
		if !m[name].Private {
			t.Errorf("%s names the household's devices or money: over https only", name)
		}
	}
	for name, x := range m {
		if x.Member {
			t.Errorf("%s is the owner's alone", name)
		}
	}
	if _, _, err := m["MarkSetupDone"].Call(context.Background(), nil); err == nil {
		t.Error("MarkSetupDone without a step")
	}
	if _, _, err := m["SkipSetupStep"].Call(context.Background(), nil); err == nil {
		t.Error("SkipSetupStep without a step")
	}
	// A step Setup needs is never marked not needed, from another computer either.
	if _, _, err := m["SkipSetupStep"].Call(context.Background(), []json.RawMessage{json.RawMessage(`"runtime"`), json.RawMessage(`true`)}); err == nil {
		t.Error("a needed step marked not needed")
	}
}
