package wiring

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Only an app with every search site out tries them again, as each try counts at the site; one turned off isn't out.
func TestSitesAllOut(t *testing.T) {
	const off = `{"id":9,"enable":false}`
	out := `[{"source":"IndexerStatusCheck","type":"error"}]`
	till := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	for _, c := range []struct {
		name, on, sonarr string
		blocked          bool
		heals            bool
		want, after      Sites
		tried            map[string]int
	}{
		{"one works", `{"id":1,"enable":true},` + off, `[{"source":"IndexerStatusCheck","type":"warning"}]`, false, true, Sites{Read: true}, Sites{Read: true}, map[string]int{}},
		{"only Sonarr has given up", `{"id":1,"enable":true}`, out, false, true, Sites{Read: true, Out: true}, Sites{Read: true}, map[string]int{"sonarr": 1}},
		{"Prowlarr has, and they answer", `{"id":1,"enable":true},` + off, out, true, true, Sites{Read: true, Out: true}, Sites{Read: true}, map[string]int{"prowlarr": 1, "sonarr": 1}},
		{"they still don't answer", `{"id":1,"enable":true}`, out, true, false, Sites{Read: true, Out: true}, Sites{Read: true, Out: true}, map[string]int{"prowlarr": 1}},
		{"every one turned off", off, out, true, true, Sites{Read: true, None: true}, Sites{Read: true, None: true}, map[string]int{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			tried, healed := map[string]int{}, map[string]bool{}
			w := &Wirer{Apps: map[string]App{}}
			for _, id := range siteApps {
				s := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
					switch filepath.Base(r.URL.Path) {
					case "testall":
						if r.Method != http.MethodPost {
							t.Errorf("%s asked with %s", r.URL.Path, r.Method)
						}
						if tried[id]++; !c.heals {
							rw.WriteHeader(http.StatusBadRequest)
							return
						}
						healed[id] = true
					case "indexer":
						rw.Write([]byte("[" + c.on + "]"))
					case "indexerstatus":
						if c.blocked && !healed[id] {
							rw.Write([]byte(`[{"indexerId":1,"disabledTill":"` + till + `"},{"indexerId":9,"disabledTill":"` + till + `"}]`))
							return
						}
						rw.Write([]byte("[]"))
					case "health":
						if id == "sonarr" && !healed[id] {
							rw.Write([]byte(c.sonarr))
							return
						}
						rw.Write([]byte("[]"))
					}
				}))
				defer s.Close()
				dir := t.TempDir()
				if err := os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<Config><ApiKey>key</ApiKey></Config>"), 0o600); err != nil {
					t.Fatal(err)
				}
				w.Apps[id] = App{ID: id, Name: id, URL: s.URL, ConfigDir: dir}
			}
			ctx := context.Background()
			if got := w.Sites(ctx); got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
			w.TestSites(ctx)
			if len(tried) != len(c.tried) || tried["prowlarr"] != c.tried["prowlarr"] || tried["sonarr"] != c.tried["sonarr"] {
				t.Errorf("tried %v, want %v", tried, c.tried)
			}
			if got := w.Sites(ctx); got != c.after {
				t.Errorf("then %+v, want %+v", got, c.after)
			}
		})
	}
	if s := (&Wirer{Apps: map[string]App{}}).Sites(context.Background()); s != (Sites{}) {
		t.Errorf("no Prowlarr: %+v", s)
	}
}
