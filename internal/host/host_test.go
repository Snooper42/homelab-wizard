package host

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/docker"
)

func TestEveryProfileHasItsHints(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows", "plan9"} {
		p := For(goos)
		for name, v := range map[string]string{"Runtime": p.Runtime, "InstallRuntime": p.InstallRuntime, "StartRuntime": p.StartRuntime, "UpdateRuntime": p.UpdateRuntime, "MoreMemory": p.MoreMemory, "InstallOllama": p.InstallOllama} {
			if v == "" {
				t.Errorf("%s: %s is empty", goos, name)
			}
		}
		if supported := goos != "plan9"; p.Supported != supported || (supported && p.Scheduler == "") {
			t.Errorf("%s: supported %v, scheduler %q", goos, p.Supported, p.Scheduler)
		}
	}
}

func TestUnreachable(t *testing.T) {
	refused := errors.New("docker ps: permission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock")
	if got := For("linux").Unreachable(refused); !strings.Contains(got, "docker group") {
		t.Errorf("linux, refused: %s", got)
	}
	if got := For("linux").Unreachable(errors.New("docker ps: Cannot connect to the Docker daemon")); !strings.Contains(got, "is not running") {
		t.Errorf("linux, stopped: %s", got)
	}
	if got := For("darwin").Unreachable(refused); !strings.Contains(got, "is not running") {
		t.Errorf("darwin has no access step: %s", got)
	}
	// Open but frozen is not "not running": opening it again alone doesn't help.
	for goos, want := range map[string]string{"darwin": "OrbStack doesn't answer: quit it", "windows": "Docker Desktop doesn't answer: quit it", "linux": "systemctl restart docker"} {
		if got := For(goos).Unreachable(docker.ErrFrozen); !strings.Contains(got, want) || strings.Contains(got, "not running") {
			t.Errorf("%s, frozen: %s", goos, got)
		}
	}
}

func TestSteamOS(t *testing.T) {
	if !isSteamOS("NAME=\"SteamOS\"\nID=steamos\nID_LIKE=arch\n") || isSteamOS("ID=arch\n") || isSteamOS("ID_LIKE=steamos\n") {
		t.Error("isSteamOS")
	}
	p := SteamOS(For("linux"))
	if !p.SteamOS || !p.SelfInstall || p.Name != "SteamOS" || !strings.Contains(p.InstallRuntime, "Set up Docker for me") || p.StartRuntime != "systemctl --user start docker" {
		t.Errorf("%+v", p)
	}
}

// Keep … awake names each system's machine as its menu does, and says
// where that menu is.
func TestKeepAwakeItem(t *testing.T) {
	for goos, want := range map[string][2]string{
		"darwin":  {"Keep this Mac awake while plugged in", "the menu bar item's menu"},
		"windows": {"Keep this PC awake while plugged in", "the tray icon's menu"},
		"linux":   {"Keep this computer awake while plugged in", "the tray icon's menu"},
	} {
		if p := For(goos); p.KeepAwakeItem() != want[0] || p.TrayMenu() != want[1] {
			t.Errorf("%s: %q, %q", goos, p.KeepAwakeItem(), p.TrayMenu())
		}
	}
}

// DEV-11: Homebrew where its installer puts it (Apple silicon first), else
// on the PATH, and only on a Mac; with it, OrbStack's cask.
func TestBrew(t *testing.T) {
	noPath := func(string) (string, error) { return "", errors.New("not found") }
	at := func(have ...string) func(string) bool {
		return func(p string) bool { return slices.Contains(have, p) }
	}
	cases := []struct {
		goos, want string
		path       func(string) (string, error)
		exists     func(string) bool
	}{
		{"darwin", "/opt/homebrew/bin/brew", noPath, at("/opt/homebrew/bin/brew", "/usr/local/bin/brew")},
		{"darwin", "/usr/local/bin/brew", noPath, at("/usr/local/bin/brew")},
		{"darwin", "/Users/you/brew/bin/brew", func(string) (string, error) { return "/Users/you/brew/bin/brew", nil }, at()},
		{"darwin", "", noPath, at()},
		{"linux", "", func(string) (string, error) { return "/home/linuxbrew/.linuxbrew/bin/brew", nil }, at("/opt/homebrew/bin/brew")},
		{"windows", "", noPath, at()},
	}
	for _, c := range cases {
		if got := Brew(c.goos, c.path, c.exists); got != c.want {
			t.Errorf("%s: %q, want %q", c.goos, got, c.want)
		}
	}
	if got := For("darwin").InstallRuntimeArgs("/opt/homebrew/bin/brew"); strings.Join(got, " ") != "/opt/homebrew/bin/brew install --cask orbstack" {
		t.Errorf("the Mac's install: %v", got)
	}
	if For("darwin").InstallRuntimeArgs("") != nil || For("linux").InstallRuntimeArgs("/usr/bin/brew") != nil {
		t.Error("an install without Homebrew, or off a Mac")
	}
}
