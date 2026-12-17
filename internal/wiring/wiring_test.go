package wiring

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeArr serves the parts of an *arr API that wiring uses.
func fakeArr(t *testing.T, key string, schemas map[string][]resource) (url string, saved map[string][]resource) {
	return fakeArrRefusing(t, key, schemas, map[string]int{})
}

// fakeArrRefusing refuses the first refuse[kind] saves of a kind with 400,
// as an *arr app does when its connection test fails.
func fakeArrRefusing(t *testing.T, key string, schemas map[string][]resource, refuse map[string]int) (url string, saved map[string][]resource) {
	url, saved, _ = fakeArrTesting(t, key, schemas, refuse, nil)
	return url, saved
}

// fakeArrTesting is fakeArr as the apps answer: a saved apiKey or password
// reads back as ********, and POST <kind>/test checks a resource with its
// hidden fields filled from the saved one (ok decides; nil passes it). The
// count is how many tests were asked.
func fakeArrTesting(t *testing.T, key string, schemas map[string][]resource, refuse map[string]int, ok func(kind string, r resource) bool) (url string, saved map[string][]resource, tests *int) {
	t.Helper()
	tests = new(int)
	saved = map[string][]resource{}
	// Media Management, as the apps keep it: one object, id 1 (freespace_test.go).
	mm := resource{"id": float64(1), "minimumFreeSpaceWhenImporting": float64(100)}
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != key {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		parts := strings.Split(r.URL.Path, "/") // "", "api", "v3", kind[, "schema"]
		kind := parts[3]
		switch {
		case kind == "system":
			w.Write([]byte(`{}`))
		case kind == "config" && len(parts) > 4 && parts[4] == "mediamanagement":
			if r.Method == http.MethodPut {
				json.NewDecoder(r.Body).Decode(&mm)
			}
			json.NewEncoder(w).Encode(mm)
		case kind == "qualityprofile" && len(parts) > 4 && parts[4] == "schema":
			json.NewEncoder(w).Encode(fakeProfileSchema())
		case len(parts) > 4 && parts[4] == "schema":
			json.NewEncoder(w).Encode(schemas[kind])
		case r.Method == http.MethodPost && len(parts) > 4 && parts[4] == "test":
			*tests++
			var body resource
			json.NewDecoder(r.Body).Decode(&body)
			for _, cur := range saved[kind] {
				if fmt.Sprint(cur["id"]) != fmt.Sprint(body["id"]) {
					continue
				}
				for _, name := range []string{"apiKey", "password"} {
					if v, _ := fieldOf(body, name).(string); v != "" && strings.Trim(v, "*") == "" {
						setFieldOf(body, name, fieldOf(cur, name))
					}
				}
			}
			if ok != nil && !ok(kind, body) {
				http.Error(w, `[{"errorMessage":"Unable to connect"}]`, http.StatusBadRequest)
				return
			}
			w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && refuse[kind] > 0:
			refuse[kind]--
			http.Error(w, `[{"errorMessage":"Unable to connect"}]`, http.StatusBadRequest)
		case r.Method == http.MethodPost:
			var body resource
			json.NewDecoder(r.Body).Decode(&body)
			body["id"] = float64(len(saved[kind]) + 1)
			saved[kind] = append(saved[kind], body)
			json.NewEncoder(w).Encode(body) // as the apps do: what was saved, with its id
		case r.Method == http.MethodPut:
			var body resource
			json.NewDecoder(r.Body).Decode(&body)
			for i, cur := range saved[kind] {
				if len(parts) > 4 && fmt.Sprint(cur["id"]) == parts[4] {
					saved[kind][i] = body
				}
			}
			w.Write([]byte(`{}`))
		default:
			// As the apps do: a saved key or password reads back hidden.
			out := []resource{}
			for _, r := range saved[kind] {
				out = append(out, hideSecrets(r))
			}
			json.NewEncoder(w).Encode(out)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, saved, tests
}

// hideSecrets copies r with its apiKey and password fields as ********.
func hideSecrets(r resource) resource {
	var c resource
	b, _ := json.Marshal(r)
	json.Unmarshal(b, &c)
	for _, name := range []string{"apiKey", "password"} {
		if v, _ := fieldOf(c, name).(string); v != "" {
			setFieldOf(c, name, "********")
		}
	}
	return c
}

func fieldOf(r resource, name string) any { return fieldValue(r, name) }

func setFieldOf(r resource, name string, v any) { setField(r, name, v) }

// fakeProfileSchema is Sonarr's GET qualityprofile/schema, shortened: every
// quality listed and none allowed, the WEB ones grouped by resolution
// (QualityProfileService.GetDefaultProfile), and the custom formats.
func fakeProfileSchema() resource {
	q := func(id int, name string, res int) map[string]any {
		return map[string]any{"quality": map[string]any{"id": float64(id), "name": name, "resolution": float64(res)}, "items": []any{}, "allowed": false}
	}
	group := func(id int, name string, members ...map[string]any) map[string]any {
		items := []any{}
		for _, m := range members {
			items = append(items, m)
		}
		return map[string]any{"id": float64(id), "name": name, "items": items, "allowed": false}
	}
	return resource{"name": "", "upgradeAllowed": false, "cutoff": float64(0), "minFormatScore": float64(0), "cutoffFormatScore": float64(0), "minUpgradeFormatScore": float64(1),
		"formatItems": []any{},
		"items": []any{
			q(0, "Unknown", 0), q(1, "SDTV", 480), q(4, "HDTV-720p", 720),
			group(1001, "WEB 720p", q(14, "WEBRip-720p", 720), q(5, "WEBDL-720p", 720)), q(6, "Bluray-720p", 720),
			q(9, "HDTV-1080p", 1080), q(10, "Raw-HD", 1080),
			group(1002, "WEB 1080p", q(15, "WEBRip-1080p", 1080), q(3, "WEBDL-1080p", 1080)), q(7, "Bluray-1080p", 1080), q(20, "Bluray-1080p Remux", 1080),
			q(16, "HDTV-2160p", 2160), group(1003, "WEB 2160p", q(17, "WEBRip-2160p", 2160), q(18, "WEBDL-2160p", 2160)), q(19, "Bluray-2160p", 2160), q(21, "Bluray-2160p Remux", 2160),
		}}
}

func template(impl string, fields ...string) resource {
	var list []any
	for _, f := range fields {
		list = append(list, map[string]any{"name": f, "value": nil})
	}
	return resource{"implementation": impl, "fields": list}
}

func configDir(t *testing.T, key string) string {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<Config><ApiKey>"+key+"</ApiKey></Config>"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func field(r resource, name string) any {
	for _, f := range r["fields"].([]any) {
		if m := f.(map[string]any); m["name"] == name {
			return m["value"]
		}
	}
	return nil
}

func TestWiring(t *testing.T) {
	prowlarrURL, prowlarr := fakeArr(t, "pkey", map[string][]resource{
		"applications": {template("Radarr", "prowlarrUrl", "baseUrl", "apiKey"), template("Sonarr", "prowlarrUrl", "baseUrl", "apiKey")},
		"indexerProxy": {template("FlareSolverr", "host", "requestTimeout")},
	})
	sonarrURL, sonarr := fakeArr(t, "skey", map[string][]resource{
		"downloadclient": {template("QBittorrent", "host", "port", "username", "password", "tvCategory")},
	})
	qbitURL, _, _ := fakeQbit(t, "pw")
	w := &Wirer{
		Apps: map[string]App{
			"prowlarr":     {ID: "prowlarr", Name: "Prowlarr", URL: prowlarrURL, Internal: "http://prowlarr:9696", ConfigDir: configDir(t, "pkey")},
			"sonarr":       {ID: "sonarr", Name: "Sonarr", URL: sonarrURL, Internal: "http://sonarr:8989", ConfigDir: configDir(t, "skey")},
			"qbittorrent":  {ID: "qbittorrent", Name: "qBittorrent", URL: qbitURL, Internal: "http://gluetun:8082"},
			"flaresolverr": {ID: "flaresolverr", Name: "FlareSolverr"},
		},
		Env:  map[string]string{},
		Wait: time.Second,
	}
	// The seventh: Sonarr's quality (TestQualityProfile); the eighth: with no
	// DOWNLOADS_ROOT, Sonarr keeps filing (TestConnectHandsOver); the ninth:
	// its minimum free space when importing (TestImportMinimumFreeSpace); the
	// tenth: it skips foreign dubs with no English (TestNoForeignDubs).
	if got := len(w.Plan()); got != 10 {
		t.Fatalf("plan has %d links: %+v", got, w.Plan())
	}
	links := w.Apply(context.Background(), nil)
	states := map[string]string{}
	for _, l := range links {
		states[l.Text] = l.State
	}
	if states["Prowlarr sends indexers to Sonarr"] != "done" || states["FlareSolverr is set up in Prowlarr"] != "done" || states["qBittorrent is the download client for Sonarr"] != "manual" || states["Sonarr keeps its library in /tv"] != "done" {
		t.Fatalf("first run: %+v", links)
	}
	app := prowlarr["applications"][0]
	if app["name"] != "Sonarr" || field(app, "baseUrl") != "http://sonarr:8989" || field(app, "apiKey") != "skey" || field(app, "prowlarrUrl") != "http://prowlarr:9696" {
		t.Fatalf("prowlarr application: %+v", app)
	}

	w.Env["QBITTORRENT_PASSWORD"] = "pw"
	for _, l := range w.Apply(context.Background(), nil) {
		want := "already"
		switch {
		case strings.HasPrefix(l.Text, "qBittorrent"):
			want = "done"
		case l.Text == "Sonarr files its own downloads":
			want = "manual"
		}
		if l.State != want {
			t.Fatalf("second run: %+v", l)
		}
	}
	if rf := sonarr["rootfolder"]; len(rf) != 1 || rf[0]["path"] != "/tv" {
		t.Fatalf("root folders: %+v", rf)
	}
	dc := sonarr["downloadclient"][0]
	if field(dc, "host") != "gluetun" || field(dc, "port") != float64(8082) || field(dc, "username") != "admin" || field(dc, "tvCategory") != "tv" {
		t.Fatalf("download client: %+v", dc)
	}
}

func TestWaitsForAnAppThatIsNotUp(t *testing.T) {
	w := &Wirer{
		Apps: map[string]App{
			"prowlarr": {ID: "prowlarr", Name: "Prowlarr", URL: "http://127.0.0.1:1", ConfigDir: t.TempDir()},
			"sonarr":   {ID: "sonarr", Name: "Sonarr", URL: "http://127.0.0.1:1", ConfigDir: t.TempDir()},
		},
		Wait: 10 * time.Millisecond,
	}
	l := w.Apply(context.Background(), nil)[0]
	if l.State != "failed" || !strings.Contains(l.Detail, "did not answer") {
		t.Fatalf("%+v", l)
	}
}

func TestRetriesARefusedSaveAndCorrectsAWrongAddress(t *testing.T) {
	sonarrURL, sonarr := fakeArrRefusing(t, "skey", map[string][]resource{
		"downloadclient": {template("QBittorrent", "host", "port", "username", "password")},
	}, map[string]int{"downloadclient": 2})
	qbitURL, _, _ := fakeQbit(t, "pw")
	w := &Wirer{
		Apps: map[string]App{
			"sonarr":      {ID: "sonarr", Name: "Sonarr", URL: sonarrURL, Internal: "http://sonarr:8989", ConfigDir: configDir(t, "skey")},
			"qbittorrent": {ID: "qbittorrent", Name: "qBittorrent", URL: qbitURL, Internal: "http://gluetun:8082"},
		},
		Env:     map[string]string{"QBITTORRENT_PASSWORD": "pw"},
		Wait:    time.Second,
		retryIn: time.Millisecond,
	}
	if l := w.Apply(context.Background(), nil)[2]; l.State != "done" || len(sonarr["downloadclient"]) != 1 {
		t.Fatalf("a save refused while qBittorrent starts should be retried: %+v %v", l, sonarr["downloadclient"])
	}
	// Someone pointed it at the wrong host; the next run corrects it.
	setField(sonarr["downloadclient"][0], "host", "localhost")
	l := w.Apply(context.Background(), nil)[2]
	if l.State != "done" || !strings.Contains(l.Detail, "corrected host") || field(sonarr["downloadclient"][0], "host") != "gluetun" {
		t.Fatalf("wrong host not corrected: %+v %v", l, sonarr["downloadclient"][0])
	}
	if l := w.Apply(context.Background(), nil)[2]; l.State != "already" {
		t.Fatalf("third run: %+v", l)
	}
}

func TestSaysWhyAnAppDidNotAnswer(t *testing.T) {
	w := &Wirer{
		Apps: map[string]App{
			"prowlarr": {ID: "prowlarr", Name: "Prowlarr", URL: "http://127.0.0.1:1", ConfigDir: t.TempDir()},
			"sonarr":   {ID: "sonarr", Name: "Sonarr", URL: "http://127.0.0.1:1", ConfigDir: t.TempDir()},
			"radarr":   {ID: "radarr", Name: "Radarr", URL: "http://127.0.0.1:1", ConfigDir: t.TempDir()},
		},
		Wait: 300 * time.Millisecond,
	}
	start := time.Now()
	links := w.Apply(context.Background(), nil)
	if !strings.Contains(links[0].Detail, "no API key in") {
		t.Fatalf("the reason is missing: %+v", links[0])
	}
	// Each app is waited for once (Prowlarr, Sonarr, Radarr: 0.9s), not once
	// per link (6 links: 1.8s or more). The bound leaves 0.6s for a slow
	// runner: Windows' refused connections took 230ms more on CI (Nov 20).
	if took := time.Since(start); took > 1500*time.Millisecond {
		t.Fatalf("took %s for %d links", took, len(links))
	}
}
