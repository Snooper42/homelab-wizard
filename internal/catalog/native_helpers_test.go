package catalog

import (
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/compose"
)

// The homelab's own player is no app: no list, name or count of apps has it. What makes addresses finds it while it is
// turned on, on the port its setting says, and never for the internet.
func TestAHelperIsNoApp(t *testing.T) {
	c, err := Load("../..")
	if err != nil {
		t.Fatal(err)
	}
	const id = "homelab-stream"
	if _, ok := c.Get(id); ok {
		t.Error("it can be asked for as an app")
	}
	for _, a := range c.Apps {
		if a.ID == id || a.Subdomain() == "stream" {
			t.Errorf("the apps list %s", a.ID)
		}
	}
	for _, tc := range []struct {
		env  map[string]string
		on   bool
		port int
	}{
		{nil, false, 8098},
		{map[string]string{"STREAM": "off"}, false, 8098},
		{map[string]string{"STREAM": "On "}, true, 8098},
		{map[string]string{"STREAM": "on", "STREAM_PORT": "9123"}, true, 9123},
		{map[string]string{"STREAM": "on", "STREAM_PORT": "80"}, true, 8098},
		{map[string]string{"STREAM": "on", "STREAM_PORT": "x"}, true, 8098},
	} {
		lookup := compose.MapLookup(tc.env)
		on, off := c.HelpersOn(lookup), c.HelpersOff(lookup)
		if len(on)+len(off) != 1 || (len(on) == 1) != tc.on {
			t.Errorf("%v: %d on, %d off", tc.env, len(on), len(off))
			continue
		}
		a := append(on, off...)[0]
		if a.Native().Port != tc.port || a.WebContainerPort(lookup) != tc.port || a.Public() || !a.OnDomain() {
			t.Errorf("%v: port %d and %d, public %v", tc.env, a.Native().Port, a.WebContainerPort(lookup), a.Public())
		}
	}
	if a, ok := c.Helper(id, compose.MapLookup(nil)); !ok || a.Native().Port != 8098 {
		t.Error("its own port was changed by a setting read earlier")
	}
}
