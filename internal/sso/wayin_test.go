package sso

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// With no passkey, Pocket ID's sign-in page only goes round (the owner, Dec
// 23). The way in is its first page while nobody has an account, though its API
// key has one, and a one-time link for the person after that.
func TestWayIn(t *testing.T) {
	mail := "anna@example.test"
	key := User{ID: keyUser, Username: "static-api-user", IsAdmin: true}
	sam := User{ID: "u-1", Username: "sam", IsAdmin: true}
	anna := User{ID: "u-2", Username: "anna", Email: &mail}
	off := User{ID: "u-3", Username: "old", IsAdmin: true, Disabled: true}
	lee := User{ID: "u-4", Username: "lee", IsAdmin: true}
	for _, c := range []struct {
		name  string
		users []User
		ask   string
		link  string
		who   string
		wrong string
	}{
		{"nobody yet, only the key's own", []User{key}, "", "https://id.example.test/setup", "", ""},
		{"nobody yet, whoever is asked for", []User{key}, "sam", "https://id.example.test/setup", "", ""},
		{"its one admin", []User{key, sam, anna, off}, "", "https://id.example.test/lc/for-u-1", "sam", ""},
		{"someone by name", []User{key, sam, anna}, "Anna", "https://id.example.test/lc/for-u-2", "anna", ""},
		{"someone by email", []User{key, sam, anna}, mail, "https://id.example.test/lc/for-u-2", "anna", ""},
		{"two admins", []User{key, sam, lee}, "", "", "", "say who: sam, lee"},
		{"no such person", []User{key, sam}, "max", "", "", "no one in Pocket ID is called max (there: sam)"},
		{"a sign-in turned off gets no link", []User{key, sam, off}, "old", "", "", "no one in Pocket ID is called old"},
	} {
		t.Run(c.name, func(t *testing.T) {
			links := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && r.URL.Path == "/api/users" {
					_ = json.NewEncoder(w).Encode(map[string]any{"data": c.users, "pagination": map[string]int{"totalItems": len(c.users)}})
					return
				}
				id, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/api/users/"), "/one-time-access-token")
				body, _ := io.ReadAll(r.Body)
				if !ok || r.Method != http.MethodPost || string(body) != `{"ttl":900}` {
					t.Errorf("asked %s %s %s", r.Method, r.URL.Path, body)
				}
				links++
				_ = json.NewEncoder(w).Encode(map[string]string{"token": "for-" + id})
			}))
			defer srv.Close()
			link, who, err := NewPocketID(srv.URL, "key").WayIn(context.Background(), "https://id.example.test/", c.ask, 15*time.Minute)
			if c.wrong != "" {
				if err == nil || !strings.Contains(err.Error(), c.wrong) || link != "" || links != 0 {
					t.Fatalf("got %q, %v and %d link(s)", link, err, links)
				}
				return
			}
			if err != nil || link != c.link || who != c.who {
				t.Fatalf("got %q for %q, %v", link, who, err)
			}
		})
	}
}
