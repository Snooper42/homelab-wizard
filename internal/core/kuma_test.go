package core

import "testing"

// The homelab's own apps are known by their container, their address on the
// domain, and their port on this machine; nothing else is.
func TestOwnPlaces(t *testing.T) {
	root := homelab(t, "HOMELAB_DOMAIN=example.com\nADGUARD_PORT=3999\n")
	mine, err := ownPlaces(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		host string
		port int
		want bool
	}{
		{"vaultwarden", 80, true}, {"passwords.example.com", 0, true}, {"localhost", 3001, true}, {"localhost", 3999, true}, {"localhost", 8096, true},
		{"localhost", 0, false}, {"localhost", 9999, false}, {"blog.example.com", 0, false}, {"192.168.1.1", 3001, false}, {"passwords.example.org", 0, false},
	} {
		if got := mine(c.host, c.port); got != c.want {
			t.Errorf("%s:%d: %v", c.host, c.port, got)
		}
	}
}
