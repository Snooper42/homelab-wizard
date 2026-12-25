package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	mediapkg "github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/people"
)

func raw(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// mineMethods are the calls of a member's own Homelab.
var mineMethods = []string{"MyHome", "SaveMyHome", "RestartMine", "MyLibrary", "MyNewest", "MyItems", "MyItem", "MyCovers"}

// Each of them answers a member's own phone alone: not the owner's, not a
// wall screen, nor a phone of someone no longer in the household.
func TestMineIsForAMembersOwnPhone(t *testing.T) {
	h := memberHomelab(t, []people.Person{anna})
	m := h.serveCmd().PhoneMethods()
	args := map[string][]json.RawMessage{
		"SaveMyHome": {raw(t, people.Home{})}, "RestartMine": {str("immich-server")},
		"MyItems": {str("music"), str(""), str(""), raw(t, 0), raw(t, 20)}, "MyItem": {str("music"), str("x")}, "MyCovers": {str("music"), raw(t, []string{"x"})},
	}
	for _, name := range mineMethods {
		if !m[name].Member {
			t.Errorf("%s isn't for a member's phone", name)
		}
		for who, ctx := range map[string]context.Context{
			"the owner's phone": companion.WithCaller(context.Background(), companion.Device{ID: "o", CanChange: true}),
			"someone removed":   phoneOf(people.Person{Username: "gone", Name: "Gone"}),
		} {
			if got, _, err := m[name].Call(ctx, args[name]); err == nil {
				t.Errorf("%s answered %s: %v", name, who, got)
			}
		}
	}
}

// What a member may change is theirs, and only over https.
func TestMineChangesNeedHerPhoneAndHTTPS(t *testing.T) {
	h := memberHomelab(t, []people.Person{anna})
	store := companion.NewStore(filepath.Join(h.Root, "data", "phones.json"))
	token := func(pair func() (string, error)) string {
		t.Helper()
		code, err := pair()
		if err != nil {
			t.Fatal(err)
		}
		_, tok, err := store.Pair(code, "")
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	hers := token(func() (string, error) { return store.NewPersonPairing("anna", "Anna") })
	owners := token(func() (string, error) { return store.NewPairing("Mine", true, "edit") })
	srv := (&companion.Server{Store: store, Methods: h.serveCmd().PhoneMethods()}).Handler()
	call := func(tok, method, body, from string) (int, string) {
		code, _, said := ask(srv, from, tok, http.MethodPost, "/api/call/"+method, body)
		return code, said
	}
	save := `[{"order":["immich-server"],"colour":"#7c3aed"}]`
	if code, said := call(hers, "SaveMyHome", save, onWiFi); code != http.StatusForbidden {
		t.Errorf("over plain Wi-Fi: %d %s", code, said)
	}
	if code, said := call(hers, "SaveMyHome", save, onTailnet); code != http.StatusOK {
		t.Fatalf("her own Home: %d %s", code, said)
	}
	if got := people.LoadHome(h.Root, "anna"); got.Colour != "#7c3aed" || !slices.Equal(got.Order, []string{"immich-server"}) {
		t.Errorf("kept: %+v", got)
	}
	if code, said := call(owners, "SaveMyHome", save, onTailnet); code != http.StatusForbidden {
		t.Errorf("the owner's phone: %d %s", code, said)
	}
	for _, method := range []string{"AppAction", "StopUntil", "SaveSettings", "BackupNow", "TidyUp", "TidyRun", "Settings", "Phones"} {
		if code, said := call(hers, method, `["immich-server","restart"]`, onTailnet); code != http.StatusForbidden && code != http.StatusNotFound {
			t.Errorf("%s on her phone: %d %s", method, code, said)
		}
	}
}

// Her code makes the phone hers from its first moment.
func TestAPersonsCodeMakesTheirPhone(t *testing.T) {
	store := companion.NewStore(filepath.Join(t.TempDir(), "phones.json"))
	code, err := store.NewPersonPairing("anna", "Anna")
	if err != nil {
		t.Fatal(err)
	}
	d, _, err := store.Pair(code, "ignored")
	if err != nil || d.Person != "anna" || d.PersonName != "Anna" || d.CanChange || d.Finances != companion.FinancesEdit || d.Name != "Anna’s phone" {
		t.Errorf("%+v %v", d, err)
	}
	if _, err := store.NewPersonPairing("", ""); err == nil {
		t.Error("a code for nobody")
	}
}

func TestSheRestartsOnlyHerStuckApps(t *testing.T) {
	for name, tc := range map[string]struct {
		app  api.AppStatus
		want bool
	}{
		"working":               {api.AppStatus{State: "running", Health: "healthy"}, false},
		"starting":              {api.AppStatus{State: "running", Health: "starting"}, false},
		"unhealthy":             {api.AppStatus{State: "running", Health: "unhealthy"}, true},
		"restarting for good":   {api.AppStatus{State: "running", Health: "restarting"}, true},
		"not answering":         {api.AppStatus{State: "running", NotAnswering: "HTTP 502"}, true},
		"stopped by itself":     {api.AppStatus{State: "stopped", StoppedWhy: "ran out of memory"}, true},
		"asleep":                {api.AppStatus{State: "stopped", Asleep: true, StoppedWhy: "it quit with an error"}, false},
		"stopped on purpose":    {api.AppStatus{State: "stopped"}, false},
		"waiting for its drive": {api.AppStatus{State: "stopped", StoppedWhy: "its drive is away", WaitingFor: "/Volumes/Media"}, false},
		"not installed":         {api.AppStatus{State: "missing"}, false},
	} {
		if got := servecmd.Unwell(tc.app); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Locked from the start: nothing of hers is taken in plain, before her
// lock or after it, until she turns it off herself.
func TestHerFinancesAreLockedFromTheStart(t *testing.T) {
	first := anna
	first.LockFinances = true
	h := memberHomelab(t, []people.Person{first})
	m := h.serveCmd().PhoneMethods()
	ctx := phoneOf(first)
	plan := raw(t, finance.Plan{Rev: "new", Currency: "USD"})
	refused := func(when string, want error) {
		t.Helper()
		for name, args := range map[string][]json.RawMessage{
			"SaveFinances": {plan}, "TryFinances": {plan, raw(t, finance.Ledger{})}, "SaveFinancesLedger": {raw(t, finance.Ledger{})}, "SaveFinancesReceipt": {str("data:image/png;base64,AAAA")},
		} {
			if _, _, err := m[name].Call(ctx, args); !errors.Is(err, want) {
				t.Errorf("%s, %s: %v", when, name, err)
			}
		}
	}
	mine, _, err := m["MyHome"].Call(ctx, nil)
	if err != nil || !mine.(servecmd.Mine).LockFirst {
		t.Errorf("MyHome doesn't say the lock comes first: %+v %v", mine, err)
	}
	refused("before her lock", servecmd.ErrLockFirst)
	if _, err := os.Stat(finance.Path(servecmd.MemberRoot(h.Root, "anna"))); !os.IsNotExist(err) {
		t.Errorf("something was kept plain: %v", err)
	}
	// Her lock is made around the usual empty plan, read as it always is.
	if _, _, err := m["Finances"].Call(ctx, nil); err != nil {
		t.Fatalf("the empty plan: %v", err)
	}
	got, _, err := m["SaveFinancesSealed"].Call(ctx, []json.RawMessage{str("new"), sealedByPhone(t, "{}")})
	if err != nil {
		t.Fatalf("her lock: %v", err)
	}
	if mine, _, _ := m["MyHome"].Call(ctx, nil); mine.(servecmd.Mine).LockFirst {
		t.Error("locked, and still asked to")
	}
	refused("locked", servecmd.ErrPrivate)
	// She turns it off herself: plain from here on, as the page told her.
	if _, _, err := m["UnsealFinances"].Call(ctx, []json.RawMessage{str(got.(servecmd.SealedSaved).Rev), plan, raw(t, finance.Ledger{})}); err != nil {
		t.Fatal(err)
	}
	if list, _ := people.Load(people.Path(h.Root)); list[0].LockFinances {
		t.Error("she turned it off, and it would come back")
	}
}

// The Library as she browses it: no folder, no job, nothing hidden.
func TestSheBrowsesTheLibrary(t *testing.T) {
	h := memberHomelab(t, []people.Person{anna})
	media := t.TempDir()
	env := map[string]string{"MEDIA_ROOT": media}
	for kind, f := range map[string]string{"movies": "Example Film (2020)/Example Film (2020).mkv", "music": "Example Band/First Album/01 Song.flac", "tv": "Example Show/Season 01/Example Show S01E01.mkv"} {
		path := filepath.Join(mediapkg.Library(env, "", kind), filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(h.Root, ".env"), []byte("MEDIA_ROOT="+media+"\nTIDY_HIDDEN=tv\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := h.serveCmd().PhoneMethods()
	call := func(name string, args ...json.RawMessage) string {
		t.Helper()
		if !m[name].Private {
			t.Errorf("%s is sent without https", name)
		}
		v, _, err := m[name].Call(phoneOf(anna), args)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out := string(raw(t, v))
		if strings.Contains(out, media) || strings.Contains(out, "Example Show") {
			t.Errorf("%s says a folder or a hidden library: %s", name, out)
		}
		return out
	}
	if got := call("MyLibrary"); !strings.Contains(got, "movies") || !strings.Contains(got, "music") || strings.Contains(got, `"tv"`) {
		t.Errorf("kinds: %s", got)
	}
	films := call("MyItems", str("movies"), str(""), str("newest"), raw(t, 0), raw(t, 20))
	if !strings.Contains(films, "Example Film") {
		t.Errorf("films: %s", films)
	}
	var list struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(films), &list); err != nil || len(list.Items) != 1 {
		t.Fatalf("%v %s", err, films)
	}
	if got := call("MyItem", str("movies"), str(list.Items[0].ID)); !strings.Contains(got, "Example Film") {
		t.Errorf("the film: %s", got)
	}
	call("MyNewest")
	call("MyCovers", str("movies"), raw(t, []string{list.Items[0].ID}))
	for _, name := range []string{"MyItems", "MyItem", "MyCovers"} {
		args := map[string][]json.RawMessage{"MyItems": {str("tv"), str(""), str(""), raw(t, 0), raw(t, 20)}, "MyItem": {str("tv"), str("x")}, "MyCovers": {str("tv"), raw(t, []string{"x"})}}[name]
		if _, _, err := m[name].Call(phoneOf(anna), args); err == nil {
			t.Errorf("%s answers for a hidden library", name)
		}
	}
}

// Their Homelab opens on the page they picked; the owner's phone, on Home.
func TestAMembersHomelabOpensWhereTheyPicked(t *testing.T) {
	h := memberHomelab(t, []people.Person{anna})
	screen := h.serveCmd().PhoneMethods()["Screen"]
	owner := companion.WithCaller(context.Background(), companion.Device{ID: "o", CanChange: true})
	for start, want := range map[string]string{"": "status", "library": "tidy", "finances": "finances"} {
		if err := people.SaveHome(h.Root, "anna", people.Home{Start: start}); err != nil {
			t.Fatal(err)
		}
		if got, _, err := screen.Call(phoneOf(anna), nil); err != nil || got != want {
			t.Errorf("%q opens on %v (%v), want %s", start, got, err, want)
		}
		if got, _, err := screen.Call(owner, nil); err != nil || got != "status" {
			t.Errorf("the owner's phone opens on %v (%v)", got, err)
		}
	}
}
