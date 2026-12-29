package selfupdate

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/schedule"
)

// serve serves files at /dl/<name> and returns a release that lists
// them with their checksums; sums replaces a file's checksum.
func serve(t *testing.T, files map[string][]byte, sums map[string]string) Release {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[strings.TrimPrefix(r.URL.Path, "/dl/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	rel := Release{Repo: "o/r"}
	attested := map[string]string{}
	for name, body := range files {
		sum := sha256.Sum256(body)
		attested[name] = hex.EncodeToString(sum[:])
	}
	// The build provenance vouches for the files served, as they are (N29).
	old := Provenance
	Provenance = func(_ context.Context, repo, name, sha string) error {
		if repo != "o/r" || attested[name] == "" || !strings.EqualFold(attested[name], sha) {
			return errors.New("no build provenance for " + name)
		}
		return nil
	}
	t.Cleanup(func() { Provenance = old })
	for name, body := range files {
		sum := sha256.Sum256(body)
		a := Asset{Name: name, URL: srv.URL + "/dl/" + name, SHA256: hex.EncodeToString(sum[:])}
		if s, ok := sums[name]; ok {
			a.SHA256 = s
		}
		rel.Assets = append(rel.Assets, a)
	}
	return rel
}

func installedAs(t *testing.T, in Installed) {
	t.Helper()
	old := Current
	Current = func() Installed { return in }
	t.Cleanup(func() { Current = old })
}

// catch replaces start, so a test sees the helper's command without running it.
func catch(t *testing.T) *[]*exec.Cmd {
	t.Helper()
	var got []*exec.Cmd
	old := StartHelper
	StartHelper = func(c *exec.Cmd) error { got = append(got, c); return nil }
	t.Cleanup(func() { StartHelper = old })
	return &got
}

// gone is the process ID of a program that has already quit, for a helper
// that waits for the app to quit.
func gone(t *testing.T) string {
	t.Helper()
	c := exec.Command(os.Args[0], "-test.run=^$")
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	return strconv.Itoa(c.ProcessState.Pid())
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if ok() {
			return
		}
	}
	// The helper's log has a line, with its time, for each step it got to,
	// so a slow runner's failure says which step held it.
	t.Fatalf("timed out waiting for %s; the helper's log:\n%s", what, read(LogPath()))
}

func read(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// The portable Windows build has a download for both kinds of processor,
// so these tests mean the same on every runner.
func portable() string {
	if runtime.GOARCH == "arm64" {
		return "Homelab-Wizard-Windows-ARM64-portable.zip"
	}
	return "Homelab-Wizard-Windows-portable.zip"
}

func TestStage(t *testing.T) {
	ctx := context.Background()
	rel := serve(t, map[string][]byte{portable(): []byte("the new build")}, nil)
	dir := filepath.Join(t.TempDir(), "update")

	installedAs(t, Installed{})
	if CanInstall(rel) {
		t.Error("a copy that cannot replace itself was offered the install")
	}
	if _, err := Stage(ctx, rel, dir, nil); err == nil || !strings.Contains(err.Error(), "cannot replace itself") {
		t.Fatalf("a local build: %v", err)
	}

	installedAs(t, Installed{Kind: KindWindowsPortable, Path: `D:\Apps\Homelab`})
	if !CanInstall(rel) {
		t.Fatal("the portable build was not offered")
	}
	if _, err := Stage(ctx, Release{}, dir, nil); err == nil || !strings.Contains(err.Error(), "no download for this system") {
		t.Fatalf("a release without this system's build: %v", err)
	}
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "left over"), []byte("x"), 0o644)
	var heard [][2]int64
	file, err := Stage(ctx, rel, dir, func(done, total int64) { heard = append(heard, [2]int64{done, total}) })
	if err != nil {
		t.Fatal(err)
	}
	if n := int64(len("the new build")); len(heard) == 0 || heard[len(heard)-1] != [2]int64{n, n} {
		t.Errorf("the download's progress: %v", heard)
	}
	if file != filepath.Join(dir, portable()) || read(file) != "the new build" {
		t.Fatalf("staged %s: %q", file, read(file))
	}
	if _, err := os.Stat(filepath.Join(dir, "left over")); err == nil {
		t.Error("the folder was not emptied first")
	}

	bad := serve(t, map[string][]byte{portable(): []byte("tampered")}, map[string]string{portable(): strings.Repeat("0", 64)})
	if _, err := Stage(ctx, bad, dir, nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("a download that does not match: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, portable())); err == nil {
		t.Error("a download that does not match was kept")
	}

	missing := rel
	missing.Assets = []Asset{{Name: portable(), URL: rel.Assets[0].URL + "-gone", SHA256: "00"}}
	if _, err := Stage(ctx, missing, dir, nil); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("a download that is gone: %v", err)
	}
}

func TestInstall(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", cache)
	t.Setenv("LocalAppData", cache)
	if !strings.HasPrefix(StageDir(), cache) || filepath.Base(StageDir()) != "update" {
		t.Fatalf("stage folder %s, outside the cache %s", StageDir(), cache)
	}
	rel := serve(t, map[string][]byte{portable(): []byte("zip")}, nil)
	installedAs(t, Installed{Kind: KindWindowsPortable, Path: `D:\Apps\Homelab`})
	got := catch(t)
	if err := Install(context.Background(), rel, nil); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 1 {
		t.Fatalf("started %d helpers", len(*got))
	}
	args := (*got)[0].Args
	staged := filepath.Join(StageDir(), portable())
	for _, want := range []string{"powershell.exe", "-AppPid", "-Staged", staged, "windows-portable", "-Reopen"} {
		if !slices.Contains(args, want) {
			t.Errorf("helper %q has no %q", args, want)
		}
	}
	if read(staged) != "zip" || !strings.Contains(read(filepath.Join(StageDir(), "swap.ps1")), "ZipFileExtensions]::ExtractToFile") {
		t.Error("the download or the helper's script is not beside it")
	}
}

func TestSwap(t *testing.T) {
	got := catch(t)
	dir := t.TempDir()
	staged := filepath.Join(dir, "new")

	installedAs(t, Installed{})
	if err := Swap(staged, true); err == nil {
		t.Error("a copy that cannot replace itself started a helper")
	}

	installedAs(t, Installed{Kind: KindMac, Path: "/Applications/Homelab Wizard.app"})
	if err := Swap(staged, true); err != nil {
		t.Fatal(err)
	}
	installedAs(t, Installed{Kind: KindAppImage, Path: "/home/deck/Applications/Homelab-Wizard-x86_64.AppImage"})
	if err := Swap(staged, false); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 2 {
		t.Fatalf("started %d helpers", len(*got))
	}
	mac, linux := (*got)[0].Args, (*got)[1].Args
	if mac[2] != swapScript || !slices.Equal(mac[5:], []string{"/Applications/Homelab Wizard.app", staged, "1", LogPath()}) {
		t.Errorf("the Mac helper: %q", mac[3:])
	}
	if linux[2] != swapLinuxScript || !slices.Equal(linux[5:], []string{"/home/deck/Applications/Homelab-Wizard-x86_64.AppImage", staged, "0", "", LogPath()}) {
		t.Errorf("the AppImage helper: %q", linux[3:])
	}

	// A package goes in through pkexec, which asks for the password; without
	// it, the app says what to do instead.
	t.Setenv("PATH", dir)
	installedAs(t, Installed{Kind: KindDeb, Path: packageProgram})
	if err := Swap(staged, true); err == nil || !strings.Contains(err.Error(), "pkexec") {
		t.Fatalf("no pkexec: %v", err)
	}
	pkexec := filepath.Join(dir, "pkexec")
	if runtime.GOOS == "windows" {
		pkexec += ".exe"
	}
	os.WriteFile(pkexec, nil, 0o755)
	for kind, want := range map[string]string{KindDeb: "apt-get install", KindRPM: "rpm -U", KindArch: "pacman -U"} {
		*got = nil
		installedAs(t, Installed{Kind: kind, Path: packageProgram})
		if err := Swap(staged, true); err != nil {
			t.Fatal(err)
		}
		if args := (*got)[0].Args; !strings.HasPrefix(args[len(args)-2], want) {
			t.Errorf("%s installs with %q", kind, args[len(args)-2])
		}
	}
}

// stubs puts programs first on PATH that stand in for the ones a helper
// must not run for real in a test: stopping a running tray item, opening
// an app.
func stubs(t *testing.T, names ...string) {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// The helpers themselves, run for real where they run: the AppImage one
// and the Mac one under sh, the portable Windows one under PowerShell.
func TestSwapLinuxScriptPutsTheAppImageInPlace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Linux helper is a shell script; TestSwapWindowsScriptUnpacksThePortableBuild runs Windows's")
	}
	stubs(t, "pgrep", "pkill")
	dir := t.TempDir()
	app, staged := filepath.Join(dir, "Homelab-Wizard-x86_64.AppImage"), filepath.Join(dir, "update", "new.AppImage")
	os.WriteFile(app, []byte("old"), 0o755)
	os.MkdirAll(filepath.Dir(staged), 0o755)
	os.WriteFile(staged, []byte("new"), 0o644)
	if err := swapLinux(Installed{Kind: KindAppImage, Path: app}, gone(t), staged, "0"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the new AppImage", func() bool {
		_, err := os.Stat(staged)
		return read(app) == "new" && os.IsNotExist(err)
	})
	if fi, _ := os.Stat(app); fi.Mode()&0o100 == 0 {
		t.Errorf("the new AppImage cannot be run: %v", fi.Mode())
	}
	if _, err := os.Stat(app + ".new"); err == nil {
		t.Error("left the copy behind")
	}
}

func TestSwapScriptPutsTheMacAppInPlace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Mac helper is a shell script")
	}
	stubs(t, "pgrep", "pkill", "xattr", "open", "launchctl")
	dir := t.TempDir()
	app, staged := filepath.Join(dir, "Homelab Wizard.app"), filepath.Join(dir, "update", "Homelab Wizard.app")
	for path, body := range map[string]string{app: "old", staged: "new"} {
		os.MkdirAll(filepath.Join(path, "Contents", "MacOS"), 0o755)
		os.WriteFile(filepath.Join(path, "Contents", "MacOS", "homelab-wizard"), []byte(body), 0o755)
	}
	c := exec.Command("/bin/sh", "-c", swapScript, "sh", gone(t), app, staged, "0")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got := read(filepath.Join(app, "Contents", "MacOS", "homelab-wizard")); got != "new" {
		t.Fatalf("the app holds %q", got)
	}
	for _, p := range []string{app + ".old", staged} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("left %s behind", p)
		}
	}
}

// The app's process id, once it has quit, soon belongs to another process
// on Windows: the update doesn't wait for that one (it waited its whole
// minute, and the Windows runner's tests timed out at 60 seconds, Nov 19).
func TestSwapWindowsWaitsOnlyForTheApp(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the Windows helper runs in PowerShell; the Windows runner runs this")
	}
	other := exec.Command("powershell.exe", "-NoProfile", "-Command", "Start-Sleep -Seconds 120")
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Process.Kill(); _ = other.Wait() })
	dir := t.TempDir()
	app := filepath.Join(dir, "Homelab")
	os.MkdirAll(app, 0o755)
	os.WriteFile(filepath.Join(app, "homelab-wizard.exe"), []byte("old"), 0o644)
	staged := filepath.Join(dir, "update", portable())
	os.MkdirAll(filepath.Dir(staged), 0o755)
	f, _ := os.Create(staged)
	z := zip.NewWriter(f)
	w, _ := z.Create("homelab-wizard.exe")
	w.Write([]byte("new"))
	z.Close()
	f.Close()
	if err := swapWindows(Installed{Kind: KindWindowsPortable, Path: app}, strconv.Itoa(other.Process.Pid), staged, "0"); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(40 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if read(filepath.Join(app, "homelab-wizard.exe")) == "new" {
			return
		}
	}
	t.Fatalf("the update waited for a process that isn't the app; the helper's log:\n%s", read(LogPath()))
}

// Something else has one of the app's files open as the update goes in (an antivirus reading it): the update waits for
// it, and when it is never let go, the app stays whole as it was. It used to stop there, half new and half old.
func TestSwapWindowsWaitsForAFileThatIsHeld(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the Windows helper runs in PowerShell; the Windows runner runs this")
	}
	names := []string{"first.exe", "homelab-wizard.exe", "last.exe"}
	start := func(t *testing.T) (app, staged string, held *os.File) {
		t.Helper()
		dir := t.TempDir()
		app = filepath.Join(dir, "Homelab")
		staged = filepath.Join(dir, "update", portable())
		for _, d := range []string{app, filepath.Dir(staged)} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		f, err := os.Create(staged)
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(app, n), []byte("old"), 0o644); err != nil {
				t.Fatal(err)
			}
			w, _ := z.Create(n)
			w.Write([]byte("new"))
		}
		w, _ := z.Create("added.txt")
		w.Write([]byte("new"))
		z.Close()
		f.Close()
		if held, err = os.Open(filepath.Join(app, "homelab-wizard.exe")); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { held.Close() })
		if err := swapWindows(Installed{Kind: KindWindowsPortable, Path: app}, gone(t), staged, "0"); err != nil {
			t.Fatal(err)
		}
		return app, staged, held
	}
	// Whether the folder holds just these, and nothing the swap set aside.
	holds := func(app, body string, files ...string) error {
		in, err := os.ReadDir(app)
		if err != nil {
			return err
		}
		if len(in) != len(files) {
			return fmt.Errorf("%d files, want %d: %v", len(in), len(files), in)
		}
		for _, n := range files {
			if got := read(filepath.Join(app, n)); got != body {
				return fmt.Errorf("%s holds %q, want %q", n, got, body)
			}
		}
		return nil
	}
	cleared := func(t *testing.T, staged string) {
		t.Helper()
		waitFor(t, "the staged build cleared", func() bool { _, err := os.Stat(staged); return os.IsNotExist(err) })
	}
	t.Run("for a moment", func(t *testing.T) {
		app, staged, held := start(t)
		waitFor(t, "the unpacking", func() bool { return strings.Contains(read(LogPath()), " unpacking") })
		time.Sleep(2 * time.Second)
		held.Close()
		cleared(t, staged)
		if why := Failure(); why != "" {
			t.Errorf("the log says %q", why)
		}
		if err := holds(app, "new", append(names, "added.txt")...); err != nil {
			t.Error(err)
		}
	})
	t.Run("and never let go", func(t *testing.T) {
		t.Setenv("HW_SWAP_TRIES", "3")
		app, staged, _ := start(t)
		cleared(t, staged)
		if why := Failure(); !strings.Contains(why, "homelab-wizard.exe could not be replaced") {
			t.Errorf("the log says %q", why)
		}
		if err := holds(app, "old", names...); err != nil {
			t.Errorf("the app was left half updated: %v", err)
		}
	})
}

func TestSwapWindowsScriptUnpacksThePortableBuild(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the Windows helper runs in PowerShell; the Windows runner runs this")
	}
	dir := t.TempDir()
	app := filepath.Join(dir, "Homelab")
	os.MkdirAll(app, 0o755)
	os.WriteFile(filepath.Join(app, "homelab-wizard.exe"), []byte("old"), 0o644)
	staged := filepath.Join(dir, "update", portable())
	os.MkdirAll(filepath.Dir(staged), 0o755)
	f, _ := os.Create(staged)
	z := zip.NewWriter(f)
	for name, body := range map[string]string{"homelab-wizard.exe": "new", "homelab.exe": "new cli"} {
		w, _ := z.Create(name)
		w.Write([]byte(body))
	}
	z.Close()
	f.Close()
	if err := swapWindows(Installed{Kind: KindWindowsPortable, Path: app}, gone(t), staged, "0"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the unpacked build", func() bool {
		_, err := os.Stat(staged)
		return read(filepath.Join(app, "homelab-wizard.exe")) == "new" && read(filepath.Join(app, "homelab.exe")) == "new cli" && os.IsNotExist(err)
	})
	waitFor(t, "the log's done", func() bool { return strings.Contains(read(LogPath()), " done") })
	// The script removes the staged file after it says done: wait for that
	// before staging the next one under the same name, or it takes the new one.
	waitFor(t, "the staged build cleared", func() bool { _, err := os.Stat(staged); return os.IsNotExist(err) })
	if why := Failure(); why != "" {
		t.Errorf("the log says %q", why)
	}

	// The installer's folder takes the portable build's files too, as this
	// account when it may write there (no administrator's approval). The
	// running program's own file (here the test's) is checked replaced.
	self, _ := os.Executable()
	self = filepath.Base(self)
	os.WriteFile(filepath.Join(app, "homelab-wizard.exe"), []byte("old"), 0o644)
	os.WriteFile(filepath.Join(app, self), []byte("old"), 0o644)
	os.WriteFile(filepath.Join(app, "uninstall.exe"), nil, 0o644)
	f, _ = os.Create(staged)
	z = zip.NewWriter(f)
	for _, name := range []string{"homelab-wizard.exe", self} {
		w, _ := z.Create(name)
		w.Write([]byte("newer"))
	}
	z.Close()
	f.Close()
	if err := swapWindows(Installed{Kind: KindWindows, Path: app}, gone(t), staged, "0"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the installer's folder updated", func() bool {
		return read(filepath.Join(app, "homelab-wizard.exe")) == "newer" && strings.Contains(read(LogPath()), " done")
	})
	if why := Failure(); why != "" {
		t.Errorf("the log says %q", why)
	}
	waitFor(t, "the staged build cleared", func() bool { _, err := os.Stat(staged); return os.IsNotExist(err) })

	// A folder inside the build is made; a file that would land outside the
	// app's folder stops the unpacking, and nothing is written there.
	f, _ = os.Create(staged)
	z = zip.NewWriter(f)
	for name, body := range map[string]string{"resources/notes.txt": "inside", "../escaped.txt": "outside"} {
		w, _ := z.Create(name)
		w.Write([]byte(body))
	}
	z.Close()
	f.Close()
	if err := swapWindows(Installed{Kind: KindWindowsPortable, Path: app}, gone(t), staged, "0"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the log's refusal", func() bool { return strings.Contains(read(LogPath()), "outside its folder") })
	if _, err := os.Stat(filepath.Join(dir, "escaped.txt")); !os.IsNotExist(err) {
		t.Error("a file was written outside the app's folder")
	}
}

// A Mac build comes as a disk image; its app is copied out of it. Off the
// Mac there is no hdiutil to open one, which the error says.
func TestStageMac(t *testing.T) {
	src := t.TempDir()
	exe := filepath.Join(src, "Homelab Wizard.app", "Contents", "MacOS", "homelab-wizard")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("new"), 0o755)
	dmg := []byte("not a disk image")
	if runtime.GOOS == "darwin" {
		out := filepath.Join(t.TempDir(), MacAsset)
		var err error
		// GitHub's Mac runners sometimes answer "Resource busy" at first.
		for range 3 {
			var b []byte
			if b, err = exec.Command("hdiutil", "create", "-quiet", "-volname", "Homelab Wizard", "-srcfolder", src, "-format", "UDZO", out).CombinedOutput(); err == nil {
				break
			}
			t.Logf("hdiutil create: %v %s", err, b)
			time.Sleep(2 * time.Second)
		}
		if err != nil {
			t.Fatal(err)
		}
		dmg, _ = os.ReadFile(out)
	}
	rel := serve(t, map[string][]byte{MacAsset: dmg}, nil)
	installedAs(t, Installed{Kind: KindMac, Path: "/Applications/Homelab Wizard.app"})
	dir := filepath.Join(t.TempDir(), "update")
	staged, err := Stage(context.Background(), rel, dir, nil)
	if runtime.GOOS != "darwin" {
		if err == nil || !strings.Contains(err.Error(), "opening the download") {
			t.Fatalf("no hdiutil: %v", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if staged != filepath.Join(dir, "Homelab Wizard.app") || read(filepath.Join(staged, "Contents", "MacOS", "homelab-wizard")) != "new" {
		t.Fatalf("staged %s", staged)
	}
	if _, err := os.Stat(filepath.Join(dir, MacAsset)); err == nil {
		t.Error("the disk image was kept")
	}
}

func TestNoRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/notes/releases":
			w.Write([]byte(`[{"tag_name":"v0.9.0","assets":[]}]`))
		case "/repos/o/down/releases", "/repos/o/down/releases/latest":
			http.Error(w, "busy", http.StatusServiceUnavailable)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	API = srv.URL
	ctx := context.Background()
	for _, c := range []struct{ repo, channel, want string }{
		{"", "stable", "no repository"},
		{"", "nightly", "no repository"},
		{"o/notes", "stable", "no release has been published"},
		{"o/notes", "nightly", "no app build has been published"},
		{"o/down", "stable", "503"},
		{"o/down", "nightly", "503"},
	} {
		if _, err := For(ctx, c.repo, c.channel); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s on %s: %v, want %q", c.repo, c.channel, err, c.want)
		}
	}
}

// full is a file on a disk that fills after a few bytes.
type full struct{ n int }

func (f *full) Write(p []byte) (int, error) {
	if f.n+len(p) > 4 {
		return 0, errors.New("no space left on device")
	}
	f.n += len(p)
	return len(p), nil
}

func (f *full) Close() error { return nil }

// The roadmap's four cases, and a fifth (N29): only a good download is
// staged to replace the app; a bad checksum, a download cut off, a full
// disk, and a build without its provenance leave nothing behind, so the
// app carries on as it is.
func TestTheFourCases(t *testing.T) {
	body := []byte("the new build, all of it")
	sum := sha256.Sum256(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cut":
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Write(body[:5])
			if h, ok := w.(http.Hijacker); ok {
				c, _, _ := h.Hijack()
				c.Close()
			}
		case "/bad":
			w.Write([]byte("someone else's build"))
		default:
			w.Write(body)
		}
	}))
	defer srv.Close()
	installedAs(t, Installed{Kind: KindWindowsPortable, Path: `D:\Apps\Homelab`})
	rel := func(path string) Release {
		return Release{Repo: "o/r", Assets: []Asset{{Name: portable(), URL: srv.URL + path, SHA256: hex.EncodeToString(sum[:])}}}
	}
	for _, c := range []struct {
		name, path, want string
		full, unattested bool
	}{
		{"a good download", "/good", "", false, false},
		{"a bad checksum", "/bad", "checksum", false, false},
		{"a download cut off", "/cut", "unexpected EOF", false, false},
		{"a full disk", "/good", "no space left", true, false},
		{"no build provenance", "/good", "could not be shown to come from this app's own build", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			old := Provenance
			Provenance = func(_ context.Context, repo, name, sha string) error {
				if c.unattested || repo != "o/r" || name != portable() || sha != hex.EncodeToString(sum[:]) {
					return errors.New("the download could not be shown to come from this app's own build (GitHub has no build provenance for it)")
				}
				return nil
			}
			t.Cleanup(func() { Provenance = old })
			if c.full {
				old := create
				create = func(string) (io.WriteCloser, error) { return &full{}, nil }
				t.Cleanup(func() { create = old })
			}
			dir := filepath.Join(t.TempDir(), "update")
			staged, err := Stage(context.Background(), rel(c.path), dir, nil)
			left, _ := os.ReadDir(dir)
			if c.want == "" {
				if err != nil || read(staged) != string(body) || len(left) != 1 {
					t.Fatalf("staged %q %v, folder %v", staged, err, left)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
			if len(left) != 0 {
				t.Fatalf("left %v behind to put in place", left)
			}
		})
	}
}

// Each helper notes in the log why a build did not go in place, which the
// app shows when it opens on the old one (Failure); one that did, "done".
func TestHelpersSayWhyTheBuildDidNotGoInPlace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Mac and Linux helpers are shell scripts; TestSwapWindowsScriptUnpacksThePortableBuild checks Windows's log")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	if err := os.MkdirAll(filepath.Dir(LogPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	stubs(t, "pgrep", "pkill", "xattr", "open", "launchctl")
	run := func(script string, args ...string) {
		t.Helper()
		c := exec.Command("/bin/sh", append([]string{"-c", script, "sh", gone(t)}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	dir := t.TempDir()

	// No app where it should be: the Mac helper cannot move it aside.
	run(swapScript, filepath.Join(dir, "Missing.app"), filepath.Join(dir, "New.app"), "0", LogPath())
	if why := Failure(); !strings.Contains(why, "could not be moved aside") {
		t.Errorf("the Mac helper: %q", why)
	}

	// The password for the package is not given (pkexec's 126).
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "pkexec"), []byte("#!/bin/sh\nexit 126\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	run(swapLinuxScript, packageProgram, filepath.Join(dir, "new.deb"), "0", "apt-get install -y", LogPath())
	if why := Failure(); why != "the password to install the new package was not given" {
		t.Errorf("the package: %q", why)
	}

	// An AppImage put in place: done, so nothing to say.
	app, staged := filepath.Join(dir, "Homelab.AppImage"), filepath.Join(dir, "new.AppImage")
	os.WriteFile(app, []byte("old"), 0o755)
	os.WriteFile(staged, []byte("new"), 0o755)
	run(swapLinuxScript, app, staged, "0", "", LogPath())
	if why := Failure(); why != "" || read(app) != "new" {
		t.Errorf("the AppImage: %q, holds %q", why, read(app))
	}
	if log := read(LogPath()); !strings.Contains(log, " done") {
		t.Errorf("log:\n%s", log)
	}
}

// A disk image left open by an update that stopped part way (the app
// quit, the Mac slept) sits on dir/mnt, and emptying dir then fails with
// "resource busy" on every Try again. Stage ejects it first.
func TestStageMacEjectsALeftDiskImage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a sh stand-in for hdiutil")
	}
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	os.WriteFile(filepath.Join(bin, "hdiutil"), []byte("#!/bin/sh\necho \"$*\" >>'"+calls+"'\n[ \"$1\" = detach ] && exit 0\nexit 1\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	rel := serve(t, map[string][]byte{MacAsset: []byte("a disk image")}, nil)
	installedAs(t, Installed{Kind: KindMac, Path: "/Applications/Homelab Wizard.app"})
	dir := filepath.Join(t.TempDir(), "update")
	mnt := filepath.Join(dir, "mnt")
	os.MkdirAll(filepath.Join(mnt, "Homelab Wizard.app"), 0o755)
	Stage(context.Background(), rel, dir, nil)
	got := strings.Split(strings.TrimSpace(read(calls)), "\n")
	if got[0] != "detach -force "+mnt {
		t.Fatalf("the left disk image was not ejected before emptying the folder; hdiutil ran: %q", got)
	}
}

// An app still open after the wait is asked to stop, then put in place; one
// that will not stop is left as it was, and the log says why, rather than
// moved under the running app (whose open would only bring the old one
// forward, and the app would say the update did not install, with no why).
func TestSwapScriptWaitsForTheAppToQuit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Mac and Linux helpers are shell scripts")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("HW_SWAP_WAIT", "1")
	t.Setenv("HW_SWAP_STOP", "10")
	stubs(t, "pgrep", "pkill", "xattr", "open")
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	os.WriteFile(filepath.Join(bin, "launchctl"), []byte("#!/bin/sh\necho \"$*\" >>'"+calls+"'\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	mk := func() (string, string) {
		dir := t.TempDir()
		app, staged := filepath.Join(dir, "Homelab Wizard.app"), filepath.Join(dir, "update", "Homelab Wizard.app")
		for path, body := range map[string]string{app: "old", staged: "new"} {
			os.MkdirAll(filepath.Join(path, "Contents", "MacOS"), 0o755)
			os.WriteFile(filepath.Join(path, "Contents", "MacOS", "homelab-wizard"), []byte(body), 0o755)
		}
		return app, staged
	}
	for _, c := range []struct {
		name, script string
		want         string
	}{
		{"stops when asked", "exec sleep 30", "new"},
		{"will not stop", "trap '' TERM; while :; do sleep 0.1; done", "old"},
	} {
		app, staged := mk()
		open := exec.Command("/bin/sh", "-c", c.script)
		if err := open.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { open.Wait(); close(done) }()
		run := exec.Command("/bin/sh", "-c", swapScript, "sh", strconv.Itoa(open.Process.Pid), app, staged, "0", LogPath())
		out, err := run.CombinedOutput()
		_ = open.Process.Kill()
		<-done
		if err != nil {
			t.Fatalf("%s: %v: %s", c.name, err, out)
		}
		if got := read(filepath.Join(app, "Contents", "MacOS", "homelab-wizard")); got != c.want {
			t.Errorf("%s: the app holds %q, want %q", c.name, got, c.want)
		}
		why := Failure()
		if c.want == "old" && !strings.Contains(why, "still open") {
			t.Errorf("%s: the log says %q", c.name, why)
		}
		// Either way the background part runs again: asked to stop, the old one had ended it.
		if got, want := strings.TrimSpace(read(calls)), "kickstart -k gui/"+strconv.Itoa(os.Getuid())+"/"+AgentJob; got != want {
			t.Errorf("%s: launchctl ran %q, want %q", c.name, got, want)
		}
		os.Remove(calls)
		if c.want == "new" && why != "" {
			t.Errorf("%s: an error after it went in place: %q", c.name, why)
		}
	}
}

// Once the new Mac app is in place, the background agent is restarted
// (launchctl kickstart -k): it runs from inside the app and serves the
// phones, and left running it answered them with the old build until the
// next login (the owner's Bills, Nov 20: the phone's paydays read ahead by
// the old Finances code, the window's by the new). A new app that didn't
// go in place restarts nothing.
func TestSwapScriptRestartsTheAgent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Mac helper is a shell script")
	}
	stubs(t, "pgrep", "pkill", "xattr", "open")
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	os.WriteFile(filepath.Join(bin, "launchctl"), []byte("#!/bin/sh\necho \"$*\" >>'"+calls+"'\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	app, staged := filepath.Join(dir, "Homelab Wizard.app"), filepath.Join(dir, "update", "Homelab Wizard.app")
	for path, body := range map[string]string{app: "old", staged: "new"} {
		os.MkdirAll(filepath.Join(path, "Contents", "MacOS"), 0o755)
		os.WriteFile(filepath.Join(path, "Contents", "MacOS", "homelab-wizard"), []byte(body), 0o755)
	}
	log := filepath.Join(dir, "update.log")
	if out, err := exec.Command("/bin/sh", "-c", swapScript, "sh", gone(t), app, staged, "0", log).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	want := "kickstart -k gui/" + strconv.Itoa(os.Getuid()) + "/" + AgentJob
	if got := strings.TrimSpace(read(calls)); got != want {
		t.Fatalf("launchctl ran %q, want %q", got, want)
	}
	if !strings.Contains(read(log), "restarted the agent") {
		t.Errorf("log:\n%s", read(log))
	}
	if AgentJob != schedule.Jobs()[0].Label {
		t.Errorf("AgentJob %q isn't the agent's job %q", AgentJob, schedule.Jobs()[0].Label)
	}

	// Nothing to put in place: an agent that runs keeps running (no -k), and one that ended with the app starts again.
	os.Remove(calls)
	exec.Command("/bin/sh", "-c", swapScript, "sh", gone(t), filepath.Join(dir, "Missing.app"), filepath.Join(dir, "New.app"), "0", log).Run()
	if got, want := strings.TrimSpace(read(calls)), strings.Replace(want, " -k", "", 1); got != want {
		t.Errorf("with no new app in place launchctl ran %q, want %q", got, want)
	}
}
