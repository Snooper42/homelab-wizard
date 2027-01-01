package playing

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func at(t *testing.T, name string, h http.HandlerFunc) map[string]string {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	u, _ := url.Parse(s.URL)
	return map[string]string{name + "_PORT": u.Port()}
}

// Jellyfin's devices with something open count, one that only browses doesn't; Decypharr's films are Jellyfin's.
func TestJellyfinCountsWhatPlays(t *testing.T) {
	env := at(t, "JELLYFIN", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Sessions" || r.Header.Get("Authorization") != `MediaBrowser Token="made-up"` {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`[{"NowPlayingItem":{"Name":"A film"},"PlayState":{"IsPaused":true}},{"UserName":"browsing"},{"NowPlayingItem":{"Name":"A show"}}]`))
	})
	if _, known := Count(t.Context(), env, "jellyfin"); known {
		t.Error("known without a key")
	}
	env["JELLYFIN_API_KEY"] = "made-up"
	for _, app := range []string{"jellyfin", "decypharr"} {
		if n, known := Count(t.Context(), env, app); n != 2 || !known {
			t.Errorf("%s: %d, %v", app, n, known)
		}
	}
	env["JELLYFIN_API_KEY"] = "wrong"
	if n, known := Count(t.Context(), env, "jellyfin"); n != 0 || known {
		t.Errorf("refused: %d, %v", n, known)
	}
}

// Navidrome's songs of the last minutes count, one left an hour ago doesn't; its password never goes in the address.
func TestNavidromeCountsWhatPlays(t *testing.T) {
	env := at(t, "NAVIDROME", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Errorf("the address holds %q", r.URL.RawQuery)
		}
		if r.FormValue("p") != "made-up" {
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","nowPlaying":{"entry":[{"minutesAgo":0},{"minutesAgo":70}]}}}`))
	})
	env["NAVIDROME_ADMIN_USER"], env["NAVIDROME_ADMIN_PASSWORD"] = "admin", "made-up"
	if n, known := Count(t.Context(), env, "navidrome"); n != 1 || !known {
		t.Errorf("%d, %v", n, known)
	}
	env["NAVIDROME_ADMIN_PASSWORD"] = "wrong"
	if n, known := Count(t.Context(), env, "navidrome"); n != 0 || known {
		t.Errorf("refused: %d, %v", n, known)
	}
}

// An app that can't say, or that doesn't answer, is not known: nobody is told that nothing plays.
func TestWhatCantBeAskedIsNotKnown(t *testing.T) {
	if _, known := Count(t.Context(), nil, "memos"); known || Knows("memos") || !Knows("navidrome") {
		t.Error("memos can't say who plays")
	}
	env := at(t, "JELLYFIN", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
	env["JELLYFIN_API_KEY"] = "made-up"
	if _, known := Count(t.Context(), env, "jellyfin"); known {
		t.Error("known from a server that gave no answer")
	}
}
