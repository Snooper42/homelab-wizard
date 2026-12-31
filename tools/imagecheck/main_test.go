package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

var day = time.Date(2027, 1, 20, 5, 43, 0, 0, time.UTC)

func sha(c string) string { return "sha256:" + strings.Repeat(c, 64) }

// fake runs a scan of imgs: gives is what each tag gives on amd64, found
// what each build holds; a build in neither fails.
func fake(at time.Time, gives map[string]string, found map[string]holes, imgs []string, old *List) *List {
	r := run{
		builds: func(_ context.Context, img string) (string, map[string]string, error) {
			if d := gives[img]; d != "" {
				return sha("e"), map[string]string{"amd64": d}, nil
			}
			return "", nil, errRefused
		},
		scan: func(_ context.Context, build, _ string) (holes, error) {
			_, d := split(build)
			if h, ok := found[d]; ok {
				return h, nil
			}
			return holes{}, errors.New("boom https://cdn.example/x?sig=secret")
		},
		now: func() time.Time { return at },
		log: &bytes.Buffer{},
	}
	l := &List{Version: 1, MadeAt: at, Scanner: Scanner{"trivy", "0.77.0", at}, Images: r.list(context.Background(), imgs, old)}
	data, err := json.Marshal(l)
	if err != nil {
		panic(err)
	}
	if l, err = read(data); err != nil { // as the next run finds it
		panic(err)
	}
	return l
}

func amd64(l *List, i int) *Platform { return l.Images[i].Platforms["amd64"] }

func TestAnUpdateFixesOnlyWhatTheNewestNoLongerHas(t *testing.T) {
	imgs := []string{"docker.io/a/a:latest"}
	found := map[string]holes{
		sha("1"): {withFix: []string{"CVE-1-1", "CVE-1-2", "CVE-1-3"}, withoutFix: []string{"CVE-1-4"}},
		sha("2"): {withFix: []string{"CVE-1-2"}, withoutFix: []string{"CVE-1-3"}},
	}
	first := fake(day, map[string]string{imgs[0]: sha("1")}, found, imgs, nil)
	if b := amd64(first, 0).Builds[0]; b.Critical != 4 || len(b.FixedByUpdate) != 0 {
		t.Fatalf("the newest build itself: %+v", b)
	}
	second := fake(day.AddDate(0, 0, 1), map[string]string{imgs[0]: sha("2")}, found, imgs, first)
	p := amd64(second, 0)
	if len(p.Builds) != 2 || p.Builds[0].Digest != sha("2") || !slices.Equal(p.Builds[1].FixedByUpdate, []string{"CVE-1-1"}) {
		t.Fatalf("CVE-1-2 and CVE-1-3 are still in the newest, CVE-1-4 has no fix: %+v", p.Builds[1])
	}
	if err := check(second, first, imgs, day.AddDate(0, 0, 1)); err != nil {
		t.Error(err)
	}
	// The newest couldn't be scanned: nothing is said to be fixed.
	delete(found, sha("2"))
	if p := amd64(fake(day.AddDate(0, 0, 1), map[string]string{imgs[0]: sha("2")}, found, imgs, first), 0); !p.Builds[0].NotScanned || len(p.Builds[1].FixedByUpdate) != 0 {
		t.Errorf("a fix by a build nobody scanned: %+v", p.Builds[1])
	}
	// Half a year after the tag last gave it, a build goes.
	late := day.AddDate(0, 7, 0)
	if p := amd64(fake(late, map[string]string{imgs[0]: sha("3")}, map[string]holes{sha("3"): {}}, imgs, second), 0); len(p.Builds) != 1 {
		t.Errorf("%d builds after seven months", len(p.Builds))
	}
}

func TestAFailureKeepsTheLastResultAndIsNeverClean(t *testing.T) {
	imgs := []string{"docker.io/a/a:latest", "docker.io/b/b:latest"}
	gives := map[string]string{imgs[0]: sha("1"), imgs[1]: sha("2")}
	first := fake(day, gives, map[string]holes{sha("1"): {withFix: []string{"CVE-1-1"}}}, imgs, nil)
	b := amd64(first, 1).Builds[0]
	if !b.NotScanned || b.Why != whyFailed {
		t.Errorf("a failed scan: %+v", b)
	}
	data, _ := json.Marshal(b)
	if s := string(data); strings.Contains(s, "critical") || strings.Contains(s, "secret") || strings.Contains(s, "checkedAt") {
		t.Errorf("a failed scan reads as a result, or carries the tool's own words: %s", s)
	}
	next := day.AddDate(0, 0, 1)
	for name, l := range map[string]*List{
		"the scan failed":      fake(next, gives, nil, imgs, first),
		"the registry refused": fake(next, nil, nil, imgs, first),
	} {
		if b := amd64(l, 0).Builds[0]; b.NotScanned || b.Critical != 1 || !b.CheckedAt.Equal(day) {
			t.Errorf("%s: the last result, with its own date: %+v", name, b)
		}
	}
	if l := fake(day, nil, nil, imgs, nil); !l.Images[0].NotScanned || l.Images[0].Why != whyRefused {
		t.Errorf("an image never read: %+v", l.Images[0])
	}
}

func TestAnOlderBuildIsLookedAtAgainAfterTenDays(t *testing.T) {
	imgs := []string{"docker.io/a/a:latest"}
	first := fake(day, map[string]string{imgs[0]: sha("1")}, map[string]holes{sha("1"): {}}, imgs, nil)
	l := first
	for i := 1; i <= 11; i++ {
		at := day.AddDate(0, 0, i)
		l = fake(at, map[string]string{imgs[0]: sha("2")}, map[string]holes{sha("1"): {}, sha("2"): {}}, imgs, l)
		want := day
		if i > 10 {
			want = at
		}
		if got := amd64(l, 0).Builds[1].CheckedAt; !got.Equal(want) {
			t.Fatalf("day %d: last looked at %s, want %s", i, got, want)
		}
	}
}

func TestOutOfTimeStartsNoScan(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := run{
		builds: func(context.Context, string) (string, map[string]string, error) {
			return sha("e"), map[string]string{"arm64": sha("1")}, nil
		},
		scan: func(context.Context, string, string) (holes, error) {
			t.Error("a scan was started")
			return holes{}, nil
		},
		now: func() time.Time { return day }, log: &bytes.Buffer{},
	}
	if b := r.list(ctx, []string{"docker.io/a/a:latest"}, nil)[0].Platforms["arm64"].Builds[0]; !b.NotScanned || b.Why != whySlow {
		t.Errorf("%+v", b)
	}
}

func TestCheckRefuses(t *testing.T) {
	var imgs []string
	gives, found := map[string]string{}, map[string]holes{}
	for _, c := range "0123456789ab" {
		img := fmt.Sprintf("docker.io/a/%c:latest", c)
		imgs = append(imgs, img)
		gives[img], found[sha(string(c))] = sha(string(c)), holes{withFix: []string{"CVE-1-1"}}
	}
	fresh := func() *List { return fake(day, gives, found, imgs, nil) }
	if err := check(fresh(), nil, imgs, day); err != nil {
		t.Fatal(err)
	}
	older := fresh()
	older.MadeAt = day.Add(-time.Hour)
	if err := check(fresh(), older, imgs, day); err != nil {
		t.Error(err)
	}
	b := func(l *List) *Build { return amd64(l, 0).Builds[0] }
	for name, spoil := range map[string]func(*List){
		"made yesterday":            func(l *List) { l.MadeAt = day.Add(-25 * time.Hour) },
		"made tomorrow":             func(l *List) { l.MadeAt = day.Add(25 * time.Hour) },
		"an old list of holes":      func(l *List) { l.Scanner.ListFrom = day.AddDate(0, 0, -8) },
		"an image missing":          func(l *List) { l.Images = l.Images[1:] },
		"an image twice":            func(l *List) { l.Images[1] = l.Images[0] },
		"an image with no build":    func(l *List) { l.Images[0].Platforms = nil },
		"a build with no result":    func(l *List) { b(l).CheckedAt = time.Time{} },
		"a count of its own":        func(l *List) { b(l).Critical = 0 },
		"a mark and a result":       func(l *List) { b(l).NotScanned, b(l).Why = true, "x" },
		"a fix by nothing newer":    func(l *List) { b(l).FixedByUpdate = []string{"CVE-1-1"} },
		"a digest that isn't one":   func(l *List) { b(l).Index = "latest" },
		"a hole's name with markup": func(l *List) { b(l).WithFix = []string{"<b>"} },
		"the newest isn't first":    func(l *List) { amd64(l, 0).Newest = sha("f") },
		"two of twelve not scanned": func(l *List) {
			for i := range 2 {
				amd64(l, i).Builds[0] = &Build{Index: sha("e"), Digest: amd64(l, i).Newest, Seen: day, NotScanned: true, Why: "x"}
			}
		},
	} {
		l := fresh()
		spoil(l)
		if check(l, nil, imgs, day) == nil {
			t.Errorf("%s: published", name)
		}
	}
	for name, at := range map[string]time.Time{"the same one again": day, "older than the published one": day.Add(time.Minute)} {
		old := fresh()
		old.MadeAt = at
		if check(fresh(), old, imgs, day) == nil {
			t.Errorf("%s: published", name)
		}
	}
	if check(fresh(), nil, nil, day) == nil {
		t.Error("a catalog without images: published")
	}
	one := fresh()
	amd64(one, 0).Builds[0] = &Build{Index: sha("e"), Digest: amd64(one, 0).Newest, Seen: day, NotScanned: true, Why: "x"}
	if err := check(one, nil, imgs, day); err != nil {
		t.Errorf("one of twelve not scanned, and marked: %v", err)
	}
}

func TestReadRefusesAnotherVersion(t *testing.T) {
	for _, s := range []string{`{"version":2}`, `{"version":1,"surprise":1}`, `{"version":1} {}`, ``} {
		if _, err := read([]byte(s)); err == nil {
			t.Errorf("%s: read", s)
		}
	}
}

func TestParse(t *testing.T) {
	h, err := parse([]byte(`{"Results":[
	 {"Packages":[{}],"Vulnerabilities":[{"VulnerabilityID":"CVE-1-1","Severity":"CRITICAL"},{"VulnerabilityID":"CVE-1-2","Severity":"HIGH","FixedVersion":"2"}]},
	 {"Vulnerabilities":[{"VulnerabilityID":"CVE-1-1","Severity":"CRITICAL","FixedVersion":"3"},{"VulnerabilityID":"CVE-1-3","Severity":"CRITICAL"}]}]}`))
	if err != nil || !slices.Equal(h.withFix, []string{"CVE-1-1"}) || !slices.Equal(h.withoutFix, []string{"CVE-1-3"}) {
		t.Errorf("%+v %v", h, err)
	}
	if _, err := parse([]byte(`{"Results":[]}`)); why(err) != whyNothing {
		t.Errorf("nothing it can read is not no holes: %v", err)
	}
	if _, err := parse([]byte(`{`)); err == nil {
		t.Error("half an answer")
	}
}

func TestClean(t *testing.T) {
	if s := clean(errors.New(`GET https://cdn.example/x?sig=secret: 403 ` + strings.Repeat("é", 500))); strings.Contains(s, "secret") || len(s) > 610 {
		t.Error(s)
	}
}

func TestRegistry(t *testing.T) {
	refuse := false
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("scope") != "repository:a/b:pull" || r.Header.Get("Authorization") != "" {
			t.Errorf("asked for a token with %s", r.URL)
		}
		fmt.Fprint(w, `{"token":"t"}`)
	})
	index := fmt.Sprintf(`{"manifests":[{"digest":%q,"platform":{"os":"linux","architecture":"arm64"}},{"digest":%q,"platform":{"os":"linux","architecture":"arm64"}},
	 {"digest":%q,"platform":{"os":"windows","architecture":"amd64"}},{"digest":%q,"platform":{"os":"unknown","architecture":"unknown"}}]}`, sha("1"), sha("2"), sha("3"), sha("4"))
	mux.HandleFunc("/v2/a/b/", func(w http.ResponseWriter, r *http.Request) {
		if refuse {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if r.Header.Get("Authorization") != "Bearer t" {
			w.Header().Set("Www-Authenticate", `Bearer realm="`+srv.URL+`/token",service="s",scope="repository:a/b:pull"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch strings.TrimPrefix(r.URL.Path, "/v2/a/b/") {
		case "manifests/many":
			fmt.Fprint(w, index)
		case "manifests/one", "manifests/" + sha("9"):
			fmt.Fprintf(w, `{"config":{"digest":%q}}`, sha("c"))
		case "blobs/" + sha("c"):
			fmt.Fprint(w, `{"os":"linux","architecture":"amd64"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	r := registry{srv.Client(), "http"}
	repo := strings.TrimPrefix(srv.URL, "http://") + "/a/b"
	if _, by, err := r.builds(t.Context(), repo+":many"); err != nil || !maps.Equal(by, map[string]string{"arm64": sha("1")}) {
		t.Errorf("an index: %v %v", by, err)
	}
	if d, by, err := r.builds(t.Context(), repo+":one"); err != nil || !digest.MatchString(d) || by["amd64"] != d {
		t.Errorf("one build: %s %v %v", d, by, err)
	}
	if _, _, err := r.builds(t.Context(), repo+"@"+sha("9")); err == nil {
		t.Error("something else than the digest it is pinned to was taken")
	}
	if _, _, err := r.builds(t.Context(), repo+":gone"); err == nil || why(err) != whyFailed {
		t.Error(err)
	}
	refuse = true
	if _, _, err := r.builds(t.Context(), repo+":many"); why(err) != whyRefused {
		t.Error(err)
	}
}

func root() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func TestImages(t *testing.T) {
	imgs, err := images(root(), day)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"docker.io/vaultwarden/server:latest", "docker.io/library/postgres:16", "docker.io/library/postgres:18",
		"docker.io/library/postgres:15", "docker.io/library/nextcloud:33-apache",
	} {
		if !slices.Contains(imgs, want) {
			t.Errorf("%s isn't looked at", want)
		}
	}
	for _, img := range imgs {
		if strings.Contains(img, "$") || strings.HasPrefix(img, "docker.io/homelab/") {
			t.Errorf("%s has nothing to look at in a registry", img)
		}
	}
	late, err := images(root(), day.AddDate(0, 2, 0))
	if err != nil || slices.Contains(late, "docker.io/library/nextcloud:33-apache") {
		t.Errorf("Nextcloud 33 after its maker stopped fixing it: %v", err)
	}
	for in, want := range map[string]string{
		"postgres:16": "docker.io/library/postgres:16", "cy01/blackhole": "docker.io/cy01/blackhole:latest",
		"localhost:5000/x": "localhost:5000/x:latest", "ghcr.io/a/b:1@" + sha("1"): "ghcr.io/a/b:1@" + sha("1"),
	} {
		if got := full(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

// The commands, with a stand-in for trivy that also checks no token of the
// job's reaches it.
func TestTrivy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script; the job runs on Linux")
	}
	t.Setenv("GITHUB_TOKEN", "ghs_fake")
	bin := filepath.Join(t.TempDir(), "trivy")
	script := `#!/bin/sh
[ -n "$GITHUB_TOKEN" ] && { echo "a token reached it" >&2; exit 3; }
case "$*" in
  version*) echo '{"Version":"0.77.0","VulnerabilityDB":{"UpdatedAt":"2027-01-20T01:11:15.5Z"}}' ;;
  *-db-only) ;;
  *refused*) echo "TOOMANYREQUESTS: slow down" >&2; exit 1 ;;
  *) echo '{"Results":[{"Packages":[{}],"Vulnerabilities":[{"VulnerabilityID":"CVE-1-1","Severity":"CRITICAL","FixedVersion":"2"}]}]}' ;;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	tr := trivy{bin, t.TempDir()}
	if s, err := tr.fetch(t.Context()); err != nil || s.Version != "0.77.0" || s.ListFrom.Nanosecond() != 0 {
		t.Errorf("%+v %v", s, err)
	}
	if h, err := tr.scan(t.Context(), "a@"+sha("1"), "arm64"); err != nil || len(h.withFix) != 1 {
		t.Errorf("%+v %v", h, err)
	}
	if _, err := tr.scan(t.Context(), "refused", "arm64"); why(err) != whyRefused {
		t.Error(err)
	}
}

func TestCommands(t *testing.T) {
	imgs, err := images(root(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	gives := map[string]string{}
	for _, img := range imgs {
		gives[img] = sha("1")
	}
	dir := t.TempDir()
	save := func(name string, l *List) string {
		data, _ := json.Marshal(l)
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	now := time.Now().UTC()
	l := save("new.json", fake(now, gives, map[string]holes{sha("1"): {}}, imgs, nil))
	old := save("old.json", fake(now.Add(-time.Hour), gives, map[string]holes{sha("1"): {}}, imgs, nil))
	var out bytes.Buffer
	if err := do(t.Context(), []string{"check", "-root", root(), "-list", l, "-previous", old}, &out); err != nil || !strings.Contains(out.String(), "0 not scanned") {
		t.Errorf("%s %v", &out, err)
	}
	for _, args := range [][]string{
		{"check", "-root", root(), "-list", old, "-previous", l},
		{"check", "-root", root(), "-list", filepath.Join(dir, "none")},
		{"scan", "-root", root(), "-previous", filepath.Join(dir, "none")},
		{"other", "-root", root()}, {},
	} {
		if do(t.Context(), args, &out) == nil {
			t.Errorf("%v worked", args)
		}
	}
}
