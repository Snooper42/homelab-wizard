package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/kit"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// HostInfo is what the Setup screen shows.
type HostInfo struct {
	OS           string `json:"os"`
	Machine      string `json:"machine"`
	OSVersion    string `json:"osVersion,omitempty"` // "macOS 26.0", "Ubuntu 24.04", "Windows 11 24H2"
	Model        string `json:"model,omitempty"`     // "Mac mini (M4)"
	Runtime      string `json:"runtime"`
	Scheduler    string `json:"scheduler"`
	Supported    bool   `json:"supported"`
	Root         string `json:"root"`
	RootOK       bool   `json:"rootOK"`
	RuntimeOK    bool   `json:"runtimeOK"`
	RuntimeHint  string `json:"runtimeHint,omitempty"`
	RuntimeFound string `json:"runtimeFound,omitempty"` // e.g. "OrbStack, engine 27.0.0"
	Version      string `json:"version"`
	Disks        []Disk `json:"disks,omitempty"`
	// Backdrop: Windows draws Mica behind the window (style.css).
	Backdrop bool `json:"backdrop,omitempty"`
	// Accent: the colour picked for the system, for the page's buttons
	// and links (Windows; elsewhere nil, and the platform's blue stays).
	Accent *Accent `json:"accent,omitempty"`
	// Desktop is the Linux desktop, for its look: "kde" (Plasma, SteamOS)
	// is drawn as Breeze, anything else as GNOME (style.css, html.de-kde).
	Desktop string `json:"desktop,omitempty"`
	// Kit: this build carries the homelab files, so Setup can make the
	// folder itself (at NewRoot) when there is none.
	Kit     bool   `json:"kit,omitempty"`
	NewRoot string `json:"newRoot,omitempty"`
	// The runtime's app and download page, for the card that walks
	// through installing and starting it.
	RuntimeInstalled bool   `json:"runtimeInstalled"`
	RuntimeDownload  string `json:"runtimeDownload,omitempty"`
	// Brew: a Mac with Homebrew and no runtime yet, so the card installs it
	// with one click (InstallRuntime, DEV-11).
	Brew bool `json:"brew,omitempty"`
}

// Disk is one disk the homelab writes to and its free space.
type Disk struct {
	Label string `json:"label"` // its folders: "homelab folder, BACKUP_DESTINATION"
	Space string `json:"space"` // "412 GB free of 994 GB (41%)"
	Low   bool   `json:"low"`
	Hint  string `json:"hint,omitempty"`
	// Name is the drive's ("Hobbies"), "" for the internal disk; Free and
	// Total are in bytes, for the storage bar.
	Name  string `json:"name,omitempty"`
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
	// Filling: down to DISK_WARN_PERCENT free (15%), not yet Low: Home's
	// yellow. Grew: the folders on it that grew most this week ("TV +12 GB").
	Filling bool   `json:"filling,omitempty"`
	Grew    string `json:"grew,omitempty"`
	// Purgeable is what macOS could free on it beyond Free (iCloud copies,
	// caches), which macOS's Storage counts as available; bytes, 0 elsewhere.
	Purgeable uint64 `json:"purgeable,omitempty"`
	// Parts: what takes it, by kind (Movies, Photos, Apps…), from the
	// latest measure of the homelab's folders (diskspace.Parts), for the
	// storage bar's colours and legend; none before the first measure.
	Parts []diskspace.Part `json:"parts,omitempty"`
}

// disks reads the disks under the homelab folder and its folder settings.
func disks(root string) []Disk {
	home, _ := os.UserHomeDir()
	var out []Disk
	env := core.Env(root)
	warnAt := diskspace.WarnPercent(env)
	readings := diskspace.LoadGrowth(diskspace.GrowthPath(root))
	grew := diskspace.Grown(readings)
	for _, v := range diskspace.Check(diskspace.Locations(root, home, env)) {
		d := Disk{Label: v.Label(), Space: v.Describe(), Low: v.Low(), Free: v.Free, Total: v.Total, Filling: v.Filling(warnAt), Purgeable: purgeable(v.Path, v.Free), Parts: diskspace.Parts(readings, v)}
		if d.Filling {
			d.Grew = diskspace.GrowthWords(diskspace.OnDisk(grew, v), 3)
		}
		if drive := diskspace.ExternalDrive(v.Path); drive != "" {
			d.Name = filepath.Base(drive)
			if len(drive) == 3 && drive[1] == ':' {
				d.Name = "Drive " + drive[:2] // a Windows drive letter
			}
		}
		if d.Low {
			d.Hint = "Under " + diskspace.Size(diskspace.Threshold(v.Total)) + ": " + diskspace.Advice
		}
		out = append(out, d)
	}
	return out
}

// MeasureStorage measures the libraries and the photos, downloads and
// backups folders now (Settings › Storage's Measure now; the nightly backup
// measures them too), the apps' folders as the last backup measured them,
// and gives the disks with their new parts. It only reads.
func (a *App) MeasureStorage() ([]Disk, error) {
	if !core.IsRoot(a.root) {
		return nil, errors.New("no homelab folder")
	}
	home, _ := os.UserHomeDir()
	path := diskspace.GrowthPath(a.root)
	var ms []diskspace.Measure
	if rs := diskspace.LoadGrowth(path); len(rs) > 0 {
		for _, m := range rs[len(rs)-1].Measures {
			if m.Kind == "app" || (m.Kind == "" && strings.HasPrefix(m.Path, appdata.Dir(a.root)+string(filepath.Separator))) {
				ms = append(ms, m)
			}
		}
	}
	ms = append(ms, diskspace.Folders(core.Env(a.root), a.root, home, time.Now(), true)...)
	if err := diskspace.RecordGrowth(path, time.Now(), ms); err != nil {
		return nil, err
	}
	return disks(a.root), nil
}

// OpenNativeApp opens or starts a native app (Jellyfin) that is installed
// but not running: on a Mac the app, by its name or its name with
// "Server"; on Linux its system service, after the password; on Windows its
// service, after approval, or else its tray app.
func (a *App) OpenNativeApp(id string) error {
	c, err := a.catalog()
	if err != nil {
		return err
	}
	app, ok := c.Get(id)
	if !ok || app.Native() == nil {
		return fmt.Errorf("%q is not a native app", id)
	}
	name := app.Name()
	switch goruntime.GOOS {
	case "darwin":
		for _, n := range []string{name, name + " Server"} {
			if exec.Command("open", "-g", "-a", n).Run() == nil {
				return nil
			}
		}
		return fmt.Errorf("%s is not installed: %s", name, app.Native().Install)
	case "linux":
		if exec.Command("systemctl", "cat", id+".service").Run() != nil {
			return fmt.Errorf("%s has no system service here; start it as its installer says", name)
		}
		if out, err := exec.Command("pkexec", "systemctl", "start", id).CombinedOutput(); err != nil {
			return pkexecFailed(name, err, out)
		}
		return nil
	case "windows":
		service := name + "Server" // JellyfinServer, as its installer names it
		if procattr.Hide(exec.Command("sc.exe", "query", service)).Run() == nil {
			start := "Start-Process sc.exe -Verb RunAs -Wait -WindowStyle Hidden -ArgumentList 'start','" + service + "'"
			if out, err := procattr.Hide(exec.Command("powershell.exe", "-NoProfile", "-Command", start)).CombinedOutput(); err != nil {
				return fmt.Errorf("starting %s: %v %s", name, err, strings.TrimSpace(string(out)))
			}
			return nil
		}
		for _, pattern := range []string{`*\*.Windows.Tray.exe`, `*.Windows.Tray.exe`} {
			found, _ := filepath.Glob(filepath.Join(os.Getenv("ProgramFiles"), name, "Server", pattern))
			if len(found) > 0 {
				return exec.Command(found[0]).Start()
			}
		}
		return fmt.Errorf("open %s Server from the Start menu", name)
	}
	return errors.New("open it from your system's app menu")
}

// pkexecFailed says why a native app did not start through pkexec, in
// plain words: its prompt closed (126), the account not allowed (127), or
// else the service's own last line.
func pkexecFailed(name string, err error, out []byte) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		switch exit.ExitCode() {
		case 126:
			return fmt.Errorf("%s did not start: it needs your password. Press Start again and enter it.", name)
		case 127:
			return fmt.Errorf("%s did not start: this account may not start it. Ask whoever set up this computer, or start %s as its installer says.", name, name)
		}
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if why := strings.TrimSpace(lines[len(lines)-1]); why != "" {
		return fmt.Errorf("%s did not start: %s", name, why)
	}
	return fmt.Errorf("%s did not start. Try Start again, or start it as its installer says.", name)
}

// BackgroundJob is one thing the homelab runs in the background, in plain
// words, for Setup's "Runs in the background" list.
type BackgroundJob struct {
	Name      string `json:"name"`
	What      string `json:"what"`
	When      string `json:"when"`
	Label     string `json:"label"` // as Login Items and launchctl name it
	Installed bool   `json:"installed"`
}

// agentParts are what the homelab's one background job (homelab agent)
// does, in plain words, for Setup's "Runs in the background" list.
var agentParts = []BackgroundJob{
	{Name: "Start the apps after a restart", What: "Waits for the container runtime and your drives, then starts the apps.", When: "at login"},
	{Name: "Nightly backup", What: "Copies the databases and settings for the encrypted off-site backup.", When: "daily at 03:30"},
	{Name: "Watchdog", What: "Checks every app, backup, and disk, alerts you when one fails, and runs the battery saver.", When: "every 15 minutes"},
	{Name: "Keep awake while plugged in", What: "Stops this computer sleeping on power, so the apps stay reachable. Never on battery.", When: "always"},
	{Name: "Phone companion", What: "Lets your paired phones see Status and Backups, and Finances where you allow it, on the home network and tailnet only.", When: "always"},
}

// Background lists what the homelab runs in the background: the parts of
// its one background job, and the menu bar item when it starts at login.
func (a *App) Background() []BackgroundJob {
	out := []BackgroundJob{}
	installed := false
	if l, err := schedule.For(host.Current()); err == nil {
		for _, j := range schedule.Jobs() {
			installed = installed || l.Status(j.Label).Installed
		}
	}
	for _, p := range agentParts {
		p.Label, p.Installed = "com.homelab.agent", installed
		out = append(out, p)
	}
	tray := "Menu bar icon"
	if goruntime.GOOS != "darwin" {
		tray = "Tray icon"
	}
	out = append(out, BackgroundJob{Name: tray, What: "Shows how the homelab is doing and opens this app.", When: "at login", Label: autostartID, Installed: trayAtLogin()})
	return out
}

// moveToAgent replaces the five jobs older versions installed with the one
// agent, and lets it start the menu bar item: the system's login items then
// list one homelab entry instead of six. Run once at startup, in the
// background; nothing happens when the old jobs are not there.
func (a *App) moveToAgent() {
	l, err := schedule.For(host.Current())
	if err != nil || !core.IsRoot(a.root) {
		return
	}
	old := false
	for _, label := range schedule.Legacy {
		old = old || l.Status(label).Installed
	}
	// Also when the agent still runs the CLI from outside its own bundle,
	// so Login Items names it Homelab Wizard, with the app's icon; and when
	// the jobs run a copy of the CLI the app's update left behind (an
	// AppImage's), so they run this release's.
	if old || agentOutsideBundle() || core.JobsCLIBehind(a.root) {
		_ = core.CLI(a.root, "schedule", "install", "--apply").Run()
	}
	foldTrayIntoAgent()
	a.useLoginItem()
}

// Host describes this machine, the homelab folder, and the runtime.
func (a *App) Host() HostInfo {
	p := host.Current()
	osVersion, model := machineName()
	info := HostInfo{OS: p.Name, OSVersion: osVersion, Model: model, Machine: p.Machine, Runtime: p.Runtime, Scheduler: p.Scheduler, Supported: p.Supported, Root: a.root, RootOK: core.IsRoot(a.root), Version: version, Backdrop: micaSupported(), Accent: systemAccent(), Desktop: desktop()}
	if info.RootOK {
		info.Disks = disks(a.root)
	} else if kit.Bundled() != "" {
		home, _ := os.UserHomeDir()
		info.Kit, info.NewRoot = true, filepath.Join(home, "Homelab")
	}
	info.RuntimeDownload, info.RuntimeInstalled = p.RuntimeDownload, runtimeInstalled(p)
	info.Brew = !info.RuntimeInstalled && p.InstallRuntimeArgs(host.BrewHere()) != nil
	client, err := core.NewClient()
	if err != nil {
		info.RuntimeHint = p.InstallRuntime
		return info
	}
	ctx, cancel := a.timed()
	defer cancel()
	if di, err := client.Info(ctx); err != nil {
		info.RuntimeHint = p.StartRuntime
	} else {
		info.RuntimeOK = true
		info.RuntimeFound = fmt.Sprintf("%s, engine %s", di.Runtime(), di.ServerVersion)
		if di.Runtime() == "Docker Engine" {
			info.RuntimeFound = "Docker Engine " + di.ServerVersion
		}
	}
	return info
}

// ChooseRoot asks for the homelab folder and remembers it.
func (a *App) ChooseRoot() (HostInfo, error) {
	dir, err := directoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose the homelab folder (the one with compose.yaml)", DefaultDirectory: a.root})
	if err != nil || dir == "" {
		return a.Host(), err
	}
	if !core.IsRoot(dir) {
		return a.Host(), fmt.Errorf("%s has no compose.yaml and .env.example", dir)
	}
	a.root = dir
	return a.Host(), core.SaveRoot(dir)
}

// runtimeInstalled reports whether the container runtime's app (or, on
// Linux, docker itself) is on this machine.
func runtimeInstalled(p host.Profile) bool {
	switch p.OS {
	case "darwin":
		home, _ := os.UserHomeDir()
		for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
			if _, err := os.Stat(filepath.Join(dir, p.RuntimeApp+".app")); err == nil {
				return true
			}
		}
		_, err := exec.LookPath("docker")
		return err == nil
	case "windows":
		_, err := os.Stat(p.RuntimeApp)
		return err == nil
	}
	_, err := exec.LookPath("docker")
	return err == nil
}

// StartRuntime opens the container runtime's app (OrbStack, Docker
// Desktop). On Linux the engine is a system service, started with sudo.
func (a *App) StartRuntime() error {
	p := host.Current()
	if err := host.StartRuntime(p); err != nil {
		return fmt.Errorf("start it in Terminal: %s", p.StartRuntime)
	}
	return nil
}

// InstallRuntime installs the container runtime where the homelab can
// (homelab runtime install --apply): OrbStack with Homebrew on a Mac
// (DEV-11). Its lines go to the setup log, like a step's.
func (a *App) InstallRuntime() error {
	if !a.install.TryLock() {
		return errors.New("another install or setup step is running")
	}
	defer a.install.Unlock()
	return a.stream(core.CLI(a.root, "runtime", "install", "--apply"), "setup:log")
}

// CreateHomelab makes the homelab folder (~/Homelab) from the files this
// build carries and remembers it: the first run on a machine without git.
// An existing homelab there is chosen as it is.
func (a *App) CreateHomelab() (HostInfo, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return a.Host(), err
	}
	dest := filepath.Join(home, "Homelab")
	if !core.IsRoot(dest) {
		archive := kit.Bundled()
		if archive == "" {
			return a.Host(), errors.New("this build does not carry the homelab files; use Choose homelab folder")
		}
		if _, err := kit.Extract(archive, dest); err != nil {
			return a.Host(), err
		}
	}
	a.root = dest
	return a.Host(), core.SaveRoot(dest)
}

// ChooseFolder opens the system folder picker for a folder setting
// (BACKUP_DESTINATION, MEDIA_ROOT, ...), starting at its current value,
// and returns the chosen path ("" when cancelled). Saving stays with the
// Settings screen.
func (a *App) ChooseFolder(key string) (string, error) {
	start := core.Env(a.root)[key]
	if strings.HasPrefix(start, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			start = filepath.Join(home, start[2:])
		}
	} else if start != "" && !filepath.IsAbs(start) {
		start = filepath.Join(a.root, start)
	}
	if st, err := os.Stat(start); err != nil || !st.IsDir() {
		start = ""
	}
	return directoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose the folder for " + key, DefaultDirectory: start, CanCreateDirectories: true})
}
