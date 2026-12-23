package companion

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/engine"
)

func TestPairing(t *testing.T) {
	now := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	s := NewStore(filepath.Join(t.TempDir(), "phones.json"))
	s.Now = func() time.Time { return now }
	code, err := s.NewPairing("Anna's iPhone", false, "")
	if err != nil || len(code) != 8 {
		t.Fatalf("code %q %v", code, err)
	}
	if _, _, err := s.Pair("WRONG123", ""); err != ErrBadCode {
		t.Fatalf("a wrong code: %v", err)
	}
	d, token, err := s.Pair(strings.ToLower(code[:4])+" "+code[4:], "ignored")
	if err != nil || d.Name != "Anna's iPhone" || d.CanChange || token == "" {
		t.Fatalf("pair: %+v %q %v", d, token, err)
	}
	if _, _, err := s.Pair(code, ""); err != ErrBadCode {
		t.Fatalf("a code works once: %v", err)
	}
	if got, ok := s.Lookup(token); !ok || got.ID != d.ID || !got.LastSeen.Equal(now) {
		t.Fatalf("lookup: %+v %v", got, ok)
	}
	if _, ok := s.Lookup("not-a-token"); ok {
		t.Fatal("a wrong token works")
	}

	// Codes expire.
	late, _ := s.NewPairing("", true, "")
	now = now.Add(PairFor + time.Second)
	if _, _, err := s.Pair(late, ""); err != ErrBadCode {
		t.Fatalf("an expired code works: %v", err)
	}

	if d, err := s.SetCanChange("anna's iphone", true); err != nil || !d.CanChange {
		t.Fatalf("allow: %+v %v", d, err)
	}
	if _, err := s.Remove(d.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Lookup(token); ok || len(s.Devices()) != 0 {
		t.Fatal("a removed phone still works")
	}
}

func TestLocal(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:5000":       true,
		"10.0.0.42:5000":       true,
		"192.168.1.9:5000":     true,
		"172.18.0.5:5000":      true,
		"100.101.102.103:5000": true,
		"0.250.250.254:5000":   true,
		"[::1]:5000":           true,
		"[fd7a:115c::1]:5000":  true,
		"8.8.8.8:5000":         false,
		"[2001:db8::1]:5000":   false,
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = addr
		if got := Local(r); got != want {
			t.Errorf("%s: %v, want %v", addr, got, want)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "172.18.0.5:5000"
	r.Header.Set("Cf-Connecting-Ip", "8.8.8.8")
	if Local(r) {
		t.Error("a request through Cloudflare is let in")
	}
}

func TestServer(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "phones.json"))
	changed := false
	s := &Server{Store: store, Files: fstest.MapFS{
		"index.html": {Data: []byte(`<html lang="en"><head></head><body><script src="app.js"></script></body></html>`)},
		"app.js":     {Data: []byte("//")},
	}, Methods: map[string]Method{
		"Status": {Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			return map[string]int{"apps": 3}, nil, nil
		}},
		"AppAction": {Change: true, Call: func(_ context.Context, args []json.RawMessage) (any, []string, error) {
			changed = len(args) == 2
			return nil, []string{"$ homelab restart x"}, nil
		}},
	}}
	srv := httptest.NewServer(s.Handler()) // from 127.0.0.1
	defer srv.Close()
	do := func(method, path, token, body string) (int, map[string]any) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	if code, _ := do("POST", "/api/call/Status", "", "[]"); code != 401 {
		t.Fatalf("unpaired: %d", code)
	}
	pairCode, _ := store.NewPairing("", false, "")
	code, out := do("POST", "/api/pair", "", `{"code":"`+pairCode+`","name":"Kitchen iPad"}`)
	token, _ := out["token"].(string)
	if code != 200 || token == "" {
		t.Fatalf("pair: %d %v", code, out)
	}
	if code, out := do("POST", "/api/call/Status", token, "[]"); code != 200 || out["result"].(map[string]any)["apps"] != float64(3) {
		t.Fatalf("status: %d %v", code, out)
	}
	if code, out := do("GET", "/api/me", token, ""); code != 200 || out["name"] != "Kitchen iPad" || out["canChange"] != false {
		t.Fatalf("me: %d %v", code, out)
	}
	if code, _ := do("POST", "/api/call/AppAction", token, `["vikunja","restart"]`); code != 403 || changed {
		t.Fatalf("a read-only phone made a change: %d", code)
	}
	if code, _ := do("POST", "/api/call/SaveSettings", token, `[{}]`); code != 404 {
		t.Fatalf("a method not on the phone: %d", code)
	}
	d := store.Devices()[0]
	if _, err := store.SetCanChange(d.ID, true); err != nil {
		t.Fatal(err)
	}
	if code, out := do("POST", "/api/call/AppAction", token, `["vikunja","restart"]`); code != 200 || !changed || out["log"] == nil {
		t.Fatalf("allowed change: %d %v", code, out)
	}

	// A screen paired in kiosk mode is read-only, whatever its code allowed.
	kioskCode, _ := store.NewPairing("Hall TV", true, "")
	if code, out := do("POST", "/api/pair", "", `{"code":"`+kioskCode+`","kiosk":true}`); code != 200 || out["device"].(map[string]any)["canChange"] != false {
		t.Fatalf("kiosk pair: %d %v", code, out)
	}
	for _, p := range store.Devices() {
		if p.Name == "Hall TV" && p.CanChange {
			t.Error("a kiosk screen was kept able to make changes")
		}
	}

	// Wrong codes are counted; after MaxFailures pairing waits.
	for i := 0; i < MaxFailures; i++ {
		if code, _ := do("POST", "/api/pair", "", `{"code":"NOPE"}`); code != 403 {
			t.Fatalf("wrong code %d: %d", i, code)
		}
	}
	good, _ := store.NewPairing("", false, "")
	if code, _ := do("POST", "/api/pair", "", `{"code":"`+good+`"}`); code != 429 {
		t.Fatalf("after %d wrong codes: %d", MaxFailures, code)
	}

	// The page gets the companion's script before app.js.
	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	var page strings.Builder
	buf := make([]byte, 4096)
	n, _ := resp.Body.Read(buf)
	page.Write(buf[:n])
	resp.Body.Close()
	if !strings.Contains(page.String(), `<script src="companion.js"></script>`+"\n"+`<script src="app.js">`) || !strings.Contains(page.String(), `class="companion"`) || !strings.Contains(page.String(), "manifest.webmanifest") {
		t.Fatalf("page:\n%s", page.String())
	}
	// The page may compile WebAssembly (a member's private Finances read
	// forward on her phone, finance.wasm), and never run a string as script.
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self' 'wasm-unsafe-eval';") || strings.Contains(csp, "'unsafe-eval'") || !strings.Contains(csp, "default-src 'self';") {
		t.Errorf("CSP: %q", csp)
	}
}

func TestLinks(t *testing.T) {
	got := Links(map[string]string{"HOMELAB_DOMAIN": "example.com", "TAILSCALE_HOST": "homelab.tail1.ts.net"}, "192.168.1.10", "ABCD2345")
	want := []string{"https://homelab.example.com/#pair=ABCD2345", "http://192.168.1.10:8099/#pair=ABCD2345"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("domain: %v", got)
	}
	if got := Links(map[string]string{"TAILSCALE_HOST": "homelab.tail1.ts.net"}, "", "X"); len(got) != 2 || got[0] != "https://homelab.tail1.ts.net:8099/#pair=X" || !strings.Contains(got[1], ".local:8099/#pair=X") {
		t.Errorf("home mode: %v", got)
	}
}

func TestQR(t *testing.T) {
	text, err := QRText("https://homelab.tail1.ts.net:8099/#pair=ABCD2345")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	// A square of at least 21 modules plus the quiet zone, two rows to a line.
	if w := len([]rune(lines[0])); w < 21+2*quiet || len(lines) != (w+1)/2 {
		t.Errorf("%d lines of %d", len(lines), w)
	}
	u, err := QRDataURL("x")
	if err != nil || !strings.HasPrefix(u, "data:image/svg+xml;base64,") {
		t.Errorf("%q %v", u[:30], err)
	}
}

func TestEventsForPairedPhones(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "phones.json"))
	code, _ := store.NewPairing("Anna's iPhone", false, "")
	_, token, err := store.Pair(code, "")
	if err != nil {
		t.Fatal(err)
	}
	hub := &engine.Hub{}
	srv := httptest.NewServer((&Server{Store: store, Changes: hub, Files: fstest.MapFS{}}).Handler())
	defer srv.Close()
	get := func(token string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/events", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	if resp := get(""); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unpaired: %s", resp.Status)
	}
	resp := get(token)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("paired: %s", resp.Status)
	}
	for hub.Subscribers() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	hub.Publish(engine.Change{Apps: []string{"immich"}})
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
			if data != `{"apps":["immich"]}` {
				t.Errorf("change: %s", data)
			}
			return
		}
	}
	t.Fatal("no change streamed")
}

// N23: a phone removed on the computer stops getting Status changes on a
// stream it opened before, as its token "stops working at once".
func TestARemovedPhonesStreamEnds(t *testing.T) {
	defer func(d time.Duration) { streamRecheck = d }(streamRecheck)
	streamRecheck = 20 * time.Millisecond
	path := filepath.Join(t.TempDir(), "phones.json")
	store := NewStore(path)
	code, _ := store.NewPairing("Lost phone", false, "")
	_, token, err := store.Pair(code, "")
	if err != nil {
		t.Fatal(err)
	}
	hub := &engine.Hub{}
	srv := httptest.NewServer((&Server{Store: store, Changes: hub, Files: fstest.MapFS{}}).Handler())
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/events", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("paired: %s", resp.Status)
	}
	for hub.Subscribers() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	// homelab phone remove, from another process.
	if _, err := NewStore(path).Remove("Lost phone"); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(3 * time.Second); hub.Subscribers() > 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the removed phone still follows Status changes")
		}
	}
	hub.Publish(engine.Change{Apps: []string{"vaultwarden"}})
	rest, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(rest), "data:") {
		t.Errorf("a change reached the removed phone: %s", rest)
	}
}

// A phone paired over plain HTTP from the home network may only look, for
// good; one paired through https may be allowed changes.
func TestPairingOverTheHomeWiFiIsReadOnly(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "phones.json"))
	s := &Server{Store: store, Methods: map[string]Method{
		"AppAction": {Change: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) { return nil, nil, nil }},
	}}
	h := s.Handler()
	do := func(path, body, token string, hdr map[string]string) (int, map[string]any) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.RemoteAddr = "192.168.1.20:52000"
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out map[string]any
		_ = json.NewDecoder(w.Body).Decode(&out)
		return w.Code, out
	}

	code, _ := store.NewPairing("Anna's iPhone", true, "")
	if status, out := do("/api/pair", `{"code":"`+code+`"}`, "", nil); status != 200 || out["device"].(map[string]any)["canChange"] != false {
		t.Fatalf("plain pair: %d %v", status, out)
	}
	phone := store.Phones()[0]
	if !phone.Unencrypted || phone.CanChange {
		t.Fatalf("plain pair kept: %+v", phone)
	}
	if _, err := store.SetCanChange(phone.ID, true); !errors.Is(err, ErrUnencrypted) {
		t.Errorf("allowed changes to a phone paired without encryption: %v", err)
	}

	code, _ = store.NewPairing("Ben's iPhone", true, "")
	status, out := do("/api/pair", `{"code":"`+code+`"}`, "", map[string]string{"X-Forwarded-Proto": "https"})
	if status != 200 || out["device"].(map[string]any)["canChange"] != true {
		t.Fatalf("https pair: %d %v", status, out)
	}
	token := out["token"].(string)
	// Its token sent over plain HTTP from the home network makes no change.
	if status, _ := do("/api/call/AppAction", `["vikunja","restart"]`, token, nil); status != 403 {
		t.Errorf("a change over plain HTTP: %d", status)
	}
	if status, _ := do("/api/call/AppAction", `["vikunja","restart"]`, token, map[string]string{"X-Forwarded-Proto": "https"}); status != 200 {
		t.Errorf("a change over https: %d", status)
	}
}

// A Stream method answers in lines as they come: the result reaches the
// phone while the slow event is still being read.
func TestStreamMethod(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "phones.json"))
	slow := make(chan struct{})
	s := &Server{Store: store, Methods: map[string]Method{
		"StatusBoard": {Stream: func(_ context.Context, args []json.RawMessage, result func(any, error), event func(string, any)) {
			event("status:card", "quick")
			result(map[string]int{"apps": len(args)}, nil)
			<-slow
			event("status:card", "slow")
		}},
	}}
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	pairCode, _ := store.NewPairing("", false, "")
	_, token, err := store.Pair(pairCode, "Phone")
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", srv.URL+"/api/call/StatusBoard", strings.NewReader(`[1, ["watchdog"]]`))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Type") != "application/x-ndjson" {
		t.Fatalf("%q", resp.Header.Get("Content-Type"))
	}
	dec := json.NewDecoder(resp.Body)
	var lines []map[string]any
	for range 2 {
		var l map[string]any
		if err := dec.Decode(&l); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, l)
	}
	if lines[0]["event"] != "status:card" || lines[0]["data"] != "quick" || lines[1]["result"].(map[string]any)["apps"] != float64(2) {
		t.Fatalf("before the slow one: %v", lines)
	}
	close(slow)
	var last map[string]any
	if err := dec.Decode(&last); err != nil || last["data"] != "slow" {
		t.Fatalf("%v %v", last, err)
	}
}

// Finances reach only the phones allowed them, and only encrypted: a
// phone sees none until allowed, one allowed to look cannot save, a wall
// screen and a phone paired over the home Wi-Fi never see them, and a
// method learns which phone called it.
func TestFinancesOnPhones(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "phones.json"))
	var savedBy string
	s := &Server{Store: store, Methods: map[string]Method{
		"Finances": {Finances: FinancesView, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			d, _ := Caller(ctx)
			return map[string]string{"for": d.Name, "level": d.Finances}, nil, nil
		}},
		"SaveFinances": {Finances: FinancesEdit, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			d, _ := Caller(ctx)
			savedBy = d.Name
			return nil, nil, nil
		}},
		"FinancesWall": {Finances: FinancesCard, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			return map[string]string{"card": "yes"}, nil, nil
		}},
	}}
	h := s.Handler()
	do := func(path, body, token string, encrypted bool) (int, map[string]any) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.RemoteAddr = "192.168.1.20:52000"
		if encrypted {
			r.Header.Set("X-Forwarded-Proto", "https")
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out map[string]any
		_ = json.NewDecoder(w.Body).Decode(&out)
		return w.Code, out
	}
	pair := func(name string, finances string, kiosk, encrypted bool) (string, Me) {
		t.Helper()
		code, err := store.NewPairing(name, false, finances)
		if err != nil {
			t.Fatal(err)
		}
		status, out := do("/api/pair", `{"code":"`+code+`","kiosk":`+map[bool]string{true: "true", false: "false"}[kiosk]+`}`, "", encrypted)
		if status != 200 {
			t.Fatalf("pair %s: %d %v", name, status, out)
		}
		var me Me
		raw, _ := json.Marshal(out["device"])
		_ = json.Unmarshal(raw, &me)
		return out["token"].(string), me
	}

	if _, err := store.NewPairing("x", false, "sometimes"); err == nil {
		t.Error("a pairing with an unknown Finances level")
	}

	// Paired without Finances: none, whatever it asks.
	plain, me := pair("Ben's iPhone", "", false, true)
	if me.Finances != "" {
		t.Fatalf("finances without asking: %+v", me)
	}
	if status, out := do("/api/call/Finances", "[]", plain, true); status != 403 || !strings.Contains(out["error"].(string), "cannot see Finances") {
		t.Errorf("finances to a phone not allowed them: %d %v", status, out)
	}

	// Allowed to look: it reads them, encrypted only, and cannot save.
	looker, me := pair("Anna's iPhone", "VIEW", false, true)
	if me.Finances != FinancesView {
		t.Fatalf("view pairing: %+v", me)
	}
	if status, out := do("/api/call/Finances", "[]", looker, true); status != 200 || out["result"].(map[string]any)["for"] != "Anna's iPhone" {
		t.Errorf("finances to a phone allowed to look: %d %v", status, out)
	}
	if status, _ := do("/api/call/Finances", "[]", looker, false); status != 403 {
		t.Errorf("finances over plain HTTP: %d", status)
	}
	if status, out := do("/api/call/SaveFinances", "[{}]", looker, true); status != 403 || savedBy != "" || !strings.Contains(out["error"].(string), "not change them") {
		t.Errorf("a save from a phone allowed only to look: %d %v", status, out)
	}

	// Allowed to edit: it saves, and the method knows who saved.
	if d, err := store.SetFinances("anna's iphone", FinancesEdit); err != nil || d.Finances != FinancesEdit {
		t.Fatalf("set edit: %+v %v", d, err)
	}
	if status, out := do("/api/call/SaveFinances", "[{}]", looker, true); status != 200 || savedBy != "Anna's iPhone" {
		t.Errorf("a save from a phone allowed to edit: %d %v (by %q)", status, out, savedBy)
	}
	if status, out := do("/api/me", "", looker, true); status != 200 || out["finances"] != FinancesEdit {
		t.Errorf("me after edit: %d %v", status, out)
	}
	if d, _ := store.SetFinances("Anna's iPhone", "off"); d.Finances != "" {
		t.Errorf("off: %+v", d)
	}
	if status, _ := do("/api/call/Finances", "[]", looker, true); status != 403 {
		t.Errorf("finances after off: %d", status)
	}

	// A wall screen never shows them, whatever its code said.
	tv, me := pair("Hall TV", FinancesEdit, true, true)
	if me.Finances != "" {
		t.Errorf("a kiosk screen kept Finances: %+v", me)
	}
	if status, _ := do("/api/call/FinancesWall", "[]", tv, true); status != 403 {
		t.Errorf("the money card to a screen not allowed it: %d", status)
	}
	// Allowed the money card (Settings › Phones, afterwards): that card
	// only, and only encrypted.
	if d, err := store.SetFinances("Hall TV", FinancesCard); err != nil || d.Finances != FinancesCard {
		t.Fatalf("set card: %+v %v", d, err)
	}
	if status, out := do("/api/call/FinancesWall", "[]", tv, true); status != 200 || out["result"].(map[string]any)["card"] != "yes" {
		t.Errorf("the money card to a screen allowed it: %d %v", status, out)
	}
	if status, _ := do("/api/call/FinancesWall", "[]", tv, false); status != 403 {
		t.Errorf("the money card over plain HTTP: %d", status)
	}
	if status, out := do("/api/call/Finances", "[]", tv, true); status != 403 || !strings.Contains(out["error"].(string), "only the money card") {
		t.Errorf("the plan to a screen allowed only the card: %d %v", status, out)
	}
	if status, _ := do("/api/call/FinancesWall", "[]", plain, true); status != 403 {
		t.Errorf("the money card to a phone not allowed Finances: %d", status)
	}
	if d, err := store.SetFinances("Anna's iPhone", FinancesView); err != nil || d.Finances != FinancesView {
		t.Fatalf("view again: %v", err)
	}
	if status, _ := do("/api/call/FinancesWall", "[]", looker, true); status != 200 {
		t.Errorf("the money card to a phone that sees Finances: %d", status)
	}
	_, _ = store.SetFinances("Anna's iPhone", "off")
	// Nor a phone paired over the home Wi-Fi, now or later.
	_, me = pair("Guest phone", FinancesView, false, false)
	if me.Finances != "" {
		t.Errorf("a phone paired without encryption kept Finances: %+v", me)
	}
	if _, err := store.SetFinances("Guest phone", FinancesView); !errors.Is(err, ErrNoFinances) {
		t.Errorf("finances allowed to a phone paired without encryption: %v", err)
	}
	if _, err := store.SetFinances("nobody", FinancesView); err == nil {
		t.Error("finances for an unknown phone")
	}
	if _, err := store.SetFinances("Ben's iPhone", "all of it"); err == nil {
		t.Error("an unknown Finances level")
	}
	for _, p := range store.Phones() {
		if p.Name == "Anna's iPhone" && p.Finances != "" {
			t.Errorf("phones list: %+v", p)
		}
	}
}

// A phone that may change Finances sends the whole plan, with the
// household's own logos (Finances keeps each up to 64 KB): three are
// taken. Past MaxCall the phone is told so, not that its arguments are
// not a JSON array.
func TestALargeSaveFromAPhone(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "phones.json"))
	var got int
	s := &Server{Store: store, Methods: map[string]Method{
		"SaveFinances": {Finances: FinancesEdit, Call: func(_ context.Context, args []json.RawMessage) (any, []string, error) {
			got = len(args[0])
			return nil, nil, nil
		}},
	}}
	h := s.Handler()
	code, err := store.NewPairing("Anna's iPhone", false, FinancesEdit)
	if err != nil {
		t.Fatal(err)
	}
	post := func(path, body, token string) (int, map[string]any) {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.RemoteAddr = "100.64.0.7:52000"
		r.Header.Set("X-Forwarded-Proto", "https")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out map[string]any
		_ = json.NewDecoder(w.Body).Decode(&out)
		return w.Code, out
	}
	status, out := post("/api/pair", `{"code":"`+code+`"}`, "")
	if status != 200 {
		t.Fatalf("pair: %d %v", status, out)
	}
	token := out["token"].(string)

	logo := "data:image/webp;base64," + strings.Repeat("A", 60000)
	plan := `[{"accounts":[],"logos":{"chase":"` + logo + `","name:hoa":"` + logo + `","amex":"` + logo + `"}}]`
	if status, out := post("/api/call/SaveFinances", plan, token); status != 200 || got < 180000 {
		t.Fatalf("a plan with three of its own logos (%d bytes): %d %v", len(plan), status, out)
	}
	huge := `[{"logos":{"x":"` + strings.Repeat("A", MaxCall) + `"}}]`
	if status, out := post("/api/call/SaveFinances", huge, token); status != http.StatusRequestEntityTooLarge || !strings.Contains(fmt.Sprint(out["error"]), "too large") {
		t.Errorf("past MaxCall: %d %v", status, out)
	}
}

// X-Forwarded-Proto can be sent by anyone, so it must never be what keeps
// a copied token from changing things or reading Finances. A phone paired
// over plain HTTP from the home network has a token someone on the Wi-Fi
// could copy: with the header forged, that token still makes no change and
// gets no Finances, because the phone itself was made look-only, without
// Finances, when it paired.
func TestAForgedHTTPSHeaderGivesACopiedTokenNothingMore(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "phones.json"))
	ok := func(context.Context, []json.RawMessage) (any, []string, error) { return "done", nil, nil }
	s := &Server{Store: store, Methods: map[string]Method{
		"AppAction":    {Change: true, Call: ok},
		"Finances":     {Finances: FinancesView, Call: ok},
		"SaveFinances": {Finances: FinancesEdit, Call: ok},
		"Status":       {Call: ok},
	}}
	h := s.Handler()
	do := func(path, body, token string, forged bool) int {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		r.RemoteAddr = "192.168.1.20:52000" // the home Wi-Fi, plain HTTP
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if forged {
			r.Header.Set("X-Forwarded-Proto", "https")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out map[string]any
		_ = json.NewDecoder(w.Body).Decode(&out)
		if path == "/api/pair" && w.Code == 200 {
			pairedToken = out["token"].(string)
		}
		return w.Code
	}
	// Paired over plain HTTP, though the owner asked for changes and Finances.
	code, err := store.NewPairing("Anna's iPhone", true, FinancesEdit)
	if err != nil {
		t.Fatal(err)
	}
	if status := do("/api/pair", `{"code":"`+code+`"}`, "", false); status != 200 {
		t.Fatalf("pair: %d", status)
	}
	copied := pairedToken
	if status := do("/api/call/Status", "[]", copied, true); status != 200 {
		t.Fatalf("it may still look: %d", status)
	}
	for _, m := range []string{"AppAction", "Finances", "SaveFinances"} {
		if status := do("/api/call/"+m, "[]", copied, true); status != http.StatusForbidden {
			t.Errorf("%s with a copied token and a forged header: %d, want 403", m, status)
		}
	}
	// Nor can it be given them later.
	id := store.Phones()[0].ID
	if _, err := store.SetCanChange(id, true); !errors.Is(err, ErrUnencrypted) {
		t.Errorf("changes given to a phone paired over plain HTTP: %v", err)
	}
	if _, err := store.SetFinances(id, FinancesView); !errors.Is(err, ErrNoFinances) {
		t.Errorf("Finances given to a phone paired over plain HTTP: %v", err)
	}
}

// pairedToken is the token the last successful pairing in a test gave.
var pairedToken string

// Finances' calendar feed: by its key, over an encrypted connection only,
// never kept, never through Cloudflare; with no feed, nothing there.
func TestCalendarFeed(t *testing.T) {
	get := func(s *Server, addr, query string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/finances.ics"+query, nil)
		r.RemoteAddr = addr
		for i := 0; i+1 < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	s := &Server{Store: NewStore(t.TempDir() + "/phones.json"), Calendar: func(key string) ([]byte, bool) {
		return []byte("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"), key == "right"
	}}
	if w := get(s, "100.101.102.103:5000", "?key=right"); w.Code != 200 || w.Header().Get("Content-Type") != "text/calendar; charset=utf-8" || w.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(w.Body.String(), "BEGIN:VCALENDAR") {
		t.Errorf("over the tailnet: %d %v %q", w.Code, w.Header(), w.Body)
	}
	if w := get(s, "100.101.102.103:5000", "?key=wrong"); w.Code != 404 {
		t.Errorf("a wrong key: %d", w.Code)
	}
	if w := get(s, "192.168.1.20:5000", "?key=right"); w.Code != 403 || !strings.Contains(w.Body.String(), "Tailscale (https) link") {
		t.Errorf("over the home Wi-Fi: %d %q", w.Code, w.Body)
	}
	if w := get(s, "192.168.1.20:5000", "?key=right", "X-Forwarded-Proto", "https"); w.Code != 200 {
		t.Errorf("through the proxy's https: %d", w.Code)
	}
	if w := get(s, "100.101.102.103:5000", "?key=right", "Cf-Ray", "8a1"); w.Code != 403 {
		t.Errorf("through Cloudflare: %d", w.Code)
	}
	s.Calendar = nil
	if w := get(s, "127.0.0.1:5000", "?key=right"); w.Code != 404 || strings.Contains(w.Body.String(), "VCALENDAR") {
		t.Errorf("no feed: %d %q", w.Code, w.Body)
	}
}

// What Apple Pay paid, sent by an iPhone's Shortcut: by its key in a header,
// over an encrypted connection only, never through Cloudflare, no longer
// than a purchase.
func TestAddSpend(t *testing.T) {
	var took []string
	s := &Server{Store: NewStore(t.TempDir() + "/phones.json"), AddSpend: func(key string, body []byte) (string, error) {
		if key != "right" {
			return "", errors.New("not this homelab's")
		}
		took = append(took, string(body))
		return "Added: Cafe, 4.50", nil
	}}
	post := func(addr, key, body string, header ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/finances/add", strings.NewReader(body))
		r.RemoteAddr = addr
		r.Header.Set("Authorization", key)
		for i := 0; i+1 < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w
	}
	const tailnet = "100.101.102.103:5000"
	if w := post(tailnet, "right", `{"shop":"Cafe"}`); w.Code != 200 || w.Body.String() != "Added: Cafe, 4.50\n" || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("over the tailnet: %d %q", w.Code, w.Body)
	}
	if w := post(tailnet, "Bearer right", "{}"); w.Code != 200 {
		t.Errorf("as a bearer: %d", w.Code)
	}
	if len(took) != 2 || took[0] != `{"shop":"Cafe"}` {
		t.Fatalf("took %q", took)
	}
	for what, w := range map[string]*httptest.ResponseRecorder{
		"a wrong key":         post(tailnet, "wrong", "{}"),
		"over the home Wi-Fi": post("192.168.1.20:5000", "right", "{}"),
		"through Cloudflare":  post(tailnet, "right", "{}", "Cf-Ray", "8a1"),
		"far too much":        post(tailnet, "right", strings.Repeat("x", 5000)),
	} {
		if w.Code < 400 {
			t.Errorf("%s: %d %q", what, w.Code, w.Body)
		}
	}
	if len(took) != 2 {
		t.Errorf("took %q", took[2:])
	}
	s.AddSpend = nil
	if w := post(tailnet, "right", "{}"); w.Code != 404 {
		t.Errorf("not taken here: %d", w.Code)
	}
}

// The companion's https address: the domain's, else the tailnet's, else none.
func TestSecureBase(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"HOMELAB_DOMAIN": "example.com", "TAILSCALE_HOST": "homelab.tail1.ts.net"}, "https://homelab.example.com"},
		{map[string]string{"TAILSCALE_HOST": "homelab.tail1.ts.net"}, "https://homelab.tail1.ts.net:8099"},
		{map[string]string{}, ""},
	} {
		if got := SecureBase(c.env); got != c.want {
			t.Errorf("%v: %q, want %q", c.env, got, c.want)
		}
	}
}

// N25: with the proxy's key set, "this came over https" is believed only
// from the companion's own proxy host, which carries the key; a device on
// the Wi-Fi sending X-Forwarded-Proto itself, or a wrong key, is plain
// HTTP, and the proxy's own word for plain HTTP is believed too. With no
// key yet, a homelab whose domain was set up before is as it was.
func TestTheProxysWordNeedsItsKey(t *testing.T) {
	key := "k3yk3yk3y"
	req := func(addr string, hdr ...string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/pair", nil)
		r.RemoteAddr = addr
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		return r
	}
	s := &Server{ProxyKey: func() string { return key }}
	for _, c := range []struct {
		name string
		r    *http.Request
		want bool
	}{
		{"the Wi-Fi saying https itself", req("192.168.1.20:5000", "X-Forwarded-Proto", "https"), false},
		{"the Wi-Fi with a wrong key", req("192.168.1.20:5000", "X-Forwarded-Proto", "https", ProxyHeader, "guess"), false},
		{"the proxy, over https", req("172.18.0.1:5000", "X-Forwarded-Proto", "https", ProxyHeader, key), true},
		{"the proxy, over plain HTTP, from loopback", req("127.0.0.1:5000", "X-Forwarded-Proto", "http", ProxyHeader, key), false},
		{"Tailscale Serve on this machine", req("127.0.0.1:5000"), true},
		{"the tailnet", req("100.101.102.103:5000"), true},
		{"the Wi-Fi, plain", req("192.168.1.20:5000"), false},
	} {
		if got := s.encrypted(c.r); got != c.want {
			t.Errorf("%s: encrypted %v, want %v", c.name, got, c.want)
		}
	}
	old := &Server{}
	if !old.encrypted(req("172.18.0.1:5000", "X-Forwarded-Proto", "https")) {
		t.Error("with no key yet, the proxy's https is no longer believed: a domain set up before would lose its phones' changes")
	}
}

// The web page answers anywhere on the tailnet (the owner, Dec 3, by pop-up: everything, away too; it was home only
// since Nov 26, and a device at home that Tailscale reached through a relay was taken for away): straight, through
// Tailscale Serve's https, or through the proxy. The home Wi-Fi and this machine get in as before; the internet and
// Cloudflare's headers never do.
func TestTheTailnetGetsInFromAnywhere(t *testing.T) {
	s := &Server{Store: NewStore(filepath.Join(t.TempDir(), "phones.json")), Files: fstest.MapFS{
		"index.html": {Data: []byte(`<html lang="en"><head></head><body><script src="app.js"></script></body></html>`)},
		"app.js":     {Data: []byte("//")},
	}, Methods: map[string]Method{}}
	h := s.Handler()
	for _, c := range []struct {
		what, from, forwarded, cf string
		want                      int
	}{
		{"on the tailnet, away", "100.64.0.8:5000", "", "", 200},
		{"on the tailnet, IPv6", "[fd7a:115c:a1e0::7]:5000", "", "", 200},
		{"away, through Tailscale Serve's https", "127.0.0.1:5000", "100.64.0.8", "", 200},
		{"away, through the proxy", "172.18.0.5:5000", "100.64.0.8", "", 200},
		{"the home Wi-Fi", "192.168.1.9:5000", "", "", 200},
		{"this machine", "127.0.0.1:5000", "", "", 200},
		{"the internet", "203.0.113.9:5000", "", "", 403},
		{"through Cloudflare", "100.64.0.8:5000", "", "203.0.113.9", 403},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = c.from
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if c.cf != "" {
			r.Header.Set("Cf-Connecting-Ip", c.cf)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: %d, want %d", c.what, w.Code, c.want)
		}
	}
}

// DEV-05: the way in through Cloudflare is gone. A request carrying Cloudflare's headers is refused like any outsider,
// at the old /api/tunnel and everywhere else, even from an address that is otherwise at home.
func TestNothingThroughCloudflare(t *testing.T) {
	s := &Server{Store: NewStore(filepath.Join(t.TempDir(), "phones.json"))}
	h := s.Handler()
	for _, path := range []string{"/api/tunnel", "/api/me", "/api/hello", "/"} {
		for _, header := range []string{"Cf-Ray", "Cf-Connecting-Ip"} {
			r := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
			r.RemoteAddr = "127.0.0.1:50000" // cloudflared on this machine
			r.Header.Set(header, "203.0.113.7")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden {
				t.Errorf("%s with %s: %d, want 403", path, header, w.Code)
			}
		}
	}
	// Pairing hands out no key or address for away from home.
	code, err := s.Store.NewPairing("Phone", false, "")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/pair", strings.NewReader(`{"code":"`+code+`","name":"Phone","key":"AAAA"}`))
	r.RemoteAddr = "100.64.0.9:50000" // the tailnet
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "tunnelKey") || strings.Contains(w.Body.String(), `"away"`) {
		t.Fatalf("pairing: %d %s", w.Code, w.Body.String())
	}
}
