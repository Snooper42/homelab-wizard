package api

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			http.Redirect(w, r, "/sso", http.StatusFound)
		case "/broken":
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	l, _ := net.Listen("tcp", "127.0.0.1:0") // a port nothing answers on
	closed := "http://" + l.Addr().String() + "/"
	l.Close()

	got := Answers(context.Background(), []string{srv.URL + "/", srv.URL + "/login", srv.URL + "/broken", closed})
	if len(got) != 2 || got[srv.URL+"/broken"] != "HTTP 502" || got[closed] != "nothing answers on its port" {
		t.Errorf("answers: %q", got)
	}
}

func TestProbeLeavesOutWhatCannotAnswerYet(t *testing.T) {
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	asked := map[string]bool{}
	old := Answers
	Answers = func(_ context.Context, urls []string) map[string]string {
		for _, u := range urls {
			asked[u] = true
		}
		return map[string]string{"http://localhost:1/": "HTTP 502"}
	}
	defer func() { Answers = old }()
	long := now.Add(-time.Hour).Format(time.RFC3339)
	apps := []AppStatus{
		{ID: "down", State: "running", URL: "http://localhost:1/", Since: long},
		{ID: "fine", State: "running", URL: "http://localhost:2/", Since: long},
		{ID: "new", State: "running", URL: "http://localhost:3/", Since: now.Add(-time.Minute).Format(time.RFC3339)},
		{ID: "booting", State: "running", Health: "starting", URL: "http://localhost:4/", Since: long},
		{ID: "native", State: "running", Health: "native", URL: "http://localhost:5/"},
		{ID: "stopped", State: "stopped", URL: "http://localhost:6/"},
		{ID: "helper", State: "running", Since: long},
	}
	probe(context.Background(), apps, now)
	if apps[0].NotAnswering != "HTTP 502" || apps[1].NotAnswering != "" {
		t.Errorf("results: %+v", apps[:2])
	}
	if len(asked) != 2 || !asked["http://localhost:1/"] || !asked["http://localhost:2/"] {
		t.Errorf("asked %v: only running apps with an address, past their first 90 seconds", asked)
	}
}

func TestRememberedAsksNothing(t *testing.T) {
	now := time.Now()
	long := now.Add(-time.Hour).Format(time.RFC3339)
	answerCache.put("http://localhost:7/", "HTTP 503")
	answerCache.put("http://localhost:8/", "")
	apps := []AppStatus{
		{ID: "kept-down", State: "running", URL: "http://localhost:7/", Since: long},
		{ID: "kept-fine", State: "running", URL: "http://localhost:8/", Since: long},
	}
	if pending := remembered(apps, now); pending || apps[0].NotAnswering != "HTTP 503" || apps[1].NotAnswering != "" {
		t.Errorf("all kept: pending %v, %+v", pending, apps)
	}
	apps = append(apps, AppStatus{ID: "unknown", State: "running", URL: "http://localhost:9/", Since: long})
	if !remembered(apps, now) {
		t.Error("an app not asked yet is still to be asked")
	}
}

// The answers kept are each page's last for answerTTL; one past it goes as
// the next is kept, so pages no longer asked (a port changed, an app
// removed) are not kept for as long as the agent runs.
func TestAnswersForgetOldPages(t *testing.T) {
	a := &answers{seen: map[string]answer{}}
	for i := range 50 {
		a.seen[fmt.Sprintf("http://localhost:%d", 8000+i)] = answer{"", time.Now().Add(-time.Hour)}
	}
	a.put("http://localhost:9293", "")
	if len(a.seen) != 1 {
		t.Errorf("%d answers kept, want only the fresh one", len(a.seen))
	}
	if _, ok := a.get("http://localhost:9293"); !ok {
		t.Error("the fresh answer was not kept")
	}
}

// A page remembered beside one still to be asked: both land in the answers. The remembered one's is written while the
// other's lookup runs, so both writes take the lock (the race detector failed this, and a map written from two
// goroutines at once stops the whole program: Status, fix, up and the nightly backup all ask).
func TestAnswersRememberedBesideAsked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	asked, kept := srv.URL+"/asked", srv.URL+"/kept"
	answerCache.put(kept, "HTTP 503")
	got := Answers(context.Background(), []string{asked, kept})
	if len(got) != 2 || got[asked] != "HTTP 502" || got[kept] != "HTTP 503" {
		t.Errorf("answers: %q", got)
	}
}
