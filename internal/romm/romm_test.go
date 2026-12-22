package romm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

const secret = "rmm_made-up-token"

// fake answers as RomM 5.5.2 does (its status codes and details, read off a real one).
type fake struct {
	init, scan int      // the statuses it gives; 0 is its usual one
	polls      []string // what each ask for the token says; "" gives it
	asked      []string // the paths asked
	scans      []string // each scan's body
	scopes     string
	path       string
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.asked = append(f.asked, r.URL.Path)
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	say := func(code int, v any) { w.WriteHeader(code); _ = json.NewEncoder(w).Encode(v) }
	switch r.URL.Path {
	case "/api/auth/device/init":
		f.scopes = strings.Trim(strings.ReplaceAll(toJSON(body["requested_scopes"]), `"`, ""), "[]")
		if f.init != 0 {
			say(f.init, map[string]string{"detail": "no"})
			return
		}
		say(201, map[string]any{"device_code": "dev", "user_code": "AB CD", "verification_path": f.path, "expires_in": 600, "interval": 0})
	case "/api/auth/device/token":
		detail := f.polls[0]
		if f.polls = f.polls[1:]; detail != "" {
			say(400, map[string]string{"detail": detail})
			return
		}
		say(200, map[string]any{"access_token": secret, "scopes": []string{"tasks.run"}})
	case "/api/tasks/scan":
		if r.Header.Get("Authorization") != "Bearer "+secret {
			say(401, map[string]string{"detail": "Not authenticated"})
			return
		}
		f.scans = append(f.scans, toJSON(body))
		if f.scan != 0 {
			say(f.scan, map[string]string{"detail": "Quick Scan is already running"})
			return
		}
		say(202, map[string]string{"status": "queued"})
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

// home is a homelab with RomM installed, and f answering at its port.
func home(t *testing.T, f *fake, env string) (string, map[string]string) {
	t.Helper()
	if f.path == "" {
		f.path = "/pair/device"
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "appdata", "romm"), 0o755); err != nil {
		t.Fatal(err)
	}
	port := srv.URL[strings.LastIndex(srv.URL, ":")+1:]
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("ROMM_PORT="+port+"\n"+env), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, core.Env(root)
}

// Approved in RomM: its token, for scans alone, goes in .env, and RomM looks at once.
func TestPairKeepsTheTokenAndLooks(t *testing.T) {
	f := &fake{polls: []string{"authorization_pending", "slow_down", ""}}
	root, env := home(t, f, "")
	rec := media.Record{RommRefused: true}
	_ = rec.Save(root)
	if s := State(root, env, rec); s != "off" {
		t.Errorf("before: %q", s)
	}
	var page string
	if err := Pair(context.Background(), root, env, func(p string) { page = p }); err != nil {
		t.Fatal(err)
	}
	if want := "http://localhost:" + env["ROMM_PORT"] + "/pair/device?user_code=AB+CD"; page != want {
		t.Errorf("the page is %s, not %s", page, want)
	}
	if f.scopes != "tasks.run" {
		t.Errorf("asked for %s", f.scopes)
	}
	env = core.Env(root)
	if Token(env) != secret || len(f.scans) != 1 || f.scans[0] != `{"type":"quick"}` {
		t.Errorf("token kept: %v, scans %v", Token(env) == secret, f.scans)
	}
	rec = media.LoadRecord(root)
	if rec.RommOwed || rec.RommRefused || State(root, env, rec) != "on" {
		t.Errorf("after: owed %v, refused %v, %q", rec.RommOwed, rec.RommRefused, State(root, env, rec))
	}
	// Windows has no owner-only bits: its files always read 0666.
	if fi, err := os.Stat(filepath.Join(root, ".env")); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf(".env is %v", fi.Mode())
	}
	if data, _ := os.ReadFile(media.RecordPath(root)); strings.Contains(string(data), secret) {
		t.Error("the token is in Library's record")
	}
}

// Said no, run out, too old, or a page that isn't RomM's own: nothing is kept, and nothing opened for the last.
func TestPairThatFailsKeepsNothing(t *testing.T) {
	for name, c := range map[string]struct {
		f    *fake
		want error
	}{
		"no":           {&fake{polls: []string{"authorization_pending", "access_denied"}}, ErrDenied},
		"out of time":  {&fake{polls: []string{"expired_token"}}, ErrExpired},
		"an old RomM":  {&fake{init: 404}, ErrOld},
		"starting":     {&fake{init: 502}, ErrAway},
		"another site": {&fake{path: "//evil.example/pair"}, ErrAway},
	} {
		root, env := home(t, c.f, "")
		opened := false
		err := Pair(context.Background(), root, env, func(string) { opened = true })
		if !errors.Is(err, c.want) || Token(core.Env(root)) != "" || len(c.f.scans) > 0 {
			t.Errorf("%s: %v, token kept %v, scans %v", name, err, Token(core.Env(root)) != "", c.f.scans)
		}
		if len(c.f.polls) == 0 && c.f.init != 0 && opened {
			t.Errorf("%s: a page opened", name)
		}
	}
	if err := Pair(context.Background(), t.TempDir(), nil, nil); err == nil {
		t.Error("paired with no RomM installed")
	}
}

// Owed a look: a RomM that is stopped or scanning stays owed; one that refuses the token isn't asked twice.
func TestLookStaysOwedUntilRommTakesIt(t *testing.T) {
	f := &fake{scan: 409}
	root, env := home(t, f, "ROMM_SCAN_TOKEN="+secret+"\n")
	ctx := context.Background()
	if err := Look(ctx, root, env); err != nil || len(f.asked) > 0 {
		t.Fatalf("asked with nothing owed: %v %v", err, f.asked)
	}
	Owe(root)
	if err := Look(ctx, root, env); !errors.Is(err, ErrBusy) || !media.LoadRecord(root).RommOwed {
		t.Errorf("busy: %v, owed %v", err, media.LoadRecord(root).RommOwed)
	}
	away := map[string]string{"ROMM_PORT": "1", EnvName: secret}
	if err := Look(ctx, root, away); !errors.Is(err, ErrAway) || !media.LoadRecord(root).RommOwed {
		t.Errorf("stopped: %v", err)
	}
	f.scan = 0
	stopped, cancel := context.WithCancel(ctx)
	cancel() // the filing was stopped by hand: what it filed is still told
	if err := Look(stopped, root, env); err != nil || media.LoadRecord(root).RommOwed {
		t.Errorf("taken: %v, owed %v", err, media.LoadRecord(root).RommOwed)
	}
	Owe(root)
	f.asked = nil
	env[EnvName] = "rmm_gone"
	err := Look(ctx, root, env)
	if !errors.Is(err, ErrPairAgain) || strings.Contains(err.Error(), "rmm_gone") {
		t.Errorf("refused: %v", err)
	}
	if Look(ctx, root, env) != nil || len(f.asked) != 1 || State(root, env, media.LoadRecord(root)) != "again" {
		t.Errorf("refused, then asked %d times, %q", len(f.asked), State(root, env, media.LoadRecord(root)))
	}
}

// A token is never sent on to where a redirect points.
func TestScanFollowsNoRedirect(t *testing.T) {
	hit := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer srv.Close()
	if err := Scan(context.Background(), srv.URL, secret); !errors.Is(err, ErrAway) || hit {
		t.Errorf("%v, followed %v", err, hit)
	}
}

// Only a run that changed RomM's folders owes it a look.
func TestMoved(t *testing.T) {
	run := func(res map[string]any) media.Run { return media.Run{OK: true, Result: res} }
	for _, c := range []struct {
		kind string
		res  map[string]any
		want bool
	}{
		{"games", map[string]any{"filed": 3.0}, true},
		{"games", map[string]any{"restored": 1.0}, true},
		{"games", map[string]any{"added": 2.0}, true},
		{"games", map[string]any{"filed": 0.0, "to_file": 9.0}, false},
		{"games", nil, false},
		{"inbox", map[string]any{"applied": true, "filed": map[string]any{"games": 1.0}}, true},
		{"inbox", map[string]any{"applied": false, "filed": map[string]any{"games": 1.0}}, false},
		{"inbox", map[string]any{"applied": true, "filed": map[string]any{"music": 4.0}}, false},
		{"comics", map[string]any{"filed": 5.0}, false},
	} {
		if got := Moved(c.kind, run(c.res)); got != c.want {
			t.Errorf("%s %v: %v", c.kind, c.res, got)
		}
	}
}
