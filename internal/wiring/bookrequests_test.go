package wiring

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeRequests is SeerrNG and ChaptarrNG, as both answered when tried for
// real (v3.72.77, 0.9.1096): ChaptarrNG's folders and where it looks books
// up; SeerrNG's first sign-in, its categories and its two ways to ask, whose
// key its API only answers as [REDACTED].
type fakeRequests struct {
	dir     string // SeerrNG's settings folder
	lookup  resource
	folders []resource
	on      map[string]any
	asks    []resource
	saves   []string // each request that changed something
}

func (f *fakeRequests) write(ready bool) {
	data, _ := json.Marshal(map[string]any{"main": map[string]any{"apiKey": "pagekey"}, "public": map[string]any{"initialized": ready}, "readarr": f.asks})
	os.WriteFile(filepath.Join(f.dir, "settings.json"), data, 0o600)
}

func (f *fakeRequests) arr(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Api-Key") != "arrkey" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodGet {
		f.saves = append(f.saves, r.Method+" "+r.URL.Path)
	}
	switch p := strings.TrimPrefix(r.URL.Path, "/api/v1/"); p {
	case "system/status":
		fmt.Fprint(w, `{}`)
	case "config/metadataprovider", "config/metadataprovider/1":
		if r.Method == http.MethodPut {
			json.NewDecoder(r.Body).Decode(&f.lookup)
		}
		json.NewEncoder(w).Encode(f.lookup)
	case "rootfolder":
		if r.Method == http.MethodPost {
			var b resource
			json.NewDecoder(r.Body).Decode(&b)
			f.folders = append(f.folders, b)
			return
		}
		json.NewEncoder(w).Encode(f.folders)
	case "qualityprofile":
		fmt.Fprint(w, `[{"id":2,"name":"Audiobook","profileType":"audiobook"},{"id":1,"name":"E-Book","profileType":"ebook"}]`)
	case "metadataprofile":
		fmt.Fprint(w, `[{"id":1,"name":"Spoken","profileType":1},{"id":2,"name":"Read","profileType":2}]`)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeRequests) page(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	if p == "auth/jellyfin" {
		fmt.Fprint(w, `{"id":1}`)
		return
	}
	if r.Header.Get("X-Api-Key") != "pagekey" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet {
		f.saves = append(f.saves, r.Method+" "+p)
	}
	var b resource
	json.NewDecoder(r.Body).Decode(&b)
	switch {
	case p == "settings/jellyfin/library/sync":
		fmt.Fprint(w, `[]`)
	case p == "settings/main" && r.Method == http.MethodPost:
		f.on = b
	case p == "settings/main":
		fmt.Fprint(w, `{"enabledMediaCategories":{"movie":true,"tv":true,"music":true,"ebook":false,"audiobook":false}}`)
	case p == "settings/initialize":
		f.write(true)
	case p == "settings/readarr" && r.Method == http.MethodPost:
		b["id"] = float64(len(f.asks))
		f.asks = append(f.asks, b)
		f.write(true)
	case p == "settings/readarr":
		out := []resource{}
		for _, a := range f.asks {
			c := resource{}
			for k, v := range a {
				c[k] = v
			}
			c["apiKey"] = "[REDACTED]"
			out = append(out, c)
		}
		json.NewEncoder(w).Encode(out)
	case strings.HasPrefix(p, "settings/readarr/") && r.Method == http.MethodPut:
		i := int(p[len(p)-1] - '0')
		b["id"] = float64(i)
		f.asks[i] = b
		f.write(true)
	default:
		http.NotFound(w, r)
	}
}

func bookHome(t *testing.T, hardcover bool) (*fakeRequests, *Wirer, string) {
	t.Helper()
	f := &fakeRequests{dir: t.TempDir(), lookup: resource{"id": float64(1), "enableHardcover": false, "enableGoodreads": true, "enableAmazon": true, "hasHardcoverAuth": hardcover}}
	f.write(false)
	arr, page := httptest.NewServer(http.HandlerFunc(f.arr)), httptest.NewServer(http.HandlerFunc(f.page))
	t.Cleanup(arr.Close)
	t.Cleanup(page.Close)
	dl := t.TempDir()
	return f, &Wirer{
		Apps: map[string]App{
			"chaptarrng": {ID: "chaptarrng", Name: "ChaptarrNG", URL: arr.URL, Internal: "http://chaptarrng:8789", ConfigDir: configDir(t, "arrkey")},
			"seerrng":    {ID: "seerrng", Name: "SeerrNG", URL: page.URL, ConfigDir: f.dir},
		},
		Env:  map[string]string{"DOWNLOADS_ROOT": dl, "CHAPTARRNG_SEERR_KEY": "askkey", "HARDCOVER_API_KEY": "hc"},
		Wait: time.Second, JellyfinAdmin: &JellyfinAdmin{User: "alex", Password: "pw"},
	}, dl
}

// One run sets both up: books looked up in Hardcover alone, two folders in
// downloads (never the libraries), books and audiobooks the only things to ask
// for, each asked with SeerrNG's own key. A second changes nothing; a key that
// changed is given again.
func TestBookRequestsAreSetUpOnce(t *testing.T) {
	f, w, dl := bookHome(t, true)
	got := linkStates(w.Apply(context.Background(), nil))
	for _, s := range []string{"ChaptarrNG finds books with your Hardcover key", "ChaptarrNG leaves finished downloads for Library", "SeerrNG signs in to Jellyfin", "SeerrNG sends requests to ChaptarrNG"} {
		if got[s].State != "done" {
			t.Errorf("%s: %+v", s, got[s])
		}
	}
	if f.lookup["enableHardcover"] != true || f.lookup["enableGoodreads"] != false || f.lookup["enableAmazon"] != false {
		t.Errorf("looks books up in: %v", f.lookup)
	}
	if len(f.folders) != 2 {
		t.Fatalf("folders: %v", f.folders)
	}
	for i, want := range []string{"/downloads/chaptarrng-books", "/downloads/chaptarrng-audiobooks"} {
		if r := f.folders[i]; r["path"] != want || r["defaultMonitorOption"] != "none" || r["defaultNewItemMonitorOption"] != "none" {
			t.Errorf("folder %d: %v", i, r)
		}
	}
	for _, d := range []string{ChaptarrInbox, ChaptarrSpoken, ChaptarrRaw} {
		if _, err := os.Stat(filepath.Join(dl, d)); err != nil {
			t.Error(err)
		}
	}
	if on, _ := f.on["enabledMediaCategories"].(map[string]any); on["ebook"] != true || on["audiobook"] != true || on["movie"] != false || on["tv"] != false || on["music"] != false {
		t.Errorf("can be asked for: %v", f.on)
	}
	if len(f.asks) != 2 {
		t.Fatalf("ways to ask: %v", f.asks)
	}
	for i, kind := range []string{"ebook", "audiobook"} {
		if a := f.asks[i]; a["serviceType"] != kind || a["apiKey"] != "askkey" || a["hostname"] != "chaptarrng" || a["port"] != float64(8789) || a["isDefault"] != true {
			t.Errorf("%s: %v", kind, a)
		}
	}

	f.saves = nil
	w.JellyfinAdmin = nil
	got = linkStates(w.Apply(context.Background(), nil))
	if s := got["SeerrNG sends requests to ChaptarrNG"]; s.State != "already" {
		t.Errorf("a second run: %+v", s)
	}
	if i := slices.IndexFunc(f.saves, func(s string) bool { return !strings.Contains(s, "/config/host") }); i >= 0 {
		t.Errorf("a second run changed something: %v", f.saves)
	}

	w.Env["CHAPTARRNG_SEERR_KEY"] = "newkey"
	if s := linkStates(w.Apply(context.Background(), nil))["SeerrNG sends requests to ChaptarrNG"]; s.State != "done" || f.asks[0]["apiKey"] != "newkey" || f.asks[1]["apiKey"] != "newkey" || len(f.asks) != 2 {
		t.Errorf("a changed key: %+v, %v", s, f.asks)
	}
}

// Without a Hardcover key it says where to get one; with one ChaptarrNG
// started without, to restart it. Neither shows the key.
func TestBooksNeedAHardcoverKey(t *testing.T) {
	_, w, _ := bookHome(t, false)
	const s = "ChaptarrNG finds books with your Hardcover key"
	if l := linkStates(w.Apply(context.Background(), nil))[s]; l.State != "manual" || !strings.Contains(l.Detail, "restart ChaptarrNG") {
		t.Errorf("%+v", l)
	}
	w.Env["HARDCOVER_API_KEY"] = " "
	if l := linkStates(w.Apply(context.Background(), nil))[s]; l.State != "manual" || !strings.Contains(l.Detail, "hardcover.app") {
		t.Errorf("%+v", l)
	}
}

// Not signed in yet: the page says what to do in SeerrNG, by its own name.
func TestSeerrNGSaysItsOwnName(t *testing.T) {
	f, w, _ := bookHome(t, true)
	w.JellyfinAdmin = nil
	got := linkStates(w.Apply(context.Background(), nil))
	for _, s := range []string{"SeerrNG signs in to Jellyfin", "SeerrNG sends requests to ChaptarrNG"} {
		if l := got[s]; l.State != "manual" || !strings.Contains(l.Detail, "open SeerrNG and sign in with Jellyfin") {
			t.Errorf("%s: %+v", s, l)
		}
	}
	if len(f.asks) != 0 {
		t.Errorf("asked before it was set up: %v", f.asks)
	}
}
