package companion

import "testing"

func TestHostOnlyNamesTheHostsOwnComputer(t *testing.T) {
	for goos, want := range map[string]string{"darwin": "Only on the Mac", "windows": "Only on the PC", "linux": "Only on the computer", "": "Only on the computer"} {
		if got := HostOnly(goos); got != want {
			t.Errorf("%q: %q, want %q", goos, got, want)
		}
	}
}
