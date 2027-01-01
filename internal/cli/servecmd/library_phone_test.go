package servecmd

import (
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
)

// The iPhone's Library looks and changes nothing: no call of it changes a file, and each keeps Library's own rule
// (https only, never a wall screen, never a household member's phone).
func TestLibraryOnAPhoneOnlyLooks(t *testing.T) {
	h := &Cmd{Homelab: &cli.Homelab{Root: t.TempDir()}}
	phone := h.PhoneMethods()
	want := map[string]bool{"TidyUp": true, "TidyNewest": true, "TidyItems": true, "TidyItem": true, "TidyItemCovers": true}
	for name := range want {
		m, ok := phone[name]
		if !ok || m.Call == nil || m.Change || m.Member || !m.Private {
			t.Errorf("%s on a phone: there %v, change %v, member %v, private %v; want a private look for the owner's phones", name, ok, m.Change, m.Member, m.Private)
		}
	}
	for name := range phone {
		if strings.HasPrefix(name, "Tidy") && !want[name] {
			t.Errorf("%s is a phone call: Library on the iPhone only looks, so what changes files stays with the computer's own screens", name)
		}
	}
	for name, change := range map[string]bool{"Requests": false, "RequestsFind": false, "RequestsPoster": false, "RequestsAsk": true, "RequestsRemove": true, "RequestsLook": true,
		"RequestsTop": false, "RequestsAddList": true, "RequestsListDo": true, "RequestsLookMissing": true, "RequestsLookForAll": true} {
		if m, ok := phone[name]; !ok || m.Change != change || m.Member || !m.Private {
			t.Errorf("%s on a phone: there %v, change %v, member %v, private %v", name, ok, m.Change, m.Member, m.Private)
		}
	}
	for _, on := range append(append([]string{}, companion.OnlyOnHost...), "TidyRun") {
		if _, ok := h.phoneLibrary()[on]; ok {
			t.Errorf("%s is the computer's own", on)
		}
	}
}
