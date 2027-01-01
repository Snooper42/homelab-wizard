package people

import (
	"slices"
	"testing"
	"time"
)

func TestArgs(t *testing.T) {
	for _, tc := range []struct {
		action, email string
		picks         []string
		want          []string
	}{
		{"add", "anna@example.com", []string{"mealie", "jellyfin"}, []string{"person", "add", "anna", "--email", "anna@example.com", "--apps", "mealie,jellyfin", "--apply"}},
		{"add", "", nil, []string{"person", "add", "anna", "--apply"}},
		{"add", "", []string{"mealie", "until=7d"}, []string{"person", "add", "anna", "--until", "7d", "--apps", "mealie", "--apply"}},
		{"welcome", "", nil, []string{"person", "welcome", "anna"}},
		{"remove", "", nil, []string{"person", "remove", "anna", "--apply"}},
		{"apps", "", nil, []string{"person", "apps", "anna", "--all"}},
		{"apps", "", []string{"mealie"}, []string{"person", "apps", "anna", "mealie"}},
		{"until", "", []string{"7d"}, []string{"person", "until", "anna", "7d"}},
		{"share", "", nil, []string{"person", "share", "anna", "none"}},
		{"share", "", []string{"bills", "budgets"}, []string{"person", "share", "anna", "bills,budgets"}},
	} {
		if got, err := Args(tc.action, "anna", tc.email, tc.picks); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s %v: %v %v", tc.action, tc.picks, got, err)
		}
	}
	for name, bad := range map[string][3]string{"a flag for a name": {"remove", "--delete-finances", ""}, "a flag for an address": {"add", "anna", "--admin"}, "another command": {"list", "anna", ""}, "nobody": {"add", " ", ""}} {
		if got, err := Args(bad[0], bad[1], bad[2], nil); err == nil {
			t.Errorf("%s: %v", name, got)
		}
	}
	if got, err := Args("apps", "anna", "", []string{"--all"}); err == nil {
		t.Errorf("a flag for an app: %v", got)
	}
}

func TestMember(t *testing.T) {
	root := t.TempDir()
	if err := Save(Path(root), []Person{{Username: "anna", Name: "Anna"}, {Username: "lee", Name: "Lee", Removed: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	if p, err := Member(root, "anna"); err != nil || p.Name != "Anna" {
		t.Errorf("Anna: %+v %v", p, err)
	}
	for _, who := range []string{"lee", "sam", "", "../anna"} {
		if p, err := Member(root, who); err == nil {
			t.Errorf("%q: %+v", who, p)
		}
	}
}
