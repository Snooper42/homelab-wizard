package host

import (
	"reflect"
	"runtime"
	"testing"
	"time"
)

const psOwner = `    1     0 /sbin/launchd
  500     1 /Applications/OrbStack.app/Contents/MacOS/OrbStack
  501   500 /Applications/OrbStack.app/Contents/Frameworks/OrbStack Helper.app/Contents/MacOS/OrbStack Helper
  600     1 /Applications/Jellyfin.app/Contents/MacOS/Jellyfin Server
  601   600 /Applications/Jellyfin.app/Contents/Resources/jellyfin/jellyfin
  700     1 /Users/me/homelab/bin/homelab
  701   700 /usr/bin/python3
  702   701 /Applications/calibre.app/Contents/MacOS/calibre-parallel
  703   702 /Users/me/Library/Caches/camoufox/Camoufox.app/Contents/MacOS/camoufox
  704   703 /Users/me/Library/Caches/camoufox/Camoufox.app/Contents/MacOS/plugin-container
  800     1 /Applications/calibre.app/Contents/MacOS/calibre-parallel
  900     1 /usr/libexec/siriactionsd
`

const topOwner = `Processes: 612 total, 3 running, 609 sleeping, 3921 threads
PhysMem: 15G used (3104M wired, 4210M compressor), 180M unused.

PID    MEM
900    371M
800    200M
704    427M-
703    550M+
702    375M
701    20M
700    155M
601    30M
600    600M
501    9757M+
500    503M
1      14M
`

func TestFootprintIsOneFigureOfWhatTheHomelabRuns(t *testing.T) {
	const mb = 1 << 20
	f := addFootprint(parseProcesses([]byte(psOwner)), parseTopMem([]byte(topOwner)), nobody)
	want := &Footprint{Engine: FootprintPart{"engine", "OrbStack", (9757 + 503) * mb}, Parts: []FootprintPart{
		// Calibre and its browser, opened by a job; the Calibre the owner opened (800) isn't, nor Siri.
		{"job", "Library jobs", (20 + 375 + 550 + 427) * mb},
		{"app", "Jellyfin", 630 * mb},
		{"self", "Homelab Wizard", 155 * mb},
	}}
	if !reflect.DeepEqual(f, want) {
		t.Errorf("got  %+v\nwant %+v", f, want)
	}
}

// nobody is a system that doesn't say whom a process works for.
func nobody(int) int { return 0 }

// The window's page runs in processes of the system's, beside the ones of every other app with a page. The app read
// 0.1 GB with its window open, next to 277 MB in the owner's list (Dec 29).
func TestFootprintCountsTheWindowsPage(t *testing.T) {
	const web = " 1 /System/Library/Frameworks/WebKit.framework/Versions/A/XPCServices/com.apple.WebKit."
	ps := parseProcesses([]byte("1 0 /sbin/launchd\n10 1 /Applications/Homelab Wizard.app/Contents/MacOS/homelab-wizard\n20 1 /Applications/Safari.app/Contents/MacOS/Safari\n" +
		"11" + web + "WebContent.xpc/Contents/MacOS/com.apple.WebKit.WebContent\n12" + web + "GPU.xpc/Contents/MacOS/com.apple.WebKit.GPU\n" +
		"21" + web + "WebContent.xpc/Contents/MacOS/com.apple.WebKit.WebContent\n30 1 /Applications/Other.app/Contents/MacOS/Other\n"))
	mem := map[int]uint64{10: 100, 11: 150, 12: 27, 20: 1000, 21: 2000, 30: 4000}
	// Whatever else the app opened (30) is a program of its own.
	owner := func(pid int) int { return map[int]int{11: 10, 12: 10, 21: 20, 30: 10}[pid] }
	if f := addFootprint(ps, mem, owner); !reflect.DeepEqual(f, &Footprint{Parts: []FootprintPart{{"self", "Homelab Wizard", 277}}}) {
		t.Errorf("with its page: %+v", f)
	}
	if f := addFootprint(ps, mem, nobody); !reflect.DeepEqual(f, &Footprint{Parts: []FootprintPart{{"self", "Homelab Wizard", 100}}}) {
		t.Errorf("where macOS doesn't say: %+v", f)
	}
}

func TestFootprintLeavesOutWhatItCannotRead(t *testing.T) {
	ps := parseProcesses([]byte(psOwner))
	mem := parseTopMem([]byte(topOwner))
	delete(mem, 501) // the engine's biggest: what's left of it is no figure for it
	delete(mem, 704) // a browser's tab that closed meanwhile
	f := addFootprint(ps, mem, nobody)
	if f.Engine.Bytes != 0 || !reflect.DeepEqual(f.Unread, []string{"OrbStack"}) {
		t.Errorf("an engine half read: %+v", f)
	}
	if len(f.Parts) != 3 {
		t.Errorf("the rest: %+v", f.Parts)
	}
	// Docker Desktop's containers in the system's own virtual machine: not known to be its, so said, not guessed.
	docker := parseProcesses([]byte("10 1 /Applications/Docker.app/Contents/MacOS/com.docker.backend\n11 1 /System/Library/Frameworks/Virtualization.framework/Versions/A/XPCServices/com.apple.Virtualization.VirtualMachine.xpc/Contents/MacOS/com.apple.Virtualization.VirtualMachine\n"))
	f = addFootprint(docker, map[int]uint64{10: 300, 11: 9000}, nobody)
	if f.Engine.Bytes != 0 || !reflect.DeepEqual(f.Unread, []string{"Docker Desktop"}) {
		t.Errorf("Docker Desktop: %+v", f)
	}
	if addFootprint(nil, mem, nobody) != nil || addFootprint(ps, nil, nobody) != nil {
		t.Error("nothing read is no figure, not a 0")
	}
	// A ring of parents (a process ID used again between readings) ends.
	addFootprint([]process{{2, 3, "/a"}, {3, 2, "/b"}}, map[int]uint64{2: 1}, nobody)
}

func TestParseTopMemReadsEveryUnitAndSkipsTheRest(t *testing.T) {
	got := parseTopMem([]byte("12 34M\nPID  MEM\n1 512B\n2* 3104K-\n3 1.5G\n4 N/A\nx 5M\n"))
	want := map[int]uint64{1: 512, 2: 3104 << 10, 3: 3 << 29}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestHomelabMemoryNeverHoldsUpItsCaller(t *testing.T) {
	start := time.Now()
	HomelabMemory()
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Errorf("it waited %v for the reading", d)
	}
	if runtime.GOOS != "darwin" {
		return
	}
	// The real ps and top, on a Mac: this test's own process tree has no homelab in it, but the reading comes.
	for i := 0; i < 100; i++ {
		if HomelabMemory() != nil {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Error("no reading from this Mac's ps and top")
}

// Counted from its end, a reading of over a second was still fresh when Analytics asked 5 seconds after the last, so the
// figures moved every 10.
func TestHomelabMemoryIsAsOldAsWhenItsReadingBegan(t *testing.T) {
	n, read := &footprintNow, footprintRead
	idle := func() (time.Time, bool) {
		n.Lock()
		defer n.Unlock()
		return n.at, !n.reading
	}
	settle := func() time.Time {
		for range 1000 {
			if at, ok := idle(); ok {
				return at
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("the reading never ended")
		return time.Time{}
	}
	settle() // one another test began
	n.Lock()
	last, at := n.last, n.at
	n.at = time.Time{}
	n.Unlock()
	t.Cleanup(func() {
		settle()
		n.Lock()
		defer n.Unlock()
		footprintRead, n.last, n.at = read, last, at
	})
	let := make(chan struct{})
	footprintRead = func() *Footprint { <-let; return &Footprint{} }
	HomelabMemory()
	asked := time.Now()
	time.Sleep(50 * time.Millisecond)
	close(let)
	if got := settle(); got.IsZero() || got.After(asked) {
		t.Errorf("read at %v, asked for by %v", got, asked)
	}
}
