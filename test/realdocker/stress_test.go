//go:build realdocker && stress

package realdocker

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestTheSystemSideUnderStress runs the system side's automations for real, over and over, for STRESS_FOR
// (default 3h): the watchdog bringing back an app that hung and one that was removed, with one alert each; the
// nightly backup, alone and with the watchdog running beside it, as their schedules overlap on a Mac; Kopia's
// restore test; an update and its rollback; and a disk getting full, then low, then freed, warned once each.
// Each step is timed and counted, never stopping at the first failure: the report says how many of each ran,
// failed or stalled, and why. It needs Docker, the network, and a disk image it can mount (root, on Linux):
//
//	go test -tags 'realdocker stress' -v -timeout 6h -run Stress ./test/realdocker
func TestTheSystemSideUnderStress(t *testing.T) {
	budget := 3 * time.Hour
	if d, err := time.ParseDuration(os.Getenv("STRESS_FOR")); err == nil {
		budget = d
	}
	// The homelab on a disk of its own, small enough to fill: a sparse 24 GB image (its low mark is 10 GB free).
	dir := t.TempDir()
	img, mnt := filepath.Join(dir, "disk.img"), filepath.Join(dir, "disk")
	for _, c := range [][]string{{"truncate", "-s", "24G", img}, {"mkfs.ext4", "-q", "-F", img}, {"mkdir", "-p", mnt}, {"mount", "-o", "loop", img, mnt}} {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", c, err, out)
		}
	}
	t.Cleanup(func() { _ = exec.Command("umount", "-l", mnt).Run() })
	t.Setenv("REALDOCKER_DIR", mnt)

	l := newLab(t)
	var as []realApp
	for _, id := range []string{"ntfy", "duplicati", "vaultwarden", "uptime-kuma", "kopia"} {
		i := slices.IndexFunc(apps, func(a realApp) bool { return a.id == id })
		as = append(as, apps[i])
	}
	t.Cleanup(func() {
		if t.Failed() {
			l.keepReport()
		}
		_, _ = l.try("uninstall", "--data", "--apply")
	})
	docker(t, "pull", "binwiederhier/ntfy:"+ntfyOld)
	docker(t, "tag", "binwiederhier/ntfy:"+ntfyOld, "binwiederhier/ntfy:latest")
	l.run("install", "ntfy", "vaultwarden", "uptime-kuma", "kopia", "--apply")
	l.setEnv("HOMELAB_BASELINE", "small")
	l.setEnv("WATCHTOWER_SCHEDULE", fmt.Sprintf("0 0 %d * * *", (time.Now().UTC().Hour()+12)%24))
	l.setEnv("DISK_WARN_PERCENT", "50")
	l.run("up", "--apply")
	l.up(as)
	l.run("notify", "setup", "--apply")
	// Kopia's seed restores through Kopia's own API into restore-test, which Duplicati's restore test removes when
	// it passes. Run as root, recovery-staging is root's, so the folder is made and given to Kopia's account here,
	// as homelab restore-test does before each of its own restores.
	giveRestoreTo := func() {
		dir := filepath.Join(l.root, "recovery-staging", "restore-test")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if os.Geteuid() == 0 {
			uid, _ := strconv.Atoi(l.env("PUID"))
			gid, _ := strconv.Atoi(l.env("PGID"))
			_ = os.Lchown(dir, uid, gid)
		}
	}
	for _, a := range as {
		if a.id == "kopia" {
			giveRestoreTo()
		}
		if a.seed != nil {
			if err := a.seed(l); err != nil {
				t.Fatalf("%s: %v", a.id, err)
			}
		}
	}
	if out, err := l.try("watchdog"); err != nil {
		t.Fatalf("the first watchdog run found something wrong:\n%s", tail(out, 20))
	}

	s := &stress{l: l, steps: map[string]*tally{}}
	start := time.Now()
	for round := 1; time.Since(start) < budget; round++ {
		t.Logf("round %d, %s in", round, time.Since(start).Round(time.Minute))
		s.step("the watchdog restarts an app that hung", 10*time.Minute, s.hung)
		s.step("the watchdog puts back an app that was removed", 5*time.Minute, s.removed)
		s.step("the nightly backup", 10*time.Minute, func() error { return s.cli("backup", "--apply") })
		s.step("the watchdog while the backup runs", 15*time.Minute, s.overlap)
		s.step("Kopia's restore test", 5*time.Minute, s.restoreTest)
		s.step("an update, then its rollback", 15*time.Minute, s.updateAndBack)
		s.step("a disk getting full, then low, then freed", 10*time.Minute, s.disk)
		s.rounds = round
	}
	report := s.report(time.Since(start))
	t.Log("\n" + report)
	if dir := os.Getenv("REALDOCKER_ARTIFACTS"); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, "stress-report.txt"), []byte(report), 0o644)
	}
	for name, c := range s.steps {
		if c.failed > 0 || c.stalled > 0 {
			t.Errorf("%s: %d of %d failed, %d stalled", name, c.failed, c.runs, c.stalled)
		}
	}
}

// stress keeps each step's count across the rounds.
type stress struct {
	l      *lab
	steps  map[string]*tally
	rounds int
}

type tally struct {
	runs, failed, stalled int
	worst, total          time.Duration
	why                   map[string]int
}

// step runs fn once, timed: a failure or a run past limit is counted, and the run goes on.
func (s *stress) step(name string, limit time.Duration, fn func() error) {
	c := s.steps[name]
	if c == nil {
		c = &tally{why: map[string]int{}}
		s.steps[name] = c
	}
	began := time.Now()
	done := make(chan error, 1)
	go func() {
		sent := false
		// A helper of the life test's that fails the test (t.Fatal) ends this goroutine: counted, never a hang.
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("panic: %v", r)
			} else if !sent {
				done <- errors.New("a helper failed the test (see the log above)")
			}
		}()
		err := fn()
		sent = true
		done <- err
	}()
	var err error
	select {
	case err = <-done:
	case <-time.After(limit):
		c.stalled++
		err = fmt.Errorf("still running after %s", limit)
		c.why[err.Error()]++
		s.l.t.Logf("STALLED %s", name)
		err = <-done // the next step needs this one ended
	}
	took := time.Since(began)
	c.runs++
	c.total += took
	c.worst = max(c.worst, took)
	if err != nil {
		c.failed++
		why := strings.SplitN(err.Error(), "\n", 2)[0]
		c.why[why]++
		s.l.t.Logf("FAIL %s (%s): %v", name, took.Round(time.Second), err)
	}
}

func (s *stress) cli(args ...string) error {
	if out, err := s.l.try(args...); err != nil {
		return fmt.Errorf("homelab %s: %w\n%s", strings.Join(args, " "), err, tail(out, 15))
	}
	return nil
}

// state is an app's state and health from homelab status, as an error until it is running and well.
func (s *stress) well(id string) error {
	out, err := s.l.try("status", "--json")
	if err != nil {
		return fmt.Errorf("status: %w", err)
	}
	var line struct {
		Data struct {
			Apps []statusApp `json:"apps"`
		} `json:"data"`
	}
	for _, row := range strings.Split(out, "\n") {
		if strings.HasPrefix(row, "{") && json.Unmarshal([]byte(row), &line) == nil && len(line.Data.Apps) > 0 {
			break
		}
	}
	for _, a := range line.Data.Apps {
		if a.ID == id {
			if a.State != "running" || a.Health == "starting" || a.Health == "unhealthy" {
				return fmt.Errorf("%s is %s %s", id, a.State, a.Health)
			}
			return nil
		}
	}
	return fmt.Errorf("%s is not in status", id)
}

// container is an app's running container, as an error rather than the end of the test (steps run beside it).
func (s *stress) container(id string) (string, error) {
	out, err := exec.Command("docker", "ps", "--filter", "label=com.docker.compose.service="+id, "--format", "{{.Names}}").Output()
	name, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if err != nil || name == "" {
		return "", fmt.Errorf("no running container for %s: %v", id, err)
	}
	return name, nil
}

func (s *stress) image(id string) (string, error) {
	name, err := s.container(id)
	if err != nil {
		return "", err
	}
	out, err := exec.Command("docker", "inspect", "--format", "{{.Image}}", name).Output()
	return strings.TrimSpace(string(out)), err
}

// docker runs verb on an app's running container.
func (s *stress) docker(verb, flag, value, id string) ([]byte, error) {
	name, err := s.container(id)
	if err != nil {
		return nil, err
	}
	args := []string{verb, flag}
	if value != "" {
		args = append(args, value)
	}
	return exec.Command("docker", append(args, name)...).CombinedOutput()
}

func until(limit time.Duration, fn func() error) error {
	deadline := time.Now().Add(limit)
	for {
		err := fn()
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(5 * time.Second)
	}
}

// alerts are the titles ntfy holds on the watchdog's topic since t.
func (s *stress) alerts(since time.Time) ([]string, error) {
	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/tunnel-watchdog/json?poll=1&since=%d", s.l.url("ntfy"), since.Unix()), nil)
	req.Header.Set("Authorization", "Bearer "+s.l.env("NTFY_READ_TOKEN"))
	resp, err := web.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("reading the alerts: %s", resp.Status)
	}
	var titles []string
	for _, row := range strings.Split(string(data), "\n") {
		var m struct{ Event, Title string }
		if json.Unmarshal([]byte(row), &m) == nil && m.Event == "message" {
			titles = append(titles, m.Title)
		}
	}
	return titles, nil
}

// once is whether exactly one of the alerts since t has the title, waiting a little for it to arrive.
func (s *stress) once(since time.Time, title string) error {
	return until(30*time.Second, func() error {
		got, err := s.alerts(since)
		if err != nil {
			return err
		}
		if n := countOf(got, title); n != 1 {
			return fmt.Errorf("%d alerts %q, want 1, among %q", n, title, got)
		}
		return nil
	})
}

func countOf(titles []string, title string) int {
	n := 0
	for _, x := range titles {
		if strings.Contains(x, title) {
			n++
		}
	}
	return n
}

// hung: Vaultwarden stopped answering (SIGSTOP); once Docker calls it unhealthy, the watchdog restarts it within
// two runs (it waits for two unwell checks in a row), and says so once.
func (s *stress) hung() error {
	// The watchdog restarts an app at most once in six hours (healEvery); the rounds come faster, so the note of
	// the last restart is set back past that, as six hours passing would.
	if err := s.ageHeals(7 * time.Hour); err != nil {
		return err
	}
	since := time.Now()
	if out, err := s.docker("kill", "--signal", "STOP", "vaultwarden"); err != nil {
		return fmt.Errorf("docker kill: %v %s", err, out)
	}
	// Whatever happens, the next step starts with Vaultwarden answering: thawed if still stopped, else restarted.
	defer func() {
		if s.well("vaultwarden") != nil {
			if c, err := s.container("vaultwarden"); err == nil {
				_ = exec.Command("docker", "kill", "--signal", "CONT", c).Run()
				_ = exec.Command("docker", "restart", c).Run()
				_ = until(3*time.Minute, func() error { return s.well("vaultwarden") })
			}
		}
	}()
	if err := until(6*time.Minute, func() error {
		if err := s.well("vaultwarden"); err == nil || !strings.Contains(err.Error(), "unhealthy") {
			return fmt.Errorf("not unhealthy yet: %v", err)
		}
		return nil
	}); err != nil {
		return err
	}
	for i := 0; i < 3 && s.well("vaultwarden") != nil; i++ {
		_, _ = s.l.try("watchdog")
	}
	if err := until(3*time.Minute, func() error { return s.well("vaultwarden") }); err != nil {
		return fmt.Errorf("after three watchdog runs: %w", err)
	}
	return s.once(since, "restarted an app that hung")
}

// ageHeals sets back each restart the watchdog noted (data/healed.json) by d.
func (s *stress) ageHeals(d time.Duration) error {
	p := filepath.Join(s.l.root, "data", "healed.json")
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	last := map[string]time.Time{}
	if err := json.Unmarshal(data, &last); err != nil {
		return fmt.Errorf("healed.json: %w", err)
	}
	for id, t := range last {
		last[id] = t.Add(-d)
	}
	data, err = json.Marshal(last)
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// removed: Uptime Kuma's container removed behind the homelab's back; the next watchdog run puts it back.
func (s *stress) removed() error {
	if out, err := s.docker("rm", "-f", "", "uptime-kuma"); err != nil {
		return fmt.Errorf("docker rm: %v %s", err, out)
	}
	for i := 0; i < 2 && s.well("uptime-kuma") != nil; i++ {
		_, _ = s.l.try("watchdog")
	}
	return until(3*time.Minute, func() error { return s.well("uptime-kuma") })
}

// overlap: the nightly backup and a watchdog run at once, as the 15-minute watchdog meets the backup on a Mac:
// both end, both well, and no app is left stopped by the backup's pause.
func (s *stress) overlap() error {
	backup := make(chan error, 1)
	go func() { backup <- s.cli("backup", "--apply") }()
	time.Sleep(3 * time.Second)
	watchdog := s.cli("watchdog")
	if err := <-backup; err != nil {
		return err
	}
	if watchdog != nil && !strings.Contains(watchdog.Error(), "backup") {
		return fmt.Errorf("the watchdog beside the backup: %w", watchdog)
	}
	for _, id := range []string{"ntfy", "vaultwarden", "uptime-kuma", "kopia"} {
		if err := until(3*time.Minute, func() error { return s.well(id) }); err != nil {
			return fmt.Errorf("after the backup: %w", err)
		}
	}
	return nil
}

// restoreTest: a fresh snapshot, then the restore test as its monthly reminder runs it.
func (s *stress) restoreTest() error {
	if err := kopiaAPI(s.l, "POST", "sources/upload?userName=homelab&host=homelab&path=/source/appdata", map[string]any{}, nil); err != nil {
		return fmt.Errorf("snapshot now: %w", err)
	}
	return s.cli("restore-test", "--auto", "--engine", "kopia")
}

// updateAndBack: ntfy updated to the newest, then rolled back to the version before, answering on its data
// each time (its alerts with it), and its updates released again for the next round.
func (s *stress) updateAndBack() error {
	before, err := s.image("ntfy")
	if err != nil {
		return err
	}
	if err := s.cli("update", "ntfy", "--apply"); err != nil {
		return err
	}
	if err := until(5*time.Minute, func() error { return s.well("ntfy") }); err != nil {
		return err
	}
	if now, _ := s.image("ntfy"); now == before {
		return errors.New("the update left ntfy where it was")
	}
	if err := s.cli("rollback", "ntfy", "--apply"); err != nil {
		return err
	}
	if err := until(5*time.Minute, func() error { return s.well("ntfy") }); err != nil {
		return err
	}
	if back, _ := s.image("ntfy"); back != before {
		return fmt.Errorf("the rollback put ntfy on %s, not %s", back, before)
	}
	if err := until(time.Minute, func() error { return checkNtfy(s.l) }); err != nil {
		return fmt.Errorf("ntfy after the rollback: %w", err)
	}
	return s.cli("updates", "release", "ntfy")
}

// disk: the homelab's disk filled past half (Getting full: one alert, not one per run), then under its low mark
// (the watchdog's disk check fails), then freed (the check passes, and it says recovered).
func (s *stress) disk() error {
	fill := filepath.Join(s.l.root, "stress-fill.bin")
	defer os.Remove(fill)
	var st syscall.Statfs_t
	if err := syscall.Statfs(s.l.root, &st); err != nil {
		return err
	}
	total, free := st.Blocks*uint64(st.Bsize), st.Bavail*uint64(st.Bsize)
	const gb = 1 << 30
	allocate := func(leave uint64) error {
		_ = os.Remove(fill)
		if free <= leave {
			return fmt.Errorf("only %d GB free to start", free/gb)
		}
		out, err := exec.Command("fallocate", "-l", fmt.Sprint(free-leave), fill).CombinedOutput()
		if err != nil {
			return fmt.Errorf("fallocate: %v %s", err, out)
		}
		return nil
	}
	since := time.Now()
	if err := allocate(total * 45 / 100); err != nil { // under half free, above the low mark
		return err
	}
	_, _ = s.l.try("watchdog")
	_, _ = s.l.try("watchdog")
	if err := s.once(since, "is getting full"); err != nil {
		return err
	}
	if err := allocate(6 * gb); err != nil { // under the 10 GB low mark
		return err
	}
	// A check alerts once it fails two runs in a row (health.State's Pending), so a blip of one run is quiet.
	for range 2 {
		out, err := s.l.try("watchdog")
		if err == nil || !strings.Contains(out, "disk space") {
			return fmt.Errorf("the watchdog with 6 GB free did not fail its disk check (%v):\n%s", err, tail(out, 15))
		}
	}
	if err := s.once(since, "something is down"); err != nil {
		return err
	}
	_ = os.Remove(fill)
	if out, err := s.l.try("watchdog"); err != nil {
		return fmt.Errorf("the watchdog after the disk was freed: %w\n%s", err, tail(out, 15))
	}
	return s.once(since, "recovered")
}

func (s *stress) report(took time.Duration) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The system side under stress: %d rounds in %s\n\n", s.rounds, took.Round(time.Minute))
	names := make([]string, 0, len(s.steps))
	for n := range s.steps {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		c := s.steps[n]
		fmt.Fprintf(&b, "%-50s %3d runs  %2d failed  %2d stalled  average %s, worst %s\n", n, c.runs, c.failed, c.stalled,
			(c.total / time.Duration(max(c.runs, 1))).Round(time.Second), c.worst.Round(time.Second))
		for why, k := range c.why {
			fmt.Fprintf(&b, "    %dx %s\n", k, why)
		}
	}
	return b.String()
}
