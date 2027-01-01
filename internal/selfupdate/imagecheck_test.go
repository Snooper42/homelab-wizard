package selfupdate

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

// Each kind of file is taken only from its own workflow, on main, in this repository.
func TestEachFileItsOwnWorkflow(t *testing.T) {
	const home = "https://github.com/" + attestedRepo
	cert := func(uris ...string) *x509.Certificate {
		c := &x509.Certificate{}
		for _, s := range uris {
			u, err := url.Parse(s)
			if err != nil {
				t.Fatal(err)
			}
			c.URIs = append(c.URIs, u)
		}
		return c
	}
	for _, c := range []struct {
		name           string
		leaf           *x509.Certificate
		release, check bool
	}{
		{"release.yml on main", cert(home + releaseWorkflow), true, false},
		{"image-check.yml on main", cert(home + imageCheckWorkflow), false, true},
		{"the name in another case", cert(strings.ToLower(home) + imageCheckWorkflow), false, true},
		{"image-check.yml on a branch", cert(home + "/.github/workflows/image-check.yml@refs/heads/dev"), false, false},
		{"a pull request", cert(home + "/.github/workflows/image-check.yml@refs/pull/1/merge"), false, false},
		{"another repository", cert("https://github.com/someone/homelab-wizard" + imageCheckWorkflow), false, false},
		{"another workflow", cert(home + "/.github/workflows/ci.yml@refs/heads/main"), false, false},
		{"two names", cert(home+releaseWorkflow, home+imageCheckWorkflow), false, false},
		{"none", cert(), false, false},
	} {
		if got := builtBy(c.leaf, attestedRepo, releaseWorkflow); got != c.release {
			t.Errorf("%s as an app build: %v", c.name, got)
		}
		if got := builtBy(c.leaf, attestedRepo, imageCheckWorkflow); got != c.check {
			t.Errorf("%s as the image check: %v", c.name, got)
		}
	}
	// A real, valid attestation of the release's is still not the image check's.
	raw := bundleJSON(t, attestedBundle(t))
	if _, err := verifySigned(raw, attestedRepo, imageCheckWorkflow, attestedName, attestedSHA); err == nil || !strings.Contains(err.Error(), "own workflow") {
		t.Errorf("the release's attestation as the image check's: %v", err)
	}
}

// A list that isn't signed, or is signed by the release's workflow, is not taken.
func TestImageCheckRefusesWhatItCantProve(t *testing.T) {
	fixture, _ := os.ReadFile("testdata/attestation-v0.28.10.json")
	signature, assets := "", ""
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/"+attestedRepo+"/releases/tags/image-check":
			_, _ = w.Write([]byte(`{"tag_name":"image-check","assets":[` + strings.ReplaceAll(assets, "HOST", srv.URL) + `]}`))
		case r.URL.Path == "/image-check.json":
			_, _ = w.Write([]byte(`{"version":1}`))
		case r.URL.Path == "/large":
			_, _ = w.Write(make([]byte, imageCheckMax+1))
		case strings.Contains(r.URL.Path, "/attestations/") && signature != "":
			_, _ = w.Write([]byte(signature))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	saved := API
	API = srv.URL
	defer func() { API = saved }()
	const listed = `{"name":"image-check.json","browser_download_url":"HOST/image-check.json"}`
	for _, c := range []struct{ name, repo, assets, signature, why string }{
		{"no repository", "", listed, "", "no repository"},
		{"no release", "someone/else", listed, "", "could not be read"},
		{"no file", attestedRepo, `{"name":"other.json"}`, "", "published"},
		{"a file that's gone", attestedRepo, `{"name":"image-check.json","browser_download_url":"HOST/gone"}`, "", "downloaded"},
		{"far too large", attestedRepo, `{"name":"image-check.json","browser_download_url":"HOST/large"}`, "", "too large"},
		{"unsigned", attestedRepo, listed, "", "signature could not be read"},
		{"no signature listed", attestedRepo, listed, `{"attestations":[]}`, "no signature"},
		{"signed as an app build", attestedRepo, listed, string(fixture), "own workflow"},
	} {
		assets, signature = c.assets, c.signature
		if data, err := ImageCheck(context.Background(), c.repo); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %q, %v; want an error saying %q", c.name, data, err, c.why)
		}
	}
}
