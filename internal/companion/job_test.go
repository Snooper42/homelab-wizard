package companion

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// jobServer is a companion with the given changes, and the tokens of two devices that may make them.
func jobServer(t *testing.T, methods map[string]Method) (*httptest.Server, string, string) {
	srv, _, a, b := jobStore(t, methods)
	return srv, a, b
}

func jobStore(t *testing.T, methods map[string]Method) (*httptest.Server, *Store, string, string) {
	t.Helper()
	beat, change := jobBeat, changeWait
	jobBeat, changeWait = 20*time.Millisecond, 60*time.Millisecond
	store := NewStore(filepath.Join(t.TempDir(), "phones.json"))
	srv := httptest.NewServer((&Server{Store: store, Methods: methods}).Handler())
	t.Cleanup(func() { srv.Close(); jobBeat, changeWait = beat, change })
	pair := func(name string) string {
		code, _ := store.NewPairing("", false, "")
		d, token, err := store.Pair(code, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.SetCanChange(d.ID, true); err != nil {
			t.Fatal(err)
		}
		return token
	}
	return srv, store, pair("iPad"), pair("Phone")
}

const aJob = "0123456789abcdef0123456789abcdef"

func ask(ctx context.Context, t *testing.T, srv *httptest.Server, method, path, token, job string) *http.Response {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, method, srv.URL+path, strings.NewReader(`["backup"]`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Forwarded-Proto", "https")
	if job != "" {
		req.Header.Set(JobHeader, job)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// A backup asked for from an iPad: each step comes as it is made and the line is kept open with nothing to say; the
// iPad going away doesn't stop it, and it picks the rest up from where it was, once, under its own ID (ISSUE-0137).
func TestAChangeRunsOnAndIsPickedUpAgain(t *testing.T) {
	first, second := make(chan struct{}), make(chan struct{})
	var runs atomic.Int32
	stopped := make(chan error, 1)
	srv, ipad, phone := jobServer(t, map[string]Method{"Homelab": {Change: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
		runs.Add(1)
		say := Live(ctx)
		say("cli:step", map[string]any{"n": 1, "total": 20})
		<-first
		say("cli:step", map[string]any{"n": 2, "total": 20})
		<-second
		stopped <- ctx.Err()
		return nil, []string{"done"}, nil
	}}})
	ctx, leave := context.WithCancel(context.Background())
	resp := ask(ctx, t, srv, "POST", "/api/call/Homelab", ipad, aJob)
	if resp.Header.Get(JobHeader) != "kept" || resp.Header.Get("X-Accel-Buffering") != "no" || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/x-ndjson") {
		t.Fatalf("not an answer to follow: %v", resp.Header)
	}
	in := bufio.NewReader(resp.Body)
	if l, _ := in.ReadString('\n'); !strings.Contains(l, `"n":1`) {
		t.Fatalf("the first step: %q", l)
	}
	if l, err := in.ReadString('\n'); l != "\n" || err != nil {
		t.Fatalf("nothing kept the line open: %q %v", l, err)
	}
	leave() // the iPad sleeps
	time.Sleep(50 * time.Millisecond)
	close(first)
	time.Sleep(50 * time.Millisecond)
	if r := ask(context.Background(), t, srv, "GET", "/api/job/"+aJob+"?from=1", phone, ""); r.StatusCode != http.StatusNotFound {
		t.Fatalf("another device's job: %d", r.StatusCode)
	}
	if r := ask(context.Background(), t, srv, "GET", "/api/job/ffffffffffffffffffffffffffffffff", ipad, ""); r.StatusCode != http.StatusNotFound {
		t.Fatalf("a job nobody began: %d", r.StatusCode)
	}
	again := ask(context.Background(), t, srv, "GET", "/api/job/"+aJob+"?from=1", ipad, "")
	twice := ask(context.Background(), t, srv, "POST", "/api/call/Homelab", ipad, aJob) // sent again by a nervous proxy
	close(second)
	rest, _ := io.ReadAll(again.Body)
	got := strings.Fields(strings.ReplaceAll(string(rest), "\n\n", "\n"))
	if len(got) != 3 || !strings.Contains(got[0], `"n":2`) || !strings.Contains(got[1], `"data":"done"`) || got[2] != `{"result":null}` {
		t.Fatalf("the rest: %q", got)
	}
	whole, _ := io.ReadAll(twice.Body)
	if n := strings.Count(string(whole), "cli:step"); n != 2 || runs.Load() != 1 {
		t.Fatalf("asked again under the same ID: %d steps, ran %d times", n, runs.Load())
	}
	if err := <-stopped; err != nil {
		t.Fatalf("the backup was stopped with the iPad: %v", err)
	}
	// Ended, it is still there for a while.
	late, _ := io.ReadAll(ask(context.Background(), t, srv, "GET", "/api/job/"+aJob+"?from=3", ipad, "").Body)
	if strings.TrimSpace(string(late)) != `{"result":null}` {
		t.Fatalf("after its end: %q", late)
	}
}

// A change that ends soon and says nothing answers as it always did, its status and its log with it, and whoever can't
// read lines gets that however long it takes; neither is cut off with the device. One that breaks down says so, and the
// companion goes on.
func TestAQuickChangeAnswersAtOnce(t *testing.T) {
	srv, ipad, _ := jobServer(t, map[string]Method{
		"Quick": {Change: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) {
			return nil, []string{"said"}, errors.New("no such app")
		}},
		"Slow": {Change: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
			if Live(ctx) != nil {
				Live(ctx)("cli:log", "live")
			}
			time.Sleep(150 * time.Millisecond)
			return "slow", []string{"said"}, ctx.Err()
		}},
		"Broken": {Change: true, Call: func(context.Context, []json.RawMessage) (any, []string, error) { panic("a nil map") }},
	})
	read := func(name, job string) (int, string, string) {
		r := ask(context.Background(), t, srv, "POST", "/api/call/"+name, ipad, job)
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, r.Header.Get("Content-Type"), strings.TrimSpace(string(b))
	}
	if code, kind, body := read("Quick", aJob); code != 500 || kind != "application/json" || body != `{"error":"no such app","log":["said"]}` {
		t.Errorf("quick: %d %s %s", code, kind, body)
	}
	if code, kind, body := read("Slow", ""); code != 200 || kind != "application/json" || body != `{"log":["said"],"result":"slow"}` {
		t.Errorf("slow, for one who reads no lines: %d %s %s", code, kind, body)
	}
	if code, _, body := read("Broken", "00000000000000000000000000000001"); code != 500 || !strings.Contains(body, "it stopped by itself") {
		t.Errorf("broken: %d %s", code, body)
	}
	if code, _, _ := read("Quick", "00000000000000000000000000000002"); code != 500 {
		t.Errorf("after one broke down: %d", code)
	}
}

// A read ends with the page that asked for it, and is never kept.
func TestAReadIsNotKept(t *testing.T) {
	began, ended := make(chan struct{}), make(chan struct{})
	srv, ipad, _ := jobServer(t, map[string]Method{"Backups": {Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
		close(began)
		<-ctx.Done()
		close(ended)
		return nil, nil, ctx.Err()
	}}})
	ctx, leave := context.WithCancel(context.Background())
	go func() { <-began; leave() }()
	req, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+"/api/call/Backups", nil)
	req.Header.Set("Authorization", "Bearer "+ipad)
	req.Header.Set(JobHeader, aJob)
	if r, err := http.DefaultClient.Do(req); err == nil {
		r.Body.Close()
		t.Fatal("answered")
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the read went on for nobody")
	}
	if r := ask(context.Background(), t, srv, "GET", "/api/job/"+aJob, ipad, ""); r.StatusCode != http.StatusNotFound {
		t.Fatalf("a read was kept: %d", r.StatusCode)
	}
}

// A job with a great deal to say keeps its last lines, and a page further behind goes on from the first one kept.
func TestALongJobKeepsItsLastLines(t *testing.T) {
	j := &job{news: make(chan struct{})}
	long := strings.Repeat("x", 1<<20)
	for range 12 {
		j.event("cli:log", long)
	}
	j.end("ok", nil, nil)
	if j.weight > jobWeight || j.gone == 0 {
		t.Fatalf("kept %d bytes, %d gone", j.weight, j.gone)
	}
	w := httptest.NewRecorder()
	j.stream(w, httptest.NewRequest("GET", "/", nil), 0, func() bool { return true })
	lines := strings.Split(strings.TrimSpace(w.Body.String()), "\n")
	if len(lines) != 13-j.gone || lines[len(lines)-1] != `{"result":"ok"}` {
		t.Fatalf("%d lines, %d gone", len(lines), j.gone)
	}
}

// A device removed on the computer while it follows a job hears no more of it, and can't ask for it again.
func TestARemovedDeviceIsCutOffFromItsJob(t *testing.T) {
	end := make(chan struct{})
	defer close(end)
	srv, store, ipad, _ := jobStore(t, map[string]Method{"Homelab": {Change: true, Call: func(ctx context.Context, _ []json.RawMessage) (any, []string, error) {
		Live(ctx)("cli:log", "copying")
		<-end
		return nil, nil, nil
	}}})
	resp := ask(context.Background(), t, srv, "POST", "/api/call/Homelab", ipad, aJob)
	for _, d := range store.Devices() {
		if d.Name == "iPad" {
			if _, err := store.Remove(d.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	cut := make(chan string, 1)
	go func() { b, _ := io.ReadAll(resp.Body); cut <- string(b) }()
	select {
	case got := <-cut:
		if strings.Contains(got, "result") {
			t.Fatalf("it was told the end: %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a removed iPad still follows the backup")
	}
	if r := ask(context.Background(), t, srv, "GET", "/api/job/"+aJob, ipad, ""); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a removed iPad asked again: %d", r.StatusCode)
	}
}
