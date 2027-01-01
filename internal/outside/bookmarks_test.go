package outside

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFromHomepage(t *testing.T) {
	file := filepath.Join(t.TempDir(), "bookmarks.yaml")
	if k, err := FromHomepage(file, nil); err != nil || len(k.Found) != 0 {
		t.Fatalf("none yet: %+v %v", k, err)
	}
	write(t, file, `---
- Developer:
    - Github:
        - abbr: GH
          href: https://github.com/
- Family:
    - School:
        - abbr: SC
          href: https://example.org/calendar?class=3
    - Bank:
        - icon: bank.png
          href: https://bank.example.com
    - school:
        - href: https://example.org/other
    - Router:
        - href: http://192.168.1.1/
    - Odd:
        - href: javascript:alert(1)
    - Login:
        - href: https://me:secret@example.org
`)
	k, err := FromHomepage(file, []Address{{Name: "My router", Address: "http://192.168.1.1"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []Address{{Name: "School", Address: "https://example.org/calendar?class=3", Quiet: true}, {Name: "Bank", Address: "https://bank.example.com", Quiet: true}}
	if !slices.Equal(k.Found, want) || k.Already != 1 || !slices.Equal(k.Left, []string{"school", "Odd", "Login"}) {
		t.Errorf("read: %+v", k)
	}
	if err := AddAddresses(t.TempDir(), k.Found); err != nil {
		t.Errorf("what was found can't be added: %v", err)
	}
	write(t, file, "- Family: https://me:secret@example.org\n")
	if _, err := FromHomepage(file, nil); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("a file that isn't one: %v", err)
	}
}
