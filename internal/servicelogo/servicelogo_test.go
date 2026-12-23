package servicelogo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/savings"
	"github.com/Snooper42/homelab-wizard/internal/sitelogo"
)

// home is a homelab folder with the repository's docs/Savings.md, the services Subscriptions names.
func home(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "Savings.md"))
	if err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	if err := os.WriteFile(filepath.Join(root, "docs", "Savings.md"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func logo(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 96, 96))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

// fake answers for Logo.dev: each round's asks, and a logo for the ones in found.
type fake struct {
	mu      sync.Mutex
	rounds  [][]sitelogo.Ask
	found   map[string]string
	stopped string
}

func (f *fake) lookUp(_ context.Context, _ string, asks []sitelogo.Ask) sitelogo.Looked {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rounds = append(f.rounds, asks)
	out := sitelogo.Looked{Stopped: f.stopped}
	for _, a := range asks {
		if f.stopped != "" {
			break
		}
		out.Asked = append(out.Asked, a.Key)
		if img, ok := f.found[a.Site]; ok {
			if out.Found == nil {
				out.Found = map[string]string{}
			}
			out.Found[a.Key] = img
		}
	}
	return out
}

func (f *fake) asked() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.rounds) }

func answer(t *testing.T, f *fake) {
	t.Helper()
	was := lookUp
	lookUp = f.lookUp
	t.Cleanup(func() { lookUp = was })
}

// settled is Get once its round is done.
func settled(t *testing.T, root, token string) Logos {
	t.Helper()
	for range 200 {
		if l := Get(root, token); !l.Finding {
			return l
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the round never ended")
	return Logos{}
}

// Without the household's key nothing is asked of anyone, and nothing is written.
func TestNothingIsAskedWithoutTheKey(t *testing.T) {
	root, f := home(t), &fake{}
	answer(t, f)
	if l := Get(root, "  "); l.On || l.Finding || len(l.Logos) != 0 {
		t.Fatalf("got %+v", l)
	}
	time.Sleep(50 * time.Millisecond)
	if f.asked() != 0 {
		t.Fatal("asked without the key")
	}
	if _, err := os.Stat(Path(root)); err == nil {
		t.Fatal("a record was written without the key")
	}
}

// With the key, each service is asked once by its website, and what's found is kept and there at once next time.
func TestEachServiceIsAskedOnceAndKept(t *testing.T) {
	root := home(t)
	f := &fake{found: map[string]string{"hulu.com": logo(t), "ynab.com": logo(t), "netflix.com": "data:image/png;base64,bm90IGEgcGljdHVyZQ=="}}
	answer(t, f)
	if l := Get(root, "pk_test"); !l.On || !l.Finding {
		t.Fatalf("the first look: %+v", l)
	}
	l := settled(t, root, "pk_test")
	if l.Logos["Hulu (No Ads)"] == "" || l.Logos["YNAB"] == "" || len(l.Logos) != 2 {
		t.Fatalf("kept %v (not a picture is not kept)", keys(l.Logos))
	}
	if f.asked() != 1 {
		t.Fatalf("%d rounds, want 1", f.asked())
	}
	rows, _ := savings.Load(root)
	sites := map[string]bool{}
	for _, a := range f.rounds[0] {
		if a.Site == "" || a.Site != savings.Site(a.Key) || strings.ContainsAny(a.Site, "/?@ ") {
			t.Errorf("asked %+v, want only its website's name", a)
		}
		sites[a.Key] = true
	}
	for _, r := range rows {
		if !sites[r.Replaces] {
			t.Errorf("%s was not asked", r.Replaces)
		}
	}
	// Found or not, nothing is asked again.
	for range 3 {
		Get(root, "pk_test")
	}
	time.Sleep(50 * time.Millisecond)
	if f.asked() != 1 {
		t.Fatalf("asked again: %d rounds", f.asked())
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(Path(root)); err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("the record: %v %v", fi, err)
		}
	}
	if data, _ := os.ReadFile(Path(root)); strings.Contains(string(data), "pk_test") {
		t.Fatal("the key is in the record")
	}
}

// A logo kept from before they were asked larger is asked once more, and stays when there's no larger one; a service
// Logo.dev had none for is not asked again.
func TestASmallerLogoIsAskedOnceMore(t *testing.T) {
	root := home(t)
	old := logo(t)
	rows, _ := savings.Load(root)
	var all []string
	for _, r := range rows {
		all = append(all, r.Replaces)
	}
	data, _ := json.Marshal(Kept{Logos: map[string]string{"Hulu (No Ads)": old, "YNAB": old}, Asked: all})
	_ = os.MkdirAll(filepath.Dir(Path(root)), 0o755)
	if err := os.WriteFile(Path(root), data, 0o600); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, side, side))); err != nil {
		t.Fatal(err)
	}
	larger := "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
	f := &fake{found: map[string]string{"hulu.com": larger}}
	answer(t, f)
	Get(root, "pk_test")
	l := settled(t, root, "pk_test")
	if len(f.rounds[0]) != 2 {
		t.Fatalf("asked %+v, want the two kept small", f.rounds[0])
	}
	if l.Logos["Hulu (No Ads)"] != larger || l.Logos["YNAB"] != old {
		t.Fatal("want Hulu's larger one, and YNAB's as it was")
	}
	Get(root, "pk_test")
	time.Sleep(50 * time.Millisecond)
	if f.asked() != 1 {
		t.Fatalf("asked again: %d rounds", f.asked())
	}
}

// The key refused, or Logo.dev asking to wait: nothing more is asked, and the page is told why.
func TestARoundStoppedAsksNothingMore(t *testing.T) {
	root := filepath.Join(home(t))
	f := &fake{stopped: "Logo.dev refused the key in Settings (LOGO_DEV_TOKEN)"}
	answer(t, f)
	Get(root, "pk_bad")
	l := settled(t, root, "pk_bad")
	if !strings.Contains(l.Stopped, "refused") || strings.Contains(l.Stopped, "pk_bad") {
		t.Fatalf("stopped: %q", l.Stopped)
	}
	Get(root, "pk_bad")
	time.Sleep(50 * time.Millisecond)
	if f.asked() != 1 {
		t.Fatalf("asked again after a refusal: %d rounds", f.asked())
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// A look that comes as a round ends sees what the round kept: the record is read under the same lock the round
// clears its Finding under, so it is never read before the round's save and judged after it (CI on Windows, Dec 4:
// "2 rounds, want 1", every service asked again).
func TestALookAsARoundEndsSeesWhatItKept(t *testing.T) {
	root := home(t)
	f := &fake{found: map[string]string{"hulu.com": logo(t)}}
	answer(t, f)
	k := Load(root)
	asks := Asks(root, k)
	if len(asks) == 0 {
		t.Fatal("nothing to ask in the test's record")
	}
	mu.Lock()
	running[root] = true // a round is finishing
	looked := make(chan Logos)
	go func() { looked <- Get(root, "pk_test") }()
	time.Sleep(50 * time.Millisecond) // the look has started, and waits for the lock
	keys := make([]string, len(asks))
	for i, a := range asks {
		keys[i] = a.Key
	}
	if err := keep(root, nil, keys); err != nil { // the round's save, then its end
		mu.Unlock()
		t.Fatal(err)
	}
	running[root] = false
	mu.Unlock()
	if l := <-looked; l.Finding {
		t.Errorf("a look as the round ended started another: %+v", l)
	}
	time.Sleep(50 * time.Millisecond)
	if f.asked() != 0 {
		t.Fatalf("%d rounds after the round ended, want 0: everything asked again", f.asked())
	}
}
