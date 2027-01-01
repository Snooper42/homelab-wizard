package outside

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// What is brought over from Uptime Kuma is asked at once, so its row says how it is rather than "not checked".
func TestAddFoundAsksAtOnce(t *testing.T) {
	up := httptest.NewServer(http.NotFoundHandler())
	defer up.Close()
	ok := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer ok.Close()
	root := t.TempDir()
	if err := AddFound(context.Background(), root, nil); err == nil {
		t.Error("took none")
	}
	if err := AddFound(context.Background(), root, []Address{{Name: "Bad", Address: "ftp://x"}}); err == nil {
		t.Error("took a bad one")
	}
	if list, err := Addresses(root); err != nil || len(list) != 0 {
		t.Fatalf("kept %+v, %v", list, err)
	}
	if err := AddFound(context.Background(), root, []Address{{Name: "Blog", Address: ok.URL}, {Name: "Gone", Address: up.URL}}); err != nil {
		t.Fatal(err)
	}
	if list, err := Addresses(root); err != nil || len(list) != 2 {
		t.Fatalf("kept %+v, %v", list, err)
	}
	seen := lastSeen(root)
	if len(seen) != 2 {
		t.Fatalf("asked %+v, not both", seen)
	}
}

// An address's check is called what the household called it, in an alert; an app's keeps its name.
func TestCalled(t *testing.T) {
	for check, want := range map[string]string{CheckName("My router"): "My router", CheckName("NAS (old)"): "NAS (old)", "vikunja": "vikunja", "home only (Vikunja)": "home only (Vikunja)"} {
		if got := Called(check); got != want {
			t.Errorf("%q is called %q, not %q", check, got, want)
		}
	}
}

// Why an address doesn't answer is said in plain words, never the system's own.
func TestWhy(t *testing.T) {
	for want, err := range map[string]error{
		"":                                nil,
		"no device or site has that name": &net.DNSError{Err: "no such host", Name: "nas.local", IsNotFound: true},
		"no answer in time":               fmt.Errorf("dial: %w", context.DeadlineExceeded),
		"nothing answers on its port":     errors.New("dial tcp 192.168.1.5:445: connect: connection refused"),
		"no answer":                       errors.New("read: connection reset by peer"),
	} {
		if got := why(err); got != want {
			t.Errorf("%v: %q, not %q", err, got, want)
		}
	}
	if got := why(&net.DNSError{Err: "i/o timeout", IsTimeout: true}); got != "no answer in time" {
		t.Errorf("a slow name server: %q", got)
	}
}

// Names too long for Addresses are cut by letters, not bytes, and two cut alike still differ.
func TestKumaLongNames(t *testing.T) {
	long := strings.Repeat("é", maxName+5)
	first := shorten(long, maxName)
	if n := len([]rune(first)); n != maxName {
		t.Errorf("%d letters, not %d", n, maxName)
	}
	second := free(first, map[string]bool{strings.ToLower(first): true})
	if second == first || len([]rune(second)) > maxName || !strings.HasSuffix(second, " 2") {
		t.Errorf("the second is %q", second)
	}
}

// A list that can't be read is never written over: what was watched is still in it.
func TestDamagedAddressesAreKept(t *testing.T) {
	root := t.TempDir()
	if err := AddAddress(root, "Site", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(addressesFile(root), []byte(`{"addresses": [`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AddAddresses(root, []Address{{Name: "Other", Address: "https://example.org"}}); err == nil {
		t.Error("added to a list that can't be read")
	}
	if _, err := RemoveAddress(root, "Site"); err == nil {
		t.Error("removed from a list that can't be read")
	}
	if data, _ := os.ReadFile(addressesFile(root)); string(data) != `{"addresses": [` {
		t.Errorf("written over: %s", data)
	}
}
