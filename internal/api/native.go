package api

import (
	"context"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/install"
)

// The plan says whether a native app is already on this machine.
func init() {
	install.NativeState = func(n *compose.Native) (bool, bool) {
		if NativeUp(context.Background(), n.Port) {
			return true, true
		}
		return NativeInstalled(n), false
	}
}

// NativeInstalled reports whether a native app is installed here, so a
// stopped one shows on Status and one never installed does not. The
// phone companion (the agent's homelab serve) always counts. Tests replace it.
var NativeInstalled = func(n *compose.Native) bool {
	if strings.Contains(n.Install, "schedule install") {
		return true
	}
	return nativeOnDisk(runtime.GOOS, n.ID, n.Name, func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	}, func(name string) bool {
		_, err := exec.LookPath(name)
		return err == nil
	})
}

// nativeOnDisk looks where each system's installer puts the app: an .app
// in Applications on macOS, a program on the PATH or a folder of its own on
// Linux, a Program Files folder on Windows.
func nativeOnDisk(goos, id, name string, exists, onPath func(string) bool) bool {
	home, _ := os.UserHomeDir()
	var places []string
	switch goos {
	case "darwin":
		// A Mac's paths, with its own separator whatever system asks.
		for _, dir := range []string{"/Applications", path.Join(filepath.ToSlash(home), "Applications")} {
			places = append(places, path.Join(dir, name+".app"), path.Join(dir, name+" Server.app"))
		}
	case "linux":
		if onPath(id) {
			return true
		}
		places = []string{"/usr/lib/" + id, "/usr/share/" + id, "/opt/" + id}
	case "windows":
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
			if dir := os.Getenv(env); dir != "" {
				places = append(places, filepath.Join(dir, name))
			}
		}
	default:
		return true
	}
	for _, p := range places {
		if exists(p) {
			return true
		}
	}
	return false
}

// NativeSince says when a running native app's process started (RFC 3339),
// so its tile says how long it's been up, as a container's does: the
// program listening on its port (lsof), and that program's start (ps).
// "" when either can't say, as on Windows. Tests replace it.
var NativeSince = func(ctx context.Context, port int) string {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// #nosec G204 -- a port number, not a caller's string
	pids, err := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP:"+strconv.Itoa(port), "-sTCP:LISTEN", "-t").Output()
	if err != nil {
		return ""
	}
	pid := firstPID(string(pids))
	if pid == "" {
		return ""
	}
	// #nosec G204 -- a process ID lsof printed, checked to be digits
	out, err := exec.CommandContext(ctx, "ps", "-o", "lstart=", "-p", pid).Output()
	if err != nil {
		return ""
	}
	return startedAt(string(out), time.Local)
}

// firstPID is the first line of lsof -t's output when it is a process ID.
func firstPID(out string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	line = strings.TrimSpace(line)
	if line == "" {
		return ""
	}
	for _, r := range line {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return line
}

// startedAt reads ps -o lstart's "Sat Nov 28 12:25:47 2026" (the machine's
// own time) as RFC 3339 in UTC, "" when it isn't that.
func startedAt(out string, loc *time.Location) string {
	// Fields joins a padded day ("Nov  2") to one space, which _2 reads too.
	t, err := time.ParseInLocation("Mon Jan _2 15:04:05 2006", strings.Join(strings.Fields(out), " "), loc)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
