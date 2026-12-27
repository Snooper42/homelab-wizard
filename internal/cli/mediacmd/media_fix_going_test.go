package mediacmd

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// How far Fix all is can be read by a window or device that didn't start it.
func TestFixAllWritesDownHowFarItIs(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "compose.yaml"), []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, err := newCmd(&ui.UI{Out: io.Discard}, root)
	if err != nil {
		t.Fatal(err)
	}
	x := &fixer{h: h, out: io.Discard, events: true}
	x.going.Action = "all"
	x.going.Found = []library.FixFound{{ID: "films-names", Kind: "movies", N: 3}, {ID: "albums", Kind: "music", N: 9}}
	going := func() library.FixGoing {
		t.Helper()
		st := library.LoadFix(root)
		if st.Now == nil {
			t.Fatal("nothing was written down")
		}
		return st.Now.FixGoing
	}
	x.say(fixEvent{ID: "films-names", Kind: "movies", State: "looking"})
	x.say(fixEvent{ID: "albums", Kind: "music", State: "running"})
	if g := going(); g.Action != "all" || len(g.Found) != 2 || g.Parts["films-names"].State != "looked" || g.Parts["albums"].State != "running" {
		t.Errorf("%+v", g)
	}
	// A count is written now and then, not each time; the end of a part at once.
	x.say(fixEvent{ID: "albums", Kind: "music", State: "running", Done: 1, Of: 9})
	if g := going(); g.Parts["albums"].Done != 0 {
		t.Errorf("each count was written: %+v", g)
	}
	x.kept = time.Now().Add(-fixKeep)
	x.say(fixEvent{ID: "albums", Kind: "music", State: "running", Done: 5, Of: 9})
	if g := going(); g.Parts["albums"].Done != 5 || g.Parts["albums"].Of != 9 {
		t.Errorf("its count: %+v", g)
	}
	x.say(fixEvent{ID: "albums", Kind: "music", State: "done", Done: 9})
	if g := going(); g.Parts["albums"].State != "done" {
		t.Errorf("its end: %+v", g)
	}
	x.now("")
	if st := library.LoadFix(root); st.Now != nil {
		t.Errorf("it is over: %+v", st.Now)
	}
}
