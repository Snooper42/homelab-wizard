package finance

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// What the logo service found is kept in the plan as read now, not as the
// page had it: a change saved meanwhile stays; an image the household has
// is never replaced; every key asked is kept once, so it isn't asked again.
func TestKeepLogos(t *testing.T) {
	path := filepath.Join(t.TempDir(), "finance.json")
	mine, found := pngURL(t, 96, 96), pngURL(t, 64, 64)
	p := household()
	p.Logos = map[string]string{"chase": mine}
	p.LogosAsked = []string{"name:mom"}
	if _, err := Save(path, p); err != nil {
		t.Fatal(err)
	}
	// Another device saves after the page read the plan.
	q, _ := Load(path)
	q.Cushion = 777
	if _, err := Save(path, q); err != nil {
		t.Fatal(err)
	}

	got, err := KeepLogos(path, map[string]string{"chase": found, "name:publix": found, "name:bad": "javascript:alert(1)", " ": found},
		[]string{"chase", "name:publix", "name:bad", "name:mom", "name:blue bottle", ""})
	if err != nil {
		t.Fatal(err)
	}
	back, _ := Load(path)
	for _, x := range []Plan{got, back} {
		if x.Cushion != 777 {
			t.Errorf("the change saved meanwhile was lost: cushion %v", x.Cushion)
		}
		if x.Logos["chase"] != mine || x.Logos["name:publix"] != found || len(x.Logos) != 2 {
			t.Errorf("logos %v", keys(x.Logos))
		}
		if s := strings.Join(x.LogosAsked, "|"); s != "name:mom|chase|name:publix|name:bad|name:blue bottle" {
			t.Errorf("asked %q", s)
		}
	}

	// Nothing new: nothing written.
	before, _ := Load(path)
	again, err := KeepLogos(path, map[string]string{"name:publix": mine}, []string{"name:mom"})
	if err != nil || again.Rev != before.Rev {
		t.Errorf("saved with nothing new (%v)", err)
	}
	if back, _ := Load(path); back.Logos["name:publix"] != found {
		t.Error("a logo already kept was replaced")
	}
}

// LogosAsked keeps each key once, no blank, and the newest MaxLogosAsked.
func TestKeptAsked(t *testing.T) {
	if got := keptAsked([]string{" a ", "", "b", "a", strings.Repeat("x", 201)}); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("got %q", got)
	}
	many := make([]string, MaxLogosAsked+3)
	for i := range many {
		many[i] = "k" + strings.Repeat("1", i%7) + string(rune('a'+i%26)) + string(rune(0x100+i))
	}
	got := keptAsked(many)
	if len(got) != MaxLogosAsked || got[0] != many[3] {
		t.Errorf("kept %d from %q", len(got), got[0])
	}
	if keptAsked(nil) != nil {
		t.Error("none should be nil")
	}
}
