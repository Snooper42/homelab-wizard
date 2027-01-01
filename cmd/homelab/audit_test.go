package main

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
	"sort"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/settings"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/web"
)

// The security and privacy audit before 1.0 (docs/Security.md): what it
// checked by hand stays checked here.

// planted is an .env line for every secret setting, each with a value found
// nowhere else, and the values by key.
func planted(t *testing.T) ([]string, map[string]string) {
	t.Helper()
	var lines []string
	values := map[string]string{}
	for k := range settings.SecretKeys(clitest.RepoDir()) {
		values[k] = "PLANTED" + strings.ToLower(strings.ReplaceAll(k, "_", "")) + "x"
		lines = append(lines, k+"="+values[k])
	}
	if len(lines) < 40 {
		t.Fatalf("only %d secret settings found in .env.example", len(lines))
	}
	sort.Strings(lines)
	return lines, values
}

var plantedRe = regexp.MustCompile(`PLANTED[a-z0-9]+`)

// leaks are the planted secrets in a text.
func leaks(text string) []string {
	found := plantedRe.FindAllString(text, -1)
	slices.Sort(found)
	return slices.Compact(found)
}

// printsSecrets is an app whose own log holds the secrets it was given, as
// a few do when they start.
func printsSecrets() []docker.FakeContainer {
	return []docker.FakeContainer{{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Project: "homelab_security", Service: "ntfy"}}
}

// Every secret in .env planted with a value of its own: no command's
// output, no file it writes outside .env, and no report has one.
func TestNoCommandShowsASecret(t *testing.T) {
	t.Setenv(asCLI, "1")
	lines, values := planted(t)
	t.Setenv("FAKE_LOG_SECRET", values["NTFY_PUBLISH_TOKEN"])
	clitest.FakeDocker(t, printsSecrets())
	fakeSystemctl(t)
	root, _ := clitest.RepoCopy(t, append(lines, "TZ=Europe/Lisbon", "PHONE_COMPANION=true")...)
	for _, args := range [][]string{
		{"validate"}, {"status", "--all"}, {"--json", "status"}, {"doctor"}, {"setup"}, {"plan", "vikunja"}, {"--json", "plan", "vikunja"},
		{"install", "vikunja", "--apply"}, {"schedule", "status"}, {"notify"}, {"digest"}, {"backup"}, {"backup", "--apply"}, {"history"},
		{"report", "--stdout"}, {"report"}, {"logs", "ntfy"}, {"problems"}, {"problems", "ntfy"}, {"problems", "ntfy", "--copy"}, {"--json", "problems", "ntfy"}, {"phone", "list"}, {"person", "list"}, {"updates"}, {"update", "--all"}, {"links"},
		{"wire"}, {"domain", "setup"}, {"watchdog"}, {"frobnicate"}, {"install", "no-such-app"},
	} {
		out, code := homelabCmd(t, root, "", args...)
		if got := leaks(out); len(got) > 0 {
			t.Errorf("homelab %s (exit %d) shows %v", strings.Join(args, " "), code, got)
		}
	}
	// What those commands wrote.
	files := 0
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		files++
		got := leaks(string(data))
		if len(got) == 0 {
			return nil
		}
		fi, err := d.Info()
		rel, _ := filepath.Rel(root, p)
		switch {
		case err != nil:
			t.Error(err)
		// The backup's copy of .env, which the encrypted Secrets job takes.
		case !strings.HasPrefix(filepath.Base(p), ".env") && filepath.ToSlash(rel) != "recovery-staging/secrets/homelab.env":
			t.Errorf("%s holds %v", rel, got)
		case runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600:
			t.Errorf("%s holds secrets and is %v, want 0600", rel, fi.Mode().Perm())
		}
		return nil
	})
	if files < 40 {
		t.Errorf("looked in %d files", files)
	}
}

// auditServer is homelab serve with every method it serves, over a homelab
// with a household member, and its phones' store.
func auditServer(t *testing.T, env ...string) (*companion.Server, *companion.Store) {
	t.Helper()
	root, _ := clitest.RepoCopy(t, append(env, "PHONE_COMPANION=true", "TZ=Europe/Lisbon")...)
	if err := people.Save(people.Path(root), []people.Person{{Username: "maya", Name: "Maya", Apps: []string{"jellyfin"}}}); err != nil {
		t.Fatal(err)
	}
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	store := companion.NewStore(companion.StorePath(root))
	return &companion.Server{Store: store, Methods: h.ServeCmd().ServedMethods(), Files: web.Files()}, store
}

// paired is a new phone's token.
func paired(t *testing.T, store *companion.Store, name string, canChange bool, finances string) (string, companion.Device) {
	t.Helper()
	code, err := store.NewPairing(name, canChange, finances)
	if err != nil {
		t.Fatal(err)
	}
	d, token, err := store.Pair(code, name)
	if err != nil {
		t.Fatal(err)
	}
	return token, d
}

// ask is one request to homelab serve from an address, with a phone's token.
func ask(h http.Handler, from, token, method, path, body string) (int, http.Header, string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = from + ":51000"
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code, w.Header(), w.Body.String()
}

const (
	onTailnet = "100.64.0.9"
	onWiFi    = "10.0.0.30"
)

// Every route homelab serve answers, asked by each kind of caller: an
// unpaired one gets nothing, a phone that may only look changes nothing, a
// household member's reaches only what is theirs, a wall screen no
// settings, and over plain Wi-Fi nothing private, no money, and no change.
// What a member may change of their own (Own) is theirs alone.
// The method itself never runs for a caller refused.
func TestEveryRouteChecksWhoAsks(t *testing.T) {
	s, store := auditServer(t)
	ran := ""
	for name, m := range s.Methods {
		m.HostOnlyFor, m.Stream = nil, nil
		m.Call = func(context.Context, []json.RawMessage) (any, []string, error) { ran = name; return nil, nil, nil }
		s.Methods[name] = m
	}
	h := s.Handler()
	owner, _ := paired(t, store, "Owner", true, companion.FinancesEdit)
	looker, _ := paired(t, store, "Looks", false, companion.FinancesView)
	noMoney, _ := paired(t, store, "No money", true, "")
	maya, d := paired(t, store, "Maya's", false, companion.FinancesEdit)
	if _, err := store.SetPerson(d.ID, "maya", "Maya"); err != nil {
		t.Fatal(err)
	}
	wall, d := paired(t, store, "Wall", false, "")
	if _, err := store.MarkKiosk(d.ID); err != nil {
		t.Fatal(err)
	}
	gone, d := paired(t, store, "Gone", true, companion.FinancesEdit)
	if _, err := store.Remove(d.ID); err != nil {
		t.Fatal(err)
	}

	for name, m := range s.Methods {
		t.Run(name, func(t *testing.T) {
			for _, c := range []struct {
				who, from, token string
				want             int
			}{
				{"the owner, on the tailnet", onTailnet, owner, ok(!m.Own)},
				{"nobody paired", onTailnet, "", 401},
				{"a made-up token", onTailnet, "not-a-token", 401},
				{"a phone removed", onTailnet, gone, 401},
				{"the internet", "203.0.113.7", owner, 403},
				{"one that may only look", onTailnet, looker, ok(!m.Own && !m.Change && m.Finances != companion.FinancesEdit)},
				{"one without Finances", onTailnet, noMoney, ok(!m.Own && m.Finances == "")},
				{"a member's", onTailnet, maya, ok(m.Member && !m.Change)},
				{"a member's, over plain Wi-Fi", onWiFi, maya, ok(m.Member && !m.Own && !m.Change && !m.Private && m.Finances == "")},
				{"a wall screen", onTailnet, wall, ok(!m.Own && !m.Change && !m.Private && m.Finances == "")},
				{"the owner, over plain Wi-Fi", onWiFi, owner, ok(!m.Own && !m.Change && !m.Private && m.Finances == "")},
			} {
				ran = ""
				code, _, body := ask(h, c.from, c.token, http.MethodPost, "/api/call/"+name, "[]")
				if code != c.want {
					t.Errorf("%s: %d, want %d: %s", c.who, code, c.want, body)
				}
				if (ran == name) != (code == 200) {
					t.Errorf("%s: answered %d and ran %q", c.who, code, ran)
				}
			}
			if code, _, _ := ask(h, onTailnet, owner, http.MethodGet, "/api/call/"+name, ""); code != http.StatusMethodNotAllowed {
				t.Errorf("a link can call it: GET answers %d", code)
			}
		})
	}
	for _, path := range []string{"/api/me", "/api/events"} {
		for who, token := range map[string]string{"nobody paired": "", "a phone removed": gone} {
			if code, _, _ := ask(h, onTailnet, token, http.MethodGet, path, ""); code != 401 {
				t.Errorf("%s from %s: %d, want 401", path, who, code)
			}
		}
	}
}

func ok(yes bool) int {
	if yes {
		return http.StatusOK
	}
	return http.StatusForbidden
}

// A served method that changes something says so, so a phone that may only
// look is refused it: every one that doesn't is listed here, read and found
// to change nothing. A new one is read before it joins them. The two a
// household member may change of their own (Method.Own) are named apart.
func TestEveryChangeIsMarkedAsOne(t *testing.T) {
	s, _ := auditServer(t)
	var reads, own []string
	for name, m := range s.Methods {
		switch {
		case m.Own:
			own = append(own, name)
		case !m.Change && m.Finances != companion.FinancesEdit:
			reads = append(reads, name)
		}
	}
	slices.Sort(reads)
	slices.Sort(own)
	if got := strings.Join(own, " "); got != "RestartMine SaveMyHome" {
		t.Errorf("what a member may change of their own: %s", got)
	}
	if got := strings.Join(reads, " "); got != servedReads {
		t.Errorf("the methods that say they only read:\n%s\nwant:\n%s", got, servedReads)
	}
}

// Ask adds one to the month's count (data/ask.json) and changes nothing else.
// Requests keeps what Seerr said last (data/asked.json), and RequestsPoster its pictures: neither asks for anything.
// PlayerFilms finds links by name (homelab links stream --find), the library read-only.
// SetPush keeps where the calling device's own browser takes its alerts, and nothing of the homelab's.
// SetMyAlerts keeps which alerts the calling device hears, and TestAlert sends one to that device alone.
const servedReads = `AdBlocking AlertLog AlertSettings Alerts Answers AppGuide AppIcon AppPeople AppUpdatePlan Ask AskState BackupGaps Backups BestVersions Catalog CleanupPlan Disks Downloads DownloadsPrivate DuplicatiJobs ExplainLogs Explainer Finances FinancesCalendar FinancesCardPicture FinancesCardPrices FinancesDemo FinancesLedger FinancesReceipt FinancesSealed FinancesSealedReceipt FinancesShared FinancesWall FixPlan FreeSoftware History HomeDNS Host Kept LastCrash LastStatus Lately Links LogProblems Logs Month MoveInPlan MyCovers MyHome MyItem MyItems MyLibrary MyNewest NetSpeed Notes OpenSheet People PlayerFilms Playing PrivateFinances Protection Push QR ReleaseNotes Report ReportLive Requests RequestsFind RequestsPoster RequestsTop SavingsHistory SavingsRows Screen SecondCopy Sections SetMyAlerts SetPush SettingTests Settings Setup SignInDetails Status StatusBoard StatusFolds Storage SubscriptionLogos TailnetDevices TestAlert TestSetting TidyArtwork TidyBookState TidyCarryOn TidyCover TidyDrives TidyFindAlbums TidyFindTitles TidyFixRows TidyGaps TidyItem TidyItemCovers TidyItems TidyLetGo TidyLock TidyNewest TidyPlace TidyReaders TidyReview TidySets TidyTonight TidyUp TryFinances Unkept UpdatePlan Usage UsageHistory Watchdog Weekly WizardUpdate`

// The headers on every answer, the page's and a refusal's: no script but the
// page's own, no other site's frame around it, no address passed on.
func TestEveryAnswerHasItsHeaders(t *testing.T) {
	s, store := auditServer(t)
	h := s.Handler()
	token, _ := paired(t, store, "Owner", true, "")
	for _, path := range []string{"/", "/app.js", "/style.css", "/api/hello", "/api/me", "/manifest.webmanifest", "/no-such-page"} {
		_, head, _ := ask(h, onTailnet, token, http.MethodGet, path, "")
		for k, want := range map[string]string{"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer", "X-Frame-Options": "DENY"} {
			if head.Get(k) != want {
				t.Errorf("%s: %s is %q, want %q", path, k, head.Get(k), want)
			}
		}
		csp := head.Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'self'", "script-src 'self' 'wasm-unsafe-eval'", "frame-ancestors 'none'", "base-uri 'none'", "form-action 'self'", "object-src 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("%s: the policy has no %s: %s", path, want, csp)
			}
		}
		if strings.Contains(csp, "'unsafe-eval'") || regexp.MustCompile(`script-src[^;]*('unsafe-inline'|https?:|\*)`).MatchString(csp) {
			t.Errorf("%s: scripts may come from elsewhere: %s", path, csp)
		}
		if strings.HasPrefix(path, "/api/me") && head.Get("Cache-Control") != "no-store" {
			t.Errorf("%s may be kept along the way", path)
		}
	}
}

// Every read a phone can make, asked with every secret planted in .env and
// an app whose log prints them: none comes back, a failure's words included.
func TestNoAnswerHoldsASecret(t *testing.T) {
	t.Setenv(asCLI, "1")
	lines, values := planted(t)
	t.Setenv("FAKE_LOG_SECRET", values["NTFY_PUBLISH_TOKEN"])
	clitest.FakeDocker(t, printsSecrets())
	fakeSystemctl(t)
	s, store := auditServer(t, lines...)
	h := s.Handler()
	owner, _ := paired(t, store, "Owner", true, companion.FinancesEdit)
	for name := range s.Methods {
		if !slices.Contains(strings.Fields(servedReads), name) {
			continue
		}
		for _, args := range []string{`[]`, `["ntfy"]`, `["ntfy", 200]`} {
			if code, _, body := ask(h, onTailnet, owner, http.MethodPost, "/api/call/"+name, args); len(leaks(body)) > 0 {
				t.Errorf("%s%s (%d) answers with %v", name, args, code, leaks(body))
			}
		}
	}
}

// A failure of Docker's can quote what it was given: a phone, and the web
// page's install as it runs, get it without the secret.
func TestAFailuresWordsReachAPhoneWithoutItsSecret(t *testing.T) {
	t.Setenv(asCLI, "1")
	lines, values := planted(t)
	clitest.FakeDocker(t, printsSecrets())
	fakeSystemctl(t)
	t.Setenv("FAKE_UP_SAYS", "invalid value "+values["NTFY_PUBLISH_TOKEN"]+" for NTFY_PUBLISH_TOKEN")
	s, store := auditServer(t, lines...)
	owner, _ := paired(t, store, "Owner", true, "")
	for path, args := range map[string]string{"Install": `[["vikunja"], {}]`, "AppAction": `["ntfy", "start"]`} {
		_, _, body := ask(s.Handler(), onTailnet, owner, http.MethodPost, "/api/call/"+path, args)
		if len(leaks(body)) > 0 {
			t.Errorf("%s passes on %v: %s", path, leaks(body), body)
		}
		if !strings.Contains(body, "[redacted NTFY_PUBLISH_TOKEN]") {
			t.Errorf("%s doesn't say what failed: %s", path, body)
		}
	}
}
