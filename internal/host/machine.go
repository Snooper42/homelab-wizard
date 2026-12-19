package host

import (
	"bufio"
	"bytes"
	"strconv"
	"strings"
	"time"
)

// Memory is the machine's memory in bytes, 0 where it can't be told: the
// machine card's "Memory · 11 of 32 GB" (lane D, D5).
func Memory() uint64 { return memory() }

// Booted is when the machine last started, zero where it can't be told: the
// machine card's "Up 23 days".
func Booted() time.Time { return booted() }

// MemoryUsed is how much of the machine's memory is in use, in bytes, as
// the system's own monitor says it (the Mac's Activity Monitor: app memory,
// wired and compressed), 0 where it can't be told. Not the apps' alone:
// Analytics said 1.6 GB of 16 GB in use while the Mac used 12.5 GB, 7 of
// them OrbStack's (the owner's Mac, Dec 19).
func MemoryUsed() uint64 { return memoryUsed() }

// parseMemAvailable reads MemTotal less MemAvailable from Linux's
// /proc/meminfo, in bytes; 0 without either.
func parseMemAvailable(data []byte) uint64 {
	var total, avail uint64
	var seen int
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		name, rest, ok := strings.Cut(s.Text(), ":")
		f := strings.Fields(rest)
		if !ok || len(f) == 0 || (name != "MemTotal" && name != "MemAvailable") {
			continue
		}
		n, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			return 0
		}
		if len(f) > 1 && strings.EqualFold(f[1], "kB") {
			n *= 1024
		}
		if name == "MemTotal" {
			total = n
		} else {
			avail = n
		}
		seen++
	}
	if seen < 2 || avail > total {
		return 0
	}
	return total - avail
}

// parseVMStat reads the memory in use from the Mac's vm_stat, as Activity
// Monitor's Memory Used adds it: app memory (anonymous pages less the
// purgeable), wired, and what the compressor holds. 0 where it can't.
func parseVMStat(data []byte) uint64 {
	page := uint64(0)
	pages := map[string]uint64{}
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		line := s.Text()
		if _, rest, ok := strings.Cut(line, "page size of "); ok {
			if f := strings.Fields(rest); len(f) > 0 {
				page, _ = strconv.ParseUint(f[0], 10, 64)
			}
			continue
		}
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if n, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(rest), "."), 10, 64); err == nil {
			pages[strings.TrimSpace(name)] = n
		}
	}
	wired, okW := pages["Pages wired down"]
	if page == 0 || !okW {
		return 0
	}
	app, ok := pages["Anonymous pages"]
	if !ok { // an older vm_stat: what is active stands for app memory
		app = pages["Pages active"]
	} else if p := pages["Pages purgeable"]; p <= app {
		app -= p
	}
	return (app + wired + pages["Pages occupied by compressor"]) * page
}

// parseMeminfo reads MemTotal from Linux's /proc/meminfo, in bytes.
func parseMeminfo(data []byte) uint64 {
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		name, rest, ok := strings.Cut(s.Text(), ":")
		if !ok || name != "MemTotal" {
			continue
		}
		f := strings.Fields(rest)
		if len(f) == 0 {
			return 0
		}
		n, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			return 0
		}
		if len(f) > 1 && strings.EqualFold(f[1], "kB") {
			n *= 1024
		}
		return n
	}
	return 0
}

// parseBtime reads the boot time from Linux's /proc/stat (its btime line, in
// seconds since 1970).
func parseBtime(data []byte) time.Time {
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		if f := strings.Fields(s.Text()); len(f) == 2 && f[0] == "btime" {
			if n, err := strconv.ParseInt(f[1], 10, 64); err == nil && n > 0 {
				return time.Unix(n, 0)
			}
		}
	}
	return time.Time{}
}
