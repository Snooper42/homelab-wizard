package host

import (
	"bufio"
	"bytes"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Footprint is what the homelab costs this computer in memory, as Activity
// Monitor counts it: one figure in place of a row each for the container
// engine, Jellyfin, a browser a Library job opened and the rest (the owner,
// Dec 24: "one simple Homelab Wizard line instead of a billion"). In bytes.
type Footprint struct {
	// Engine is what runs the containers (OrbStack, Docker Desktop, Colima),
	// all of it: the containers are inside it, so their own figures are
	// never added to it.
	Engine FootprintPart `json:"engine,omitzero"`
	// Parts are the rest: Jellyfin, the app itself, and what a job opened.
	Parts []FootprintPart `json:"parts,omitempty"`
	// Unread names what runs and couldn't be read: left out, never a 0.
	Unread []string `json:"unread,omitempty"`
}

// FootprintPart is one of them: a kind (engine, app, self, job), its name, and bytes.
type FootprintPart struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Bytes uint64 `json:"bytes"`
}

// process is one running program: its parent, and its path as ps gives it.
type process struct {
	pid, parent int
	path        string
}

const (
	footprintFresh = 4 * time.Second // read again this long after the last began: Analytics asks every 5
	footprintKept  = 2 * time.Minute // and not shown once older than this
)

// footprintRead takes the reading; tests replace it.
var footprintRead = readFootprint

var footprintNow struct {
	sync.Mutex
	at      time.Time
	last    *Footprint
	reading bool
}

// HomelabMemory is the last reading, nil before the first and where it can't
// be told. Reading takes a Mac about a second, so it is done behind the
// answer: Home asks first, and Analytics finds it ready.
func HomelabMemory() *Footprint {
	n := &footprintNow
	n.Lock()
	defer n.Unlock()
	if !n.reading && time.Since(n.at) > footprintFresh {
		n.reading = true
		began := time.Now()
		go func() {
			f := footprintRead()
			n.Lock()
			defer n.Unlock()
			n.reading = false
			if f != nil {
				n.last, n.at = f, began // from its end, a slow one would be asked for only every other time
			}
		}()
	}
	if time.Since(n.at) > footprintKept {
		return nil
	}
	return n.last
}

// parseProcesses reads ps -o pid=,ppid=,comm=: the path is the rest of the
// line, spaces and all.
func parseProcesses(data []byte) []process {
	var out []process
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		pid, rest, ok := strings.Cut(strings.TrimSpace(s.Text()), " ")
		parent, comm, ok2 := strings.Cut(strings.TrimSpace(rest), " ")
		p, err := strconv.Atoi(pid)
		pp, err2 := strconv.Atoi(parent)
		if ok && ok2 && err == nil && err2 == nil {
			out = append(out, process{p, pp, strings.TrimSpace(comm)})
		}
	}
	return out
}

// parseTopMem reads top -stats pid,mem: each process's memory as Activity
// Monitor's Memory column has it ("9757M+", "155M", "3104K-").
func parseTopMem(data []byte) map[int]uint64 {
	out := map[int]uint64{}
	table := false
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		f := strings.Fields(s.Text())
		if len(f) == 2 && f[0] == "PID" {
			table = true
			continue
		}
		if !table || len(f) != 2 {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimRight(f[0], "*+-"))
		size := strings.TrimRight(f[1], "+-")
		if err != nil || size == "" {
			continue
		}
		unit, ok := map[byte]float64{'B': 1, 'K': 1 << 10, 'M': 1 << 20, 'G': 1 << 30}[size[len(size)-1]]
		n, err := strconv.ParseFloat(size[:len(size)-1], 64)
		if ok && err == nil && n >= 0 {
			out[pid] = uint64(n * unit)
		}
	}
	return out
}

// engineOf is the container engine a program is part of, by where it is installed.
func engineOf(p string) string {
	switch base := path.Base(p); {
	case strings.Contains(p, "/OrbStack.app/"):
		return "OrbStack"
	case strings.Contains(p, "/Docker.app/"):
		return "Docker Desktop"
	case base == "limactl" || base == "colima":
		return "Colima"
	}
	return ""
}

// ours is whether a program is Homelab Wizard: the app, its agent, the command.
func ours(p string) bool {
	return strings.Contains(p, "/Homelab Wizard.app/") || path.Base(p) == "homelab" || path.Base(p) == "homelab-wizard"
}

// addFootprint sorts the running programs into the homelab's parts. What a
// job opened is known by its parent, however far up: by its name alone, a
// Calibre the owner opened would count too. A window's page (WebKit) has the
// system for a parent, so worksFor says whose it is: 0 where it can't.
func addFootprint(ps []process, mem map[int]uint64, worksFor func(pid int) int) *Footprint {
	if len(ps) == 0 || len(mem) == 0 {
		return nil
	}
	by := map[int]process{}
	for _, p := range ps {
		by[p.pid] = p
	}
	// belongs walks up from a program to the first one that is known.
	belongs := func(p process) (kind, name string) {
		if strings.Contains(path.Base(p.path), "com.apple.WebKit.") {
			if owner, ok := by[worksFor(p.pid)]; ok {
				p = owner
			}
		}
		for steps := 0; steps < 64; steps++ {
			if e := engineOf(p.path); e != "" {
				return "engine", e
			}
			if strings.Contains(p.path, "/Jellyfin.app/") {
				return "app", "Jellyfin"
			}
			if ours(p.path) {
				if steps == 0 {
					return "self", "Homelab Wizard"
				}
				return "job", "Library jobs"
			}
			up, ok := by[p.parent]
			if !ok || p.parent <= 1 {
				break
			}
			p = up
		}
		return "", ""
	}
	f := &Footprint{}
	sum := map[FootprintPart]uint64{}
	unread := map[string]bool{}
	vm := false
	for _, p := range ps {
		vm = vm || strings.Contains(p.path, "com.apple.Virtualization.VirtualMachine")
		kind, name := belongs(p)
		if kind == "" {
			continue
		}
		n, ok := mem[p.pid]
		if !ok {
			// A helper that ended between the two readings is nothing to say.
			if kind != "job" {
				unread[name] = true
			}
			continue
		}
		sum[FootprintPart{Kind: kind, Name: name}] += n
	}
	for k, n := range sum {
		k.Bytes = n
		switch {
		case k.Kind != "engine":
			f.Parts = append(f.Parts, k)
		case k.Name == "Docker Desktop" && vm:
			// Its containers run in a process of the system's, which could be
			// another app's machine as well: left out, not guessed.
			unread[k.Name] = true
		case n > f.Engine.Bytes:
			f.Engine = k
		}
	}
	for name := range unread {
		if name == f.Engine.Name {
			f.Engine = FootprintPart{} // part of it is no figure for it
		}
		f.Unread = append(f.Unread, name)
	}
	sort.Strings(f.Unread)
	sort.Slice(f.Parts, func(i, j int) bool { return f.Parts[i].Bytes > f.Parts[j].Bytes })
	return f
}
