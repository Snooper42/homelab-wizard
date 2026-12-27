package selfupdate

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	files := map[string]bool{}
	exists := func(p string) bool { return files[p] }
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }
	check := func(goos, exe string, want Installed) {
		t.Helper()
		if got := detect(goos, exe, getenv, exists); got != want {
			t.Errorf("%s %s: got %+v, want %+v", goos, exe, got, want)
		}
	}
	check("darwin", "/Applications/Homelab Wizard.app/Contents/MacOS/homelab-wizard", Installed{KindMac, "/Applications/Homelab Wizard.app"})
	check("darwin", "/tmp/homelab-wizard", Installed{})

	files[`C:\Program Files\Homelab\Homelab Wizard\uninstall.exe`] = true
	check("windows", `C:\Program Files\Homelab\Homelab Wizard\homelab-wizard.exe`, Installed{KindWindows, `C:\Program Files\Homelab\Homelab Wizard`})
	files[`D:\Apps\Homelab\homelab.exe`] = true
	check("windows", `D:\Apps\Homelab\homelab-wizard.exe`, Installed{KindWindowsPortable, `D:\Apps\Homelab`})
	check("windows", `D:\Downloads\homelab-wizard.exe`, Installed{})

	check("linux", "/home/me/dev/homelab-wizard", Installed{})
	files["/usr/bin/rpm"] = true
	check("linux", packageProgram, Installed{KindRPM, packageProgram})
	files["/usr/bin/pacman"] = true
	check("linux", packageProgram, Installed{KindArch, packageProgram})
	files["/var/lib/dpkg/info/homelab-wizard.list"] = true
	check("linux", packageProgram, Installed{KindDeb, packageProgram})
	env["APPIMAGE"] = "/home/deck/Applications/Homelab-Wizard-x86_64.AppImage"
	check("linux", "/tmp/.mount_Homela1/usr/bin/homelab-wizard", Installed{KindAppImage, env["APPIMAGE"]})
}

func TestAssetFor(t *testing.T) {
	var r Release
	for _, n := range []string{"Homelab-Wizard-macOS.dmg", "Homelab-Wizard-Windows-Setup.exe", "Homelab-Wizard-Windows-portable.zip", "Homelab-Wizard-Windows-ARM64-portable.zip",
		"Homelab-Wizard-x86_64.AppImage", "homelab-wizard_0.1.0-alpha_amd64.deb", "homelab-wizard-0.1.0-alpha-1.x86_64.rpm", "homelab-wizard-0.1.0-alpha-1-x86_64.pkg.tar.zst",
		"homelab-wizard-linux-amd64.tar.gz", "homelab-linux-amd64"} {
		r.Assets = append(r.Assets, Asset{Name: n, URL: "https://dl/" + n})
	}
	for _, c := range []struct{ kind, arch, want string }{
		{KindMac, "arm64", "Homelab-Wizard-macOS.dmg"},
		// The installer's folder takes the portable build's files.
		{KindWindows, "arm64", "Homelab-Wizard-Windows-ARM64-portable.zip"},
		{KindWindows, "amd64", "Homelab-Wizard-Windows-portable.zip"},
		{KindWindowsPortable, "amd64", "Homelab-Wizard-Windows-portable.zip"},
		{KindWindowsPortable, "arm64", "Homelab-Wizard-Windows-ARM64-portable.zip"},
		{KindAppImage, "amd64", "Homelab-Wizard-x86_64.AppImage"},
		{KindDeb, "amd64", "homelab-wizard_0.1.0-alpha_amd64.deb"},
		{KindRPM, "amd64", "homelab-wizard-0.1.0-alpha-1.x86_64.rpm"},
		{KindArch, "amd64", "homelab-wizard-0.1.0-alpha-1-x86_64.pkg.tar.zst"},
		{KindDeb, "arm64", ""},
		{"", "amd64", ""},
	} {
		a, ok := Installed{Kind: c.kind}.assetFor(r, c.arch)
		if a.Name != c.want || ok != (c.want != "") {
			t.Errorf("%s/%s: got %q (%v), want %q", c.kind, c.arch, a.Name, ok, c.want)
		}
	}
	// A Mac takes its own processor's build, with Python in it, where the release has one.
	own := Release{Assets: append(slices.Clone(r.Assets), Asset{Name: "Homelab-Wizard-macOS-Intel.dmg"}, Asset{Name: "Homelab-Wizard-macOS-Apple-Silicon.dmg"})}
	for arch, want := range map[string]string{"arm64": "Homelab-Wizard-macOS-Apple-Silicon.dmg", "amd64": "Homelab-Wizard-macOS-Intel.dmg"} {
		if a, ok := (Installed{Kind: KindMac}).assetFor(own, arch); !ok || a.Name != want {
			t.Errorf("a Mac on %s: %q", arch, a.Name)
		}
	}
	// A release with only the installer still updates the installer's
	// folder, with it.
	only := Release{Assets: []Asset{{Name: "Homelab-Wizard-Windows-Setup.exe"}}}
	if a, ok := (Installed{Kind: KindWindows}).assetFor(only, "amd64"); !ok || a.Name != "Homelab-Wizard-Windows-Setup.exe" {
		t.Errorf("installer only: %q %v", a.Name, ok)
	}
	if _, ok := (Installed{Kind: KindWindowsPortable}).assetFor(only, "amd64"); ok {
		t.Error("the portable folder took the installer")
	}
	if (Installed{Kind: KindAppImage}).AsksPermission() || !(Installed{Kind: KindDeb}).AsksPermission() || !(Installed{Kind: KindWindows}).AsksPermission() {
		t.Error("AsksPermission")
	}
}

// The Linux helper runs as sh -c with its own text on the command line, so
// a pgrep or pkill pattern that matches that text stops the helper itself.
func TestSwapLinuxScriptDoesNotMatchItself(t *testing.T) {
	for _, line := range strings.Split(swapLinuxScript, "\n") {
		for _, cmd := range []string{"pgrep -f ", "pkill -f "} {
			i := strings.Index(line, cmd)
			if i < 0 {
				continue
			}
			pat := strings.Trim(strings.Fields(line[i+len(cmd):])[0], `"`)
			re, err := regexp.Compile(pat)
			if err != nil {
				t.Fatalf("%s: %v", pat, err)
			}
			if re.MatchString(swapLinuxScript) {
				t.Errorf("%s%q matches the script's own text, so it would stop the helper", cmd, pat)
			}
			if !re.MatchString("/usr/bin/homelab-wizard --tray") {
				t.Errorf("%q does not match the tray item", pat)
			}
		}
	}
}
