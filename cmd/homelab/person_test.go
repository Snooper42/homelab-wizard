package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/appscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestPersonAddAndRemove(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "pocket-id", Image: "ghcr.io/pocket-id/pocket-id:v2", Running: true, Project: "homelab_security", Service: "pocket-id"},
		{Name: "immich-server", Image: "ghcr.io/immich-app/immich-server:v3", Running: true, Project: "homelab_immich", Service: "immich-server"},
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"},
	})
	users := map[string]map[string]any{}
	u, _ := url.Parse(fakePocketID(t, users).URL)
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com", "POCKET_ID_PORT="+u.Port(), "POCKET_ID_API_KEY=the-api-key-0123456789")

	// Without an email, Pocket ID's own reason is what is said, and nobody is added.
	out, code := homelabCmd(t, root, "", "person", "add", "Anna Smith", "--apply")
	if code == 0 || !strings.Contains(out, "✗ Pocket ID says: Email is required") || len(users) != 0 {
		t.Fatalf("no email (exit %d):\n%s", code, out)
	}
	out, code = homelabCmd(t, root, "", "person", "add", "Anna Smith", "--email", "anna@example.com", "--apply")
	if code != 0 {
		t.Fatalf("add (exit %d):\n%s", code, out)
	}
	if got := users["u-1"]; got["username"] != "anna" || got["firstName"] != "Anna" || got["lastName"] != "Smith" || got["email"] != "anna@example.com" {
		t.Errorf("Pocket ID got %v", got)
	}
	page, err := os.ReadFile(people.WelcomePath(root, "anna"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Welcome, Anna<", "https://id.example.com/lc/abcdef123456", "https://photos.example.com", "Phone app: Immich", "Bitwarden"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the welcome page lacks %q", want)
		}
	}
	// The sheet for the fridge, beside it and linked from it: the apps and their codes, never the sign-in link.
	sheet, err := os.ReadFile(people.SheetPath(root, "anna"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sheet), "https://photos.example.com") || !strings.Contains(string(sheet), `src="data:image/svg`) || strings.Contains(string(sheet), "abcdef123456") {
		t.Errorf("the sheet for the fridge:\n%s", sheet)
	}
	if !strings.Contains(string(page), `href="anna-sheet.html"`) {
		t.Error("the welcome page does not link to the sheet")
	}
	if out, code := homelabCmd(t, root, "", "person", "add", "Anna Jones", "--apply"); code == 0 || !strings.Contains(out, "already") {
		t.Errorf("the same username twice (exit %d):\n%s", code, out)
	}
	// N53: a typed username names the person's own folder and nothing else.
	for _, u := range []string{"../../elsewhere", "a/b", ".hidden", "Anna"} {
		if out, code := homelabCmd(t, root, "", "person", "add", "Bo Lee", "--username", u, "--apply"); code == 0 || !strings.Contains(out, "is not a username") {
			t.Errorf("--username %q was taken (exit %d):\n%s", u, code, out)
		}
	}
	if out, _ := homelabCmd(t, root, "", "person"); !strings.Contains(out, "anna@example.com") {
		t.Errorf("list:\n%s", out)
	}

	// Her Finances private (sealed on her phone): the list says so, and
	// Remove keeps them unless asked, saying the owner can't open them.
	sealed := finance.SealedPath(servecmd.MemberRoot(root, "anna"))
	if err := os.MkdirAll(filepath.Dir(sealed), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sealed, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _ := homelabCmd(t, root, "", "person"); !strings.Contains(out, "keeps their Finances private") {
		t.Errorf("list:\n%s", out)
	}
	out, code = homelabCmd(t, root, "", "person", "remove", "anna", "--apply")
	if code != 0 {
		t.Fatalf("remove (exit %d):\n%s", code, out)
	}
	if !strings.Contains(out, "keep their private Finances") || !strings.Contains(out, "never open them") {
		t.Errorf("remove says nothing of her private Finances:\n%s", out)
	}
	if _, err := os.Stat(sealed); err != nil {
		t.Errorf("her private Finances went with her: %v", err)
	}
	if users["u-1"]["disabled"] != true || users["u-1"]["username"] != "anna" {
		t.Errorf("after remove Pocket ID has %v", users["u-1"])
	}
	list, _ := people.Load(people.Path(root))
	if len(list) != 1 || list[0].Active() {
		t.Errorf("household: %+v", list)
	}
	if _, err := os.Stat(filepath.Join(root, "data", "people", "anna.html")); err == nil {
		t.Error("the welcome page of someone removed is still there")
	}
	if _, err := os.Stat(people.SheetPath(root, "anna")); err == nil {
		t.Error("the sheet of someone removed is still there")
	}
}

// fakePocketID answers Pocket ID's admin API for one user, u-1.
// usersMu guards the users a fake Pocket ID keeps: its server writes them on its own goroutine.
var usersMu sync.Mutex

func fakePocketID(t *testing.T, users map[string]map[string]any) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "the-api-key-0123456789" {
			w.WriteHeader(401)
			return
		}
		usersMu.Lock()
		defer usersMu.Unlock()
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/users":
			var u map[string]any
			_ = json.NewDecoder(r.Body).Decode(&u)
			if u["email"] == nil { // as Pocket ID 2.19 answers, out of the box
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"error":"Email is required","code":"validation_failed"}`))
				return
			}
			u["id"] = "u-1"
			users["u-1"] = u
			w.WriteHeader(201)
			_ = json.NewEncoder(w).Encode(u)
		case r.Method == "POST" && r.URL.Path == "/api/users/u-1/one-time-access-token":
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"token":"abcdef123456"}`))
		case r.Method == "GET" && r.URL.Path == "/api/users/u-1":
			_ = json.NewEncoder(w).Encode(users["u-1"])
		case r.Method == "PUT" && r.URL.Path == "/api/users/u-1":
			var u map[string]any
			_ = json.NewDecoder(r.Body).Decode(&u)
			users["u-1"] = u
			_ = json.NewEncoder(w).Encode(u)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestPersonAppAccounts(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "pocket-id", Image: "ghcr.io/pocket-id/pocket-id:v2", Running: true, Project: "homelab_security", Service: "pocket-id"},
		{Name: "navidrome", Image: "deluan/navidrome:latest", Running: true, Project: "homelab_media", Service: "navidrome"},
	})
	pocket, _ := url.Parse(fakePocketID(t, map[string]map[string]any{}).URL)
	// Jellyfin and Navidrome, each keeping passwords by username.
	jf := map[string]string{"Snooper42": "owner-pw"}
	jfOff := map[string]bool{}
	jfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != `MediaBrowser Token="jf-key"` {
			w.WriteHeader(401)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case r.URL.Path == "/Users":
			var list []map[string]string
			for name := range jf {
				list = append(list, map[string]string{"Id": name, "Name": name})
			}
			_ = json.NewEncoder(w).Encode(list)
		case r.URL.Path == "/Users/New":
			jf[body["Name"].(string)] = body["Password"].(string)
		case r.URL.Path == "/Users/Password":
			jf[r.URL.Query().Get("userId")] = body["NewPw"].(string)
		case strings.HasSuffix(r.URL.Path, "/Policy"):
			jfOff[strings.Split(r.URL.Path, "/")[2]] = body["IsDisabled"] == true
		case strings.HasPrefix(r.URL.Path, "/Users/"):
			_, _ = w.Write([]byte(`{"Policy":{"IsDisabled":false}}`))
		}
	}))
	defer jfSrv.Close()
	appscmd.JellyfinAPI = jfSrv.URL
	defer func() { appscmd.JellyfinAPI = "http://127.0.0.1:8096" }()
	nd := map[string]string{"homelab": "nd-admin"}
	ndSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case r.URL.Path == "/auth/login":
			if body["username"] != "homelab" || body["password"] != "nd-admin" {
				w.WriteHeader(401)
				return
			}
			_, _ = w.Write([]byte(`{"id":"homelab","token":"t","isAdmin":true}`))
		case r.Header.Get("X-ND-Authorization") != "Bearer t":
			w.WriteHeader(401)
		case r.Method == "GET" && r.URL.Path == "/api/user":
			var list []map[string]string
			for name := range nd {
				list = append(list, map[string]string{"id": name, "userName": name})
			}
			_ = json.NewEncoder(w).Encode(list)
		case r.Method == "POST":
			nd[body["userName"].(string)] = body["password"].(string)
		case r.Method == "GET":
			_ = json.NewEncoder(w).Encode(map[string]string{"userName": strings.TrimPrefix(r.URL.Path, "/api/user/")})
		case r.Method == "PUT":
			nd[body["userName"].(string)] = body["password"].(string)
		}
	}))
	defer ndSrv.Close()
	ndURL, _ := url.Parse(ndSrv.URL)
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com", "POCKET_ID_PORT="+pocket.Port(), "POCKET_ID_API_KEY=the-api-key-0123456789",
		"JELLYFIN_API_KEY=jf-key", "NAVIDROME_ADMIN_USER=homelab", "NAVIDROME_ADMIN_PASSWORD=nd-admin", "NAVIDROME_PORT="+ndURL.Port())
	page := func() string { b, _ := os.ReadFile(people.WelcomePath(root, "anna")); return string(b) }

	out, code := homelabCmd(t, root, "", "person", "add", "Anna Smith", "--email", "anna@example.com", "--apply")
	if code != 0 || !strings.Contains(out, `Jellyfin: made the account "anna"`) || !strings.Contains(out, `Navidrome: made the account "anna"`) {
		t.Fatalf("add (exit %d):\n%s", code, out)
	}
	pw := jf["anna"]
	if pw == "" || nd["anna"] != pw || strings.Contains(out, pw) {
		t.Fatalf("one password for both, never printed: jellyfin %q, navidrome %q\n%s", pw, nd["anna"], out)
	}
	for _, want := range []string{"Apps with a password of their own", "<code>" + pw + "</code>", "https://jellyfin.example.com", "address jellyfin.example.com, port 443, HTTPS on", "https://navidrome.example.com", "music.example.com", "except the few with a password of their own"} {
		if !strings.Contains(page(), want) {
			t.Errorf("the welcome page lacks %q", want)
		}
	}

	// A new sign-in link: the logins are listed, the password is not.
	if out, code := homelabCmd(t, root, "", "person", "welcome", "anna"); code != 0 || strings.Contains(page(), pw) || !strings.Contains(page(), "the one you were given") {
		t.Fatalf("welcome (exit %d):\n%s", code, out)
	}

	// Reset password: one new password in both, on a fresh page.
	if out, code := homelabCmd(t, root, "", "person", "password", "anna", "--apply"); code != 0 || !strings.Contains(out, "Navidrome: anna has the new password") {
		t.Fatalf("password (exit %d):\n%s", code, out)
	}
	if jf["anna"] == pw || nd["anna"] != jf["anna"] || !strings.Contains(page(), "<code>"+jf["anna"]+"</code>") {
		t.Fatalf("new password: jellyfin %q, navidrome %q", jf["anna"], nd["anna"])
	}

	// Remove: Jellyfin's account is turned off, Navidrome's gets a password no one knows.
	before := nd["anna"]
	if out, code := homelabCmd(t, root, "", "person", "remove", "anna", "--apply"); code != 0 {
		t.Fatalf("remove (exit %d):\n%s", code, out)
	}
	if !jfOff["anna"] || nd["anna"] == before {
		t.Errorf("after remove: jellyfin off %v, navidrome changed %v", jfOff["anna"], nd["anna"] != before)
	}
	if jf["Snooper42"] != "owner-pw" || jfOff["Snooper42"] {
		t.Error("other accounts must be left alone")
	}
}

func TestUsername(t *testing.T) {
	for in, want := range map[string]string{"Anna Smith": "anna", "  Zoë ": "zoe", "Søren Ås": "soren", "O'Brien": "obrien", "": ""} {
		if got := people.Username(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// On SteamOS, Jellyfin is its container, answering to Jellyfin's name
// (catalog.ForSteamOS) on JELLYFIN_PORT: the accounts reach it there, and
// its welcome page and messages are Jellyfin's.
func TestPersonAppAccountsOnSteamOS(t *testing.T) {
	jfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer jfSrv.Close()
	jfURL, _ := url.Parse(jfSrv.URL)
	appscmd.JellyfinAPI = "http://127.0.0.1:1" // the native app's, which SteamOS has not
	defer func() { appscmd.JellyfinAPI = "http://127.0.0.1:8096" }()
	c := clitest.CatalogOf(t)
	c.ForSteamOS()
	var out strings.Builder
	h := &homelab{Homelab: &cli.Homelab{UI: &ui.UI{Out: &out}, Catalog: c}}
	env := map[string]string{"HOMELAB_DOMAIN": "example.com", "JELLYFIN_API_KEY": "old-key", "JELLYFIN_PORT": jfURL.Port()}

	if accts := h.AppsCmd().AppAccounts(context.Background(), env, people.Person{Username: "anna"}, "welcome", ""); len(accts) != 0 {
		t.Fatalf("a refused key gives no account: %+v", accts)
	}
	if !strings.Contains(out.String(), "the key in JELLYFIN_API_KEY was refused") {
		t.Errorf("Jellyfin on JELLYFIN_PORT, refusing the key, should say so:\n%s", out.String())
	}
	a, _ := c.Get("jellyfin")
	if acct := h.AppsCmd().Account("jellyfin", a, env, "anna", "pw"); !strings.Contains(acct.Steps, "In Infuse") || acct.For == "" {
		t.Errorf("Jellyfin's login on SteamOS lacks what it is for and Infuse's steps: %+v", acct)
	}
}

// Settings › People on the web page: what Pocket ID refuses is said in its own words, never "exit status 1", and with
// an email the person is added.
func TestPersonFromTheWebPage(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "pocket-id", Image: "ghcr.io/pocket-id/pocket-id:v2", Running: true, Project: "homelab_security", Service: "pocket-id"},
	})
	t.Setenv(asCLI, "1")
	users := map[string]map[string]any{}
	u, _ := url.Parse(fakePocketID(t, users).URL)
	root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com", "POCKET_ID_PORT="+u.Port(), "POCKET_ID_API_KEY=the-api-key-0123456789")
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	add := func(email string) ([]string, error) {
		mail, _ := json.Marshal(email)
		_, lines, err := h.ServeCmd().ServedMethods()["PersonAction"].Call(context.Background(), []json.RawMessage{json.RawMessage(`"add"`), json.RawMessage(`"Anna"`), mail})
		return lines, err
	}
	kept := func() (int, any) {
		usersMu.Lock()
		defer usersMu.Unlock()
		return len(users), users["u-1"]["username"]
	}
	lines, err := add("")
	if n, _ := kept(); err == nil || err.Error() != "Pocket ID says: Email is required" || n != 0 {
		t.Fatalf("no email: %v\n%s", err, strings.Join(lines, "\n"))
	}
	lines, err = add("anna@example.com")
	if _, name := kept(); err != nil || name != "anna" {
		t.Fatalf("with one: %v\n%s", err, strings.Join(lines, "\n"))
	}
}

// A guest's access ends by itself: their sign-in and the accounts the
// homelab made for them, never one that was there before, and what could
// not be turned off is tried again.
func TestGuestEnds(t *testing.T) {
	quietDesktop(t)
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "pocket-id", Image: "ghcr.io/pocket-id/pocket-id:v2", Running: true, Project: "homelab_security", Service: "pocket-id"},
		{Name: "navidrome", Image: "deluan/navidrome:latest", Running: true, Project: "homelab_media", Service: "navidrome"},
	})
	users := map[string]map[string]any{}
	pocket, _ := url.Parse(fakePocketID(t, users).URL)
	var mu sync.Mutex
	nd := map[string]string{"homelab": "nd-admin"}
	down := false
	ndSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case down:
			w.WriteHeader(500)
		case r.URL.Path == "/auth/login":
			_, _ = w.Write([]byte(`{"id":"homelab","token":"t","isAdmin":true}`))
		case r.Method == "GET" && r.URL.Path == "/api/user":
			var list []map[string]string
			for name := range nd {
				list = append(list, map[string]string{"id": name, "userName": name})
			}
			_ = json.NewEncoder(w).Encode(list)
		case r.Method == "GET":
			_ = json.NewEncoder(w).Encode(map[string]string{"userName": strings.TrimPrefix(r.URL.Path, "/api/user/")})
		default:
			nd[body["userName"].(string)] = body["password"].(string)
		}
	}))
	defer ndSrv.Close()
	ndURL, _ := url.Parse(ndSrv.URL)
	password := func(who string) string { mu.Lock(); defer mu.Unlock(); return nd[who] }
	setDown := func(is bool) { mu.Lock(); defer mu.Unlock(); down = is }
	off := func() bool { usersMu.Lock(); defer usersMu.Unlock(); return users["u-1"]["disabled"] == true }

	start := func(t *testing.T) string {
		usersMu.Lock()
		clear(users)
		usersMu.Unlock()
		root, _ := clitest.RepoCopy(t, "HOMELAB_DOMAIN=example.com", "POCKET_ID_PORT="+pocket.Port(), "POCKET_ID_API_KEY=the-api-key-0123456789",
			"NAVIDROME_ADMIN_USER=homelab", "NAVIDROME_ADMIN_PASSWORD=nd-admin", "NAVIDROME_PORT="+ndURL.Port())
		if out, code := homelabCmd(t, root, "", "person", "add", "Sam Lee", "--email", "sam@example.com", "--until", "7d", "--apply"); code != 0 || !strings.Contains(out, "end then by themselves") {
			t.Fatalf("add (exit %d):\n%s", code, out)
		}
		return root
	}
	runOut := func(t *testing.T, root string) {
		list, err := people.Load(people.Path(root))
		if err != nil {
			t.Fatal(err)
		}
		list[0].Until = time.Now().Add(-time.Minute)
		if err := people.Save(people.Path(root), list); err != nil {
			t.Fatal(err)
		}
	}
	guest := func(t *testing.T, root string) people.Person {
		list, err := people.Load(people.Path(root))
		if err != nil || len(list) != 1 {
			t.Fatalf("%+v %v", list, err)
		}
		return list[0]
	}

	t.Run("in time, then not", func(t *testing.T) {
		root := start(t)
		if g := guest(t, root); !g.Active() || len(g.Accounts) != 1 || g.Accounts[0] != "navidrome" || time.Until(g.Until) < 6*24*time.Hour {
			t.Fatalf("added: %+v", g)
		}
		if out, code := homelabCmd(t, root, "", "person", "end"); code != 0 || !guest(t, root).Active() || off() {
			t.Fatalf("ended early (exit %d):\n%s", code, out)
		}
		if out, code := homelabCmd(t, root, "", "person", "until", "sam", "never"); code != 0 || !guest(t, root).Until.IsZero() {
			t.Fatalf("until never (exit %d):\n%s", code, out)
		}
		if out, code := homelabCmd(t, root, "", "person", "until", "sam", "2020-01-01"); code == 0 || !strings.Contains(out, "has passed") {
			t.Fatalf("a day gone by (exit %d):\n%s", code, out)
		}
		runOut(t, root)
		if guest(t, root).Active() {
			t.Error("let in past their time, before anything was turned off")
		}
		// Navidrome doesn't answer: their sign-in is off, and they stay due.
		before := password("sam")
		setDown(true)
		if out, code := homelabCmd(t, root, "", "person", "end"); code == 0 || !off() || guest(t, root).Gone() {
			t.Fatalf("with Navidrome down (exit %d):\n%s", code, out)
		}
		setDown(false)
		if out, code := homelabCmd(t, root, "", "person", "end"); code != 0 || !guest(t, root).Gone() || password("sam") == before {
			t.Fatalf("the second try (exit %d):\n%s", code, out)
		}
		if _, err := os.Stat(people.WelcomePath(root, "sam")); err == nil {
			t.Error("their welcome page stayed")
		}
		// Back for another stay: the same accounts on again, a new password, a new end.
		shut := password("sam")
		if out, code := homelabCmd(t, root, "", "person", "add", "Sam Lee", "--email", "sam@example.com", "--until", "2w", "--apply"); code != 0 || off() {
			t.Fatalf("back (exit %d):\n%s", code, out)
		}
		if g := guest(t, root); !g.Active() || time.Until(g.Until) < 13*24*time.Hour || password("sam") == shut {
			t.Errorf("back: %+v", g)
		}
		if page, err := os.ReadFile(people.WelcomePath(root, "sam")); err != nil || !strings.Contains(string(page), "<code>"+password("sam")+"</code>") {
			t.Errorf("their new password is not on their new page (%v)", err)
		}
		// The watchdog ends it by itself, and a check fails for as long as it can't.
		runOut(t, root)
		setDown(true)
		for range 2 { // confirmed on its second failing run
			_, _ = homelabCmd(t, root, "", "watchdog")
		}
		if got := failingNow(root); !slices.Contains(got, "Sam Lee's access") || !off() {
			t.Errorf("failing now: %v", got)
		}
		setDown(false)
		_, _ = homelabCmd(t, root, "", "watchdog")
		if got := failingNow(root); slices.Contains(got, "Sam Lee's access") || !guest(t, root).Gone() {
			t.Errorf("after the next round, failing: %v, %+v", got, guest(t, root))
		}
	})
	t.Run("an account that was there before", func(t *testing.T) {
		mu.Lock()
		nd["sam"] = "somebody-else"
		mu.Unlock()
		root := start(t)
		runOut(t, root)
		if out, code := homelabCmd(t, root, "", "person", "end"); code != 0 || !guest(t, root).Gone() || password("sam") != "somebody-else" {
			t.Fatalf("exit %d, password %q:\n%s", code, password("sam"), out)
		}
	})
}
