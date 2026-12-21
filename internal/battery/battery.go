// Package battery is the battery saver: on a laptop running on battery,
// the watchdog pauses the apps that work hardest, and starts them again
// once it is plugged in.
package battery

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Heavy are the apps paused on battery: background work that can wait
// for power (downloads, indexing, machine learning, scheduled scans).
var Heavy = []string{
	"immich-machine-learning",
	"sabnzbd", "qbittorrent", "slskd", "gluetun",
	"prowlarr", "sonarr", "radarr", "lidarr", "bazarr", "flaresolverr", "lazylibrarian", "tdarr",
	"speedtest-tracker", "changedetection", "open-webui", "paperless-ai",
}

// State is what the saver paused, and when; what it left running on
// battery to finish its work (Tdarr's video, which a stop would cut off,
// leaving its copy behind), stopped at a later run once it has; and the
// workers it held from Tdarr meanwhile ("node/kind" to how many), given
// back on power.
//
// Unplugged is when this machine was first seen on battery, forgotten on
// power: the saver pauses nothing until it has run on battery for Grace.
type State struct {
	Paused    []string       `json:"paused"`
	Since     time.Time      `json:"since"`
	Finishing []string       `json:"finishing,omitempty"`
	Held      map[string]int `json:"held,omitempty"`
	Unplugged time.Time      `json:"unplugged,omitzero"`
}

// empty is a state with nothing for the saver to undo or wait out.
func (s State) empty() bool {
	return len(s.Paused) == 0 && len(s.Finishing) == 0 && len(s.Held) == 0 && s.Unplugged.IsZero()
}

// Grace is how long this machine runs on battery before anything pauses:
// a walk to another room with the laptop stops nothing (the owner, Dec 21:
// "15 minutes with my computer unplugged"). Tests shorten it.
var Grace = 20 * time.Minute

// Unplugged notes when this machine was first seen on battery (now, the
// first time) and forgets it on power. It returns that moment, zero on
// power.
func Unplugged(path string, onBattery bool, now time.Time) time.Time {
	var at time.Time
	_ = Update(path, func(s *State) bool {
		changed := false
		switch {
		case onBattery && s.Unplugged.IsZero():
			s.Unplugged, changed = now, true
		case !onBattery && !s.Unplugged.IsZero():
			s.Unplugged, changed = time.Time{}, true
		}
		at = s.Unplugged
		return changed
	})
	if onBattery && at.IsZero() {
		at = now // the state can't be written: on battery from now
	}
	return at
}

// LongOnBattery is whether this machine has run on battery for Grace or
// longer, noting when it went on battery.
func LongOnBattery(path string, now time.Time) bool {
	onBattery, known := Power()
	onBattery = onBattery && known
	at := Unplugged(path, onBattery, now)
	return onBattery && now.Sub(at) >= Grace
}

// Path is where the state is kept.
func Path(root string) string { return filepath.Join(root, "data", "battery.json") }

// Load reads the state; none is an empty one.
func Load(path string) State {
	var s State
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

// Save writes the state whole (a reader never meets half of it), only
// this account's to read, or removes it when nothing is left to undo.
func (s State) Save(path string) error {
	if s.empty() {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(s, "", "  ")
	return lockedfile.Write(path, append(data, '\n'), 0o600)
}

// Update reads the state, lets change change it, and saves it when change
// says it did, under the lock beside it: the watchdog and the awake job
// both run the saver, and neither saves over what the other did.
func Update(path string, change func(*State) bool) error {
	return lockedfile.Update(path, 0o600, func(old []byte) ([]byte, bool) {
		var s State
		_ = json.Unmarshal(old, &s)
		if !change(&s) {
			return nil, false
		}
		if s.empty() {
			return nil, true
		}
		data, err := json.MarshalIndent(s, "", "  ")
		return append(data, '\n'), err == nil
	})
}

// Pause adds the apps the saver just stopped, from now if none was paused.
func Pause(path string, ids []string, now time.Time) error {
	return Update(path, func(s *State) bool {
		if len(s.Paused) == 0 {
			s.Since = now
		}
		for _, id := range ids {
			if !slices.Contains(s.Paused, id) {
				s.Paused = append(s.Paused, id)
			}
		}
		slices.Sort(s.Paused)
		return true
	})
}

// Resume takes the apps the saver just started off the list.
func Resume(path string, ids []string) error {
	return Update(path, func(s *State) bool {
		s.Paused = slices.DeleteFunc(s.Paused, func(id string) bool { return slices.Contains(ids, id) })
		return true
	})
}

// Finish records apps left running on battery to finish their work, and
// the workers held from them meanwhile, added to any held already.
func Finish(path string, ids []string, held map[string]int) error {
	return Update(path, func(s *State) bool {
		for _, id := range ids {
			if !slices.Contains(s.Finishing, id) {
				s.Finishing = append(s.Finishing, id)
			}
		}
		slices.Sort(s.Finishing)
		for k, n := range held {
			if s.Held == nil {
				s.Held = map[string]int{}
			}
			s.Held[k] += n
		}
		return true
	})
}

// Finished takes apps off the finishing list (stopped once done, or no
// longer running).
func Finished(path string, ids []string) error {
	return Update(path, func(s *State) bool {
		s.Finishing = slices.DeleteFunc(s.Finishing, func(id string) bool { return slices.Contains(ids, id) })
		return true
	})
}

// GaveBack forgets the held workers, once given back.
func GaveBack(path string) error {
	return Update(path, func(s *State) bool {
		s.Held = nil
		return true
	})
}

// Power reports whether this machine runs on battery now; known is false
// on a machine without one (a Mac mini, a desktop) or where it cannot tell.
// Tests replace it.
var Power = func() (onBattery, known bool) {
	switch goos {
	case "darwin":
		out, err := pmset()
		if err != nil {
			return false, false
		}
		return ParsePmset(string(out))
	case "linux":
		return linuxPower(powerSupply)
	case "windows":
		return parseWindowsPower(windowsPowerStatus())
	}
	return false, false
}

// Where Power reads, which tests replace: the system, the Mac's pmset,
// and Linux's power supplies.
var (
	goos        = runtime.GOOS
	pmset       = func() ([]byte, error) { return exec.Command("pmset", "-g", "batt").Output() }
	powerSupply = "/sys/class/power_supply"
)

// parseWindowsPower reads GetSystemPowerStatus: the AC line status (0 off,
// 1 on, 255 unknown) and the battery flags (128 for no battery, 255 for
// unknown).
func parseWindowsPower(acLine, batteryFlag byte, ok bool) (onBattery, known bool) {
	if !ok || acLine == 255 || batteryFlag == 128 || batteryFlag == 255 {
		return false, false
	}
	return acLine == 0, true
}

// ParsePmset reads `pmset -g batt`: "Now drawing from 'Battery Power'" or
// 'AC Power'; a Mac without a battery lists no "InternalBattery".
func ParsePmset(out string) (onBattery, known bool) {
	if !strings.Contains(out, "InternalBattery") {
		return false, false
	}
	switch {
	case strings.Contains(out, "'Battery Power'"):
		return true, true
	case strings.Contains(out, "'AC Power'"):
		return false, true
	}
	return false, false
}

// linuxPower reads the kernel's power supplies: a battery present, and
// whether any mains supply is online.
func linuxPower(dir string) (onBattery, known bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, false
	}
	hasBattery, mains := false, false
	for _, e := range entries {
		kind, _ := os.ReadFile(filepath.Join(dir, e.Name(), "type"))
		switch strings.TrimSpace(string(kind)) {
		case "Battery":
			hasBattery = true
		case "Mains":
			if online, _ := os.ReadFile(filepath.Join(dir, e.Name(), "online")); strings.TrimSpace(string(online)) == "1" {
				mains = true
			}
		}
	}
	if !hasBattery {
		return false, false
	}
	return !mains, true
}
