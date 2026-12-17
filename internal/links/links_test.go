package links

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// fakeDecypharr answers /api/repair/status and /api/torrents?state= as
// Decypharr v2.7 does, with the Bearer token.
func fakeDecypharr(t *testing.T, token string, repair map[string]any, torrents map[string]int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "Authentication required", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/repair/status":
			json.NewEncoder(w).Encode(repair)
		case "/api/torrents":
			json.NewEncoder(w).Encode(map[string]any{"torrents": []any{}, "total": torrents[r.URL.Query().Get("state")], "page": 1, "limit": 1})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestReadCountsTheLinks(t *testing.T) {
	done := time.Date(2026, 12, 13, 5, 41, 0, 0, time.UTC)
	next := time.Date(2026, 12, 20, 5, 0, 0, 0, time.UTC)
	url := fakeDecypharr(t, "tok", map[string]any{
		"enabled":       true,
		"next_run_at":   next,
		"last_run":      map[string]any{"completed_at": done, "status": "completed"},
		"health_counts": map[string]int{"healthy": 1104, "broken": 3, "repairing": 2, "unknown": 5, "stale": 1},
	}, map[string]int{"downloading": 4, "error": 0})
	st := Read(context.Background(), nil, url, "tok")
	if !st.Reached || st.Problem != "" || st.Playing != 1104 || st.Broken != 3 || st.Refetching != 2 || st.Unchecked != 6 || st.Fetching != 4 || st.Failed != 0 {
		t.Fatalf("%+v", st)
	}
	if !st.CheckOn || st.CheckedAt == nil || !st.CheckedAt.Equal(done) || st.NextCheck == nil || !st.NextCheck.Equal(next) {
		t.Fatalf("check times: %+v", st)
	}
	if st.Words != "3 broken" || !st.Warn {
		t.Fatalf("words %q warn %v", st.Words, st.Warn)
	}
}

// A Decypharr that isn't there, or turns the token down, or with no token
// in .env, is a state in words, never an error.
func TestReadSaysWhyItCouldNotAsk(t *testing.T) {
	url := fakeDecypharr(t, "tok", map[string]any{}, nil)
	for _, tc := range []struct{ url, token, problem, words string }{
		{url, "", ErrNoToken.Error(), "No sign-in token"},
		{url, "wrong", "Decypharr turned down the sign-in token in Sign-in details", "Not answering"},
		{"http://127.0.0.1:1", "tok", "Decypharr isn't answering", "Not answering"},
	} {
		st := Read(context.Background(), &http.Client{Timeout: time.Second}, tc.url, tc.token)
		if st.Reached || st.Problem != tc.problem || st.Words != tc.words || !st.Warn {
			t.Errorf("token %q at %s: %+v", tc.token, tc.url, st)
		}
	}
}

func TestWords(t *testing.T) {
	for _, tc := range []struct {
		st    Status
		words string
		warn  bool
	}{
		{Status{Reached: true, CheckOn: true, Playing: 10}, "Playing", false},
		{Status{Reached: true, CheckOn: true}, "No links yet", false},
		{Status{Reached: true, CheckOn: true, Playing: 10, Broken: 1}, "1 broken", true},
		{Status{Reached: true, CheckOn: true, Playing: 10, Failed: 2}, "2 failed", true},
		{Status{Reached: true, CheckOn: false, Playing: 10}, "Not checked", true},
		{Status{Reached: true, CheckOn: true, Playing: 10, Refetching: 1}, "1 fetching again", false},
		{Status{Reached: true, CheckOn: true, Playing: 10, Fetching: 1}, "1 on its way", false},
		{Status{Reached: true, CheckOn: true, Playing: 10, Fetching: 3}, "3 on their way", false},
		{Status{Reached: true, CheckOn: true, Unchecked: 4}, "Playing", false},
		// What's wrong comes before what's moving.
		{Status{Reached: true, CheckOn: true, Broken: 2, Fetching: 3}, "2 broken", true},
	} {
		if w, warn := Words(tc.st); w != tc.words || warn != tc.warn {
			t.Errorf("%+v: %q %v, want %q %v", tc.st, w, warn, tc.words, tc.warn)
		}
	}
}
