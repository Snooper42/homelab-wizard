package diskspace

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Getting full: a heads-up in yellow well before Low's red (the owner,
// Dec 2: both disks sat at 10% free while doctor said ✓). Said on Home and
// to the phone once, until the disk has room again.

// WarnKey is the setting: the percent free at which a disk is getting full.
const WarnKey = "DISK_WARN_PERCENT"

// warnDefault is the percent when the setting is empty or unreadable.
const warnDefault = 15

// WarnPercent is the percent free at which a disk counts as getting full:
// 15 unless DISK_WARN_PERCENT says otherwise, 0 for no heads-up, at most 50.
func WarnPercent(env map[string]string) int {
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(env[WarnKey]), "%"))
	if err != nil || n < 0 {
		return warnDefault
	}
	return min(n, 50)
}

// Filling reports whether the disk is down to pct percent free, but not yet
// Low (which has its own red). pct 0 is never.
func (v Volume) Filling(pct int) bool {
	return pct > 0 && v.Total > 0 && !v.Low() && v.Free*100 <= v.Total*uint64(pct) // #nosec G115 -- pct is 1 to 50
}

// Named is the disk as a person knows it: an external drive by its own name
// ("the Media drive"), else this computer's ("this Mac's disk", from machine
// "This Mac").
func (v Volume) Named(machine string) string {
	if d := ExternalDrive(v.Path); d != "" {
		return "the " + filepath.Base(d) + " drive"
	}
	return strings.ToLower(machine[:1]) + machine[1:] + "'s disk"
}

// DriveName is an external drive by its own name ("Hobbies"; "Drive E:" on
// Windows), or "" for a disk of this computer's own.
func (v Volume) DriveName() string { return driveName(ExternalDrive(v.Path)) }

func driveName(drive string) string {
	switch {
	case drive == "":
		return ""
	case len(drive) == 3 && drive[1] == ':':
		return "Drive " + drive[:2] // a Windows drive letter
	}
	return filepath.Base(drive)
}

// Shown is the disk as the head of a row: "Hobbies", or "This Mac's disk"
// (from machine "this Mac"), with a capital either way.
func (v Volume) Shown(machine string) string {
	name := cmp.Or(v.DriveName(), v.Named(machine))
	r, n := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(r)) + name[n:]
}

// FillingPath is where the disks already said to be getting full are noted.
func FillingPath(root string) string { return filepath.Join(root, "data", "disk-filling.json") }

// StepFilling notes which disks are getting full (or already Low) and
// returns those that were not before: each is said once, and again only
// after it had more than pct percent free in between. pct 0 forgets them
// all and says none.
func StepFilling(path string, vols []Volume, pct int) ([]Volume, error) {
	noted := map[string]bool{}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &noted)
	}
	now := map[string]bool{}
	var started []Volume
	for _, v := range vols {
		if len(v.Names) == 0 || pct == 0 || !(v.Filling(pct) || v.Low()) {
			continue
		}
		now[v.Names[0]] = true
		if !noted[v.Names[0]] && v.Filling(pct) {
			started = append(started, v)
		}
	}
	// A disk not read this time (a drive unplugged) keeps its note.
	read := map[string]bool{}
	for _, v := range vols {
		if len(v.Names) > 0 {
			read[v.Names[0]] = true
		}
	}
	for name := range noted {
		if !read[name] && pct > 0 {
			now[name] = true
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return started, err
	}
	data, _ := json.Marshal(now)
	return started, lockedfile.Write(path, data, 0o600)
}
