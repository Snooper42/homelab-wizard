package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A new Pocket ID opens where its first account is made; once one is, it
// opens as ever and isn't asked again. One that can't say, isn't running or
// has no key opens as ever too.
func TestFirstPage(t *testing.T) {
	users, asked := `{"data":[{"id":"00000000-0000-0000-0000-000000000000","username":"static-api-user","isAdmin":true}]}`, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.Header.Get("X-API-Key") != "key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, users)
	}))
	defer srv.Close()
	ctx, env := context.Background(), map[string]string{"POCKET_ID_API_KEY": "key"}
	pid := AppStatus{ID: "pocket-id", State: "running", URL: srv.URL}
	if got := firstPage(ctx, pid, env); got != "/setup" {
		t.Fatalf("nobody has an account, and it opens at %q", got)
	}
	if got := firstPage(ctx, pid, map[string]string{"POCKET_ID_API_KEY": "wrong"}); got != "" {
		t.Errorf("a refused key opens it at %q", got)
	}
	before := asked
	stopped, other := pid, pid
	stopped.State, other.ID = "stopped", "karakeep"
	for _, s := range []AppStatus{stopped, other, {ID: "pocket-id", State: "running"}} {
		if got := firstPage(ctx, s, env); got != "" {
			t.Errorf("%+v opens at %q", s, got)
		}
	}
	if got := firstPage(ctx, pid, nil); got != "" || asked != before {
		t.Errorf("with no key: %q, asked %d time(s)", got, asked-before)
	}
	users = `{"data":[{"id":"u-1","username":"sam","isAdmin":true}]}`
	for range 2 {
		if got := firstPage(ctx, pid, env); got != "" {
			t.Errorf("sam has an account, and it opens at %q", got)
		}
	}
	if asked != before+1 {
		t.Errorf("asked %d times after an account was seen, not once", asked-before)
	}
}
