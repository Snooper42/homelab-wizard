package maccheck

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/asleep"
	"github.com/Snooper42/homelab-wizard/internal/banksync"
	"github.com/Snooper42/homelab-wizard/internal/bootcheck"
	"github.com/Snooper42/homelab-wizard/internal/crowdsec"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/logwatch"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/storage"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Checks are the items a command can prove, by number.
var Checks = []Check{
	{"0001", proxyGuards},
	{"0007", afterARestart},
	{"0037", notesOverTheTailnet},
	{"0045", soulseekBehindTheVPN},
	{"0046", musicReadOnly},
	{"0055", volumesMeasured},
	{"0058", noDeadNetwork},
	{"0076", oldContainersListed},
	{"0078", bigSavesLetThrough},
	{"0109", booksMoved},
	{"0116", adguardCopies},
	{"0121", othersWatched},
	{"0122", signInBackedUp},
	{"0133", certificateRenewed},
	{"0134", logsRead},
	{"0150", downloadAppsRest},
	{"0151", unusedAppsSleep},
	{"0177", oneProgram},
	{"0180", oneCopy},
	{"0187", filesWentIn},
	{"0193", offSiteBackups},
	{"0196", secureAddresses},
	{"0200", soulseekFolder},
	{"0201", bankRead},
	{"0238", recycleLeftAlone},
	{"0246", songsRead},
	{"0295", genresCounted},
	{"0306", betterCopies},
	{"0311", requestsArrive},
	{"0312", nothingStuck},
	{"0313", linksChecked},
	{"0315", brokenHandedBack},
	{"0318", linksProtected},
	{"0351", pythonInside},
	{"0354", drivesRead},
	{"0363", removedGone},
	{"0367", vpnAppsBack},
	{"0370", oneAtLogin},
	{"0372", restAfterRequest},
	{"0373", openedByAddress},
	{"0374", tidyStays},
}

// day is how old something done every day may be: a day, and the hours a night's jobs can take.
const day = 30 * time.Hour

var (
	noDocker     = cantTell("Docker didn't answer")
	notInstalled = cantTell("the app isn't running here")
)

// hours is how long ago at was, in whole hours.
func (m *Machine) hours(at time.Time) int { return int(m.Now.Sub(at).Hours()) }

// jsonFile reads one of the homelab's records.
func jsonFile(path string, into any) bool {
	b, err := os.ReadFile(path) // #nosec G304 -- one of the homelab's own records
	return err == nil && json.Unmarshal(b, into) == nil
}

func afterARestart(ctx context.Context, m *Machine) Result {
	r := bootcheck.Read(ctx, m.Run)
	var unread []string
	if r.FileVault == "" {
		unread = append(unread, "FileVault")
	}
	if r.AutoLogin == "" {
		unread = append(unread, "automatic login")
	}
	if r.AutoRestart == "" && !r.Laptop {
		unread = append(unread, "after a power cut")
	}
	if len(unread) > 0 {
		return cantTell("macOS didn't say: %s", strings.Join(unread, ", "))
	}
	login, power := "on", "on battery"
	if r.AutoLogin == "-" {
		login = "off"
	}
	if !r.Laptop {
		power = "starts again " + r.AutoRestart
	}
	return ok("FileVault %s, automatic login %s, after a power cut: %s", r.FileVault, login, power)
}

func notesOverTheTailnet(ctx context.Context, m *Machine) Result {
	if _, up := m.App("couchdb"); !up {
		return notInstalled
	}
	host := m.Env["TAILSCALE_HOST"]
	if host == "" {
		return cantTell("no tailnet address is set")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+net.JoinHostPort(host, cmp.Or(m.Env["COUCHDB_PORT"], "5984"))+"/", nil)
	if err != nil {
		return cantTell("the tailnet address can't be read")
	}
	resp, err := m.HTTP.Do(req)
	if err != nil {
		return no("CouchDB doesn't answer at its tailnet address")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		return no("answered %d, not 401", resp.StatusCode)
	}
	return ok("answers on the tailnet and asks for a login")
}

// addressService says only the address it was asked from. Both answers are compared and neither is said.
const addressService = "https://ipinfo.io/ip"

func soulseekBehindTheVPN(ctx context.Context, m *Machine) Result {
	c, up := m.App("slskd")
	if !up {
		return notInstalled
	}
	inside, err := m.Exec(ctx, c.Name, "wget", "-qO-", addressService)
	if err != nil || net.ParseIP(strings.TrimSpace(string(inside))) == nil {
		return cantTell("slskd couldn't ask for its address")
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, addressService, nil)
	resp, err := m.HTTP.Do(req)
	if err != nil {
		return cantTell("this machine couldn't ask for its address")
	}
	defer resp.Body.Close()
	house, _ := io.ReadAll(io.LimitReader(resp.Body, 100))
	if net.ParseIP(strings.TrimSpace(string(house))) == nil {
		return cantTell("this machine couldn't ask for its address")
	}
	if bytes.Equal(bytes.TrimSpace(inside), bytes.TrimSpace(house)) {
		return no("slskd has the house's own address")
	}
	shared, err := m.Exec(ctx, c.Name, "ls", "-A", "/shared")
	if err != nil {
		return cantTell("behind the VPN; its shared folder couldn't be read")
	}
	if n := len(strings.Fields(string(shared))); n > 0 {
		return no("behind the VPN, but it shares files")
	}
	return ok("behind the VPN, shares nothing")
}

func musicReadOnly(_ context.Context, m *Machine) Result {
	c, up := m.App("droppedneedle")
	if !up {
		return notInstalled
	}
	for _, mount := range c.Mounts {
		if mount.Target == "/music" {
			if mount.Writable {
				return no("it can write to Music")
			}
			return ok("running, and Music is read only to it")
		}
	}
	return no("it doesn't have Music")
}

func volumesMeasured(_ context.Context, m *Machine) Result {
	sizes := map[string]int64{}
	for _, v := range storage.Load(storage.Path(m.Root)).Volumes {
		sizes[v.App] = v.Bytes
	}
	asked, measured := 0, 0
	for app, volume := range map[string]string{"immich-server": "immich-pgdata", "moneymatter-backend": "moneymatter-db"} {
		if _, up := m.App(app); up {
			asked++
			if sizes[volume] > 0 {
				measured++
			}
		}
	}
	switch {
	case asked == 0:
		return cantTell("neither Immich nor MoneyMatter runs now")
	case measured < asked:
		return no("%d of %d databases have a size", measured, asked)
	}
	return ok("%d of %d databases have a size", measured, asked)
}

func noDeadNetwork(_ context.Context, m *Machine) Result {
	if !m.Up {
		return noDocker
	}
	// In a network that is gone or was made again under them, they run and nothing reaches them.
	cut := map[string]bool{}
	for _, c := range docker.CutOff(m.Containers) {
		cut[c.ID] = true
	}
	inside, dead := 0, 0
	for _, c := range m.Containers {
		shares, with := c.SharesWith(m.Containers)
		if !shares || !c.Running && !cut[c.ID] {
			continue
		}
		inside++
		if cut[c.ID] || with == nil || !with.Running {
			dead++
		}
	}
	switch {
	case inside == 0:
		return cantTell("no app uses the VPN's network now")
	case dead > 0:
		return no("%d of %d apps are cut off from the VPN's network", dead, inside)
	}
	return ok("%d apps in the VPN's network, all in the one that runs now", inside)
}

func oldContainersListed(ctx context.Context, m *Machine) Result {
	out, err := m.Self(ctx, "--json", "cleanup")
	var line struct {
		Type string `json:"type"`
		Data struct {
			Containers []json.RawMessage `json:"containers"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal([]byte(out), &line) != nil || line.Type != "cleanup-plan" || line.Data.Containers == nil {
		return cantTell("no list came back")
	}
	return ok("%d old containers listed", len(line.Data.Containers))
}

func bigSavesLetThrough(ctx context.Context, m *Machine) Result {
	c, up := m.App("crowdsec")
	if !up {
		return notInstalled
	}
	out, err := m.Exec(ctx, c.Name, crowdsec.AlertsCommand...)
	if err != nil {
		return cantTell("CrowdSec didn't list its alerts")
	}
	if _, err := crowdsec.ParseAlerts(out); err != nil {
		return cantTell("CrowdSec's list couldn't be read")
	}
	if n := bytes.Count(out, []byte("too_many_args")); n > 0 {
		return no("a big save was refused in the last 7 days")
	}
	return ok("no big save refused in the last 7 days")
}

func booksMoved(_ context.Context, m *Machine) Result {
	c, up := m.App("calibre-web")
	if !up {
		return notInstalled
	}
	if !strings.Contains(c.Image, "calibre-web-automated") {
		return no("the app from before still runs")
	}
	for _, f := range []string{"app.db", "metadata.db"} {
		if st, err := os.Stat(filepath.Join(m.Staging, "calibre-web-before-automated", f)); err != nil || st.Size() == 0 {
			return cantTell("the new one runs; no copy from before the move")
		}
	}
	return ok("the new one runs; both copies from before the move are kept")
}

func adguardCopies(ctx context.Context, m *Machine) Result {
	if _, up := m.App("adguard-home"); !up {
		return notInstalled
	}
	switch out, err := m.Self(ctx, "adguard", "restore"); {
	case err != nil:
		return no("the copies couldn't be read")
	case strings.Contains(out, "nothing to put back"):
		return ok("nothing to put back")
	default:
		return cantTell("an older copy differs: putting it back is a step of its own")
	}
}

func othersWatched(ctx context.Context, m *Machine) Result {
	switch out, err := m.Self(ctx, "outside"); {
	case err != nil:
		return no("one of the watched containers fails its check")
	case strings.Contains(out, "checks passed"):
		return ok("every watched container passes")
	default:
		return cantTell("none is watched")
	}
}

func signInBackedUp(_ context.Context, m *Machine) Result {
	if _, up := m.App("pocket-id"); !up {
		return notInstalled
	}
	files, _ := filepath.Glob(filepath.Join(m.Staging, "databases", "pocket-id", "*.sqlite.gz"))
	var last time.Time
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && st.Size() > 0 && st.ModTime().After(last) {
			last = st.ModTime()
		}
	}
	switch {
	case last.IsZero():
		return no("no copy of its database")
	case m.Now.Sub(last) > day:
		return no("its last copy is %d hours old", m.hours(last))
	}
	return ok("%d copies, the last %d hours ago", len(files), m.hours(last))
}

// proxyTLS is how the proxy is asked: against this machine's own list of who may sign, which tests stand in for.
var proxyTLS = &tls.Config{MinVersion: tls.VersionTLS12}

func certificateRenewed(ctx context.Context, m *Machine) Result {
	dom := m.Env["HOMELAB_DOMAIN"]
	if dom == "" {
		return cantTell("no domain is set")
	}
	addr := m.Env["LAN_BIND_IP"]
	if addr == "" || addr == "0.0.0.0" {
		addr = "127.0.0.1"
	}
	conf := proxyTLS.Clone()
	conf.ServerName = "npm." + dom
	conn, err := (&tls.Dialer{Config: conf}).DialContext(ctx, "tcp", net.JoinHostPort(addr, cmp.Or(m.Env["NPM_HTTPS_PORT"], "443")))
	if err != nil {
		return no("no good certificate is served")
	}
	defer conn.Close()
	left := int(conn.(*tls.Conn).ConnectionState().PeerCertificates[0].NotAfter.Sub(m.Now).Hours() / 24)
	if left < 29 {
		return no("%d days left", left)
	}
	return ok("%d days left", left)
}

func logsRead(_ context.Context, m *Machine) Result {
	f := logwatch.Load(m.Root)
	switch {
	case f.At.IsZero():
		return cantTell("the logs haven't been looked through yet")
	case m.Now.Sub(f.At) > day:
		return no("the last look was %d hours ago", m.hours(f.At))
	}
	return ok("looked %d hours ago: %d apps with a problem, %d keys refused", m.hours(f.At), len(f.Apps), len(f.Keys))
}

func downloadAppsRest(_ context.Context, m *Machine) Result {
	if !m.Up {
		return noDocker
	}
	kept, up := stopped.Load(stopped.Path(m.Root)), 0
	resting := 0
	for _, id := range []string{"sonarr", "radarr", "lidarr", "prowlarr", "bazarr"} {
		if _, runs := m.App(id); runs {
			up++
		} else if kept[id].Why == "tidy" {
			resting++
		}
	}
	if up == 0 && resting > 0 {
		return ok("%d resting, none running", resting)
	}
	return cantTell("%d running, %d resting: they run while something is wanted", up, resting)
}

func unusedAppsSleep(ctx context.Context, m *Machine) Result {
	all, err := asleep.Sleeping(m.Root, nil)
	if err != nil {
		return cantTell("the list couldn't be read")
	}
	kept, may, asleepNow := stopped.Load(stopped.Path(m.Root)), 0, 0
	for _, id := range all {
		if _, runs := m.App(id); runs {
			may++
		} else if kept[id].Why == asleep.Why {
			may++
			asleepNow++
		}
	}
	if may == 0 {
		return cantTell("no app here may sleep")
	}
	memory := "memory not read"
	if b, read := m.Memory(ctx); read {
		memory = strconv.FormatFloat(float64(b)/(1<<30), 'f', 1, 64) + " GB for the whole homelab"
	}
	if asleepNow == 0 {
		return cantTell("%d may sleep, none asleep now; %s", may, memory)
	}
	return ok("%d of %d asleep; %s", asleepNow, may, memory)
}

// jobWait is how long one of the app's own jobs is given to end before it counts.
var jobWait = 15 * time.Second

// oneProgram is whether one Homelab Wizard runs, its window open or not. A job it started itself comes and goes and is
// no second one, unless it stays.
func oneProgram(ctx context.Context, m *Machine) Result {
	programs, jobs, read := m.programs(ctx)
	if read && programs == 1 && len(jobs) > 0 {
		select {
		case <-ctx.Done():
		case <-time.After(jobWait):
		}
		before := jobs
		programs, jobs, read = m.programs(ctx)
		jobs = slices.DeleteFunc(jobs, func(pid string) bool { return !slices.Contains(before, pid) })
	}
	switch {
	case !read:
		return cantTell("the running programs couldn't be read")
	case programs == 0:
		return no("none runs")
	case programs > 1:
		return no("%d programs", programs)
	case len(jobs) > 0:
		return cantTell("1 program, with %d of its own jobs at work: run this again later", len(jobs))
	}
	return ok("1 program")
}

// programs is how many Homelab Wizards run, and the process ids of what they started themselves.
func (m *Machine) programs(ctx context.Context) (programs int, jobs []string, read bool) {
	out, err := m.Run(ctx, "ps", "-axo", "pid=,ppid=,comm=")
	if err != nil {
		return 0, nil, false
	}
	parent := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		pid, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		ppid, path, _ := strings.Cut(strings.TrimSpace(rest), " ")
		path = strings.TrimSpace(path)
		if base := path[strings.LastIndex(path, "/")+1:]; strings.Contains(path, "/Homelab Wizard.app/") || base == "homelab" || base == "homelab-wizard" {
			parent[pid] = ppid
		}
	}
	for pid, ppid := range parent {
		if _, ours := parent[ppid]; pid == strconv.Itoa(m.PID) || ppid == strconv.Itoa(m.PID) {
			continue // this command
		} else if ours {
			jobs = append(jobs, pid)
		} else {
			programs++
		}
	}
	return programs, jobs, true
}

func oneCopy(ctx context.Context, m *Machine) Result {
	out, err := m.Run(ctx, "mdfind", "kMDItemFSName == 'Homelab Wizard.app'")
	if err != nil {
		return cantTell("Spotlight didn't answer")
	}
	copies := 0
	for _, p := range strings.Split(string(out), "\n") {
		// One inside an app (its background helper) is part of it, not another copy.
		if p = strings.TrimSpace(p); p != "" && !strings.Contains(filepath.Dir(p), ".app") {
			copies++
		}
	}
	switch copies {
	case 0:
		return cantTell("Spotlight knows of none")
	case 1:
		return ok("1 copy of the app")
	}
	return no("%d copies of the app", copies)
}

func filesWentIn(ctx context.Context, m *Machine) Result {
	behind, unfinished, err := m.Files(ctx)
	switch {
	case err != nil:
		return cantTell("the homelab's files couldn't be compared")
	case unfinished:
		return no("the last update stopped partway")
	case behind > 0:
		return no("%d changes behind the newest known here", behind)
	}
	return ok("the files are up to date, no update left halfway")
}

func offSiteBackups(ctx context.Context, m *Machine) Result {
	if _, up := m.App("duplicati"); !up {
		return notInstalled
	}
	out, err := m.Self(ctx, "--json", "duplicati", "jobs")
	var line struct {
		Type string          `json:"type"`
		Data []duplicati.Job `json:"data"`
	}
	if err != nil || json.Unmarshal([]byte(out), &line) != nil || line.Type != "jobs" {
		return cantTell("Duplicati didn't list its backups")
	}
	if len(line.Data) == 0 {
		return cantTell("no off-site backup is set up")
	}
	fine, last := 0, 0
	for _, j := range line.Data {
		if j.State == "ok" && m.Now.Sub(j.LastFinished) <= day {
			fine++
			last = max(last, m.hours(j.LastFinished))
		}
	}
	if fine < len(line.Data) {
		return no("%d of %d finished in the last day", fine, len(line.Data))
	}
	return ok("%d of %d finished, the oldest %d hours ago", fine, len(line.Data), last)
}

func loginItem(ctx context.Context, m *Machine) Result {
	l := schedule.Launchd{Dir: filepath.Join(m.Home, "Library", "LaunchAgents"), Session: schedule.SessionDir(m.Home), Domain: "gui/" + strconv.Itoa(m.UID), Run: func(args ...string) ([]byte, error) {
		return m.Run(ctx, "launchctl", args...)
	}}
	const label = "com.homelab.agent"
	s := l.Status(label)
	switch {
	case !s.Loaded:
		return no("nothing runs in the background")
	case l.InSession(label) && l.Runs(label, "Contents/MacOS/homelab-wizard") && s.State == "running":
		return ok("one Homelab Wizard, which opens at login")
	case !l.FromApp(label) && l.Runs(label, "Contents/MacOS/homelab-wizard"):
		return no("one Homelab Wizard runs, but Login Items doesn't list it as its own: %s", whyOld(m))
	case !l.FromApp(label):
		return no("it runs as the old homelab, not as Homelab Wizard: %s", whyOld(m))
	case s.State != "running":
		return no("Homelab Wizard's helper is there but doesn't run")
	}
	return ok("it runs as Homelab Wizard's own")
}

// loginNote is the app's note of moving into Login Items (app/loginitem.go).
func loginNote(m *Machine) string {
	return filepath.Join(m.Home, "Library", "Application Support", "Homelab Wizard", "login-item.json")
}

// whyOld is why the old helper still runs, by the app's note of its last try (app/loginitem.go), in words that show
// nothing of the note itself.
func whyOld(m *Machine) string {
	var note struct {
		Result string `json:"result"`
	}
	if !jsonFile(loginNote(m), &note) {
		return "the app hasn't tried to move it over"
	}
	switch {
	case note.Result == "registered":
		return "it was moved over, and came back"
	case strings.Contains(note.Result, "waiting for approval"):
		return "Homelab Wizard is off in Login Items"
	case strings.Contains(note.Result, "not permitted"):
		return "macOS refused it"
	case strings.Contains(note.Result, "not enabled"):
		return "macOS didn't turn Homelab Wizard on"
	case strings.Contains(note.Result, "stays"):
		return "the old one couldn't be stopped"
	}
	return "moving it over failed"
}

func secureAddresses(ctx context.Context, m *Machine) Result {
	switch out, err := m.Self(ctx, "domain", "repair"); {
	case err != nil:
		return no("an app has no secure address")
	case strings.Contains(out, "every running app opens"):
		return ok("every running app has its secure address")
	default:
		return cantTell("no domain to check")
	}
}

// needs is Needs you's list of downloads; false before the first sweep.
func (m *Machine) needs() ([]media.Need, bool) {
	var list []media.Need
	return list, jsonFile(media.NeedsPath(m.Root), &list)
}

func soulseekFolder(_ context.Context, m *Machine) Result {
	if _, up := m.App("slskd"); !up {
		return notInstalled
	}
	list, read := m.needs()
	if !read {
		return cantTell("Downloads hasn't been looked through yet")
	}
	for _, n := range list {
		if n.Name == "soulseek" || n.Name == "droppedneedle" {
			return no("the app's own folder is in Needs you")
		}
	}
	if st, err := os.Stat(filepath.Join(m.Env["DOWNLOADS_ROOT"], "soulseek")); m.Env["DOWNLOADS_ROOT"] == "" || err != nil || !st.IsDir() {
		return cantTell("not in Needs you; its folder couldn't be seen from here")
	}
	return ok("its folder is there, and not in Needs you")
}

func bankRead(_ context.Context, m *Machine) Result {
	if !banksync.BanksOf(m.Env).On() {
		return cantTell("no bank is connected")
	}
	s := banksync.Load(m.Root)
	switch {
	case s.Refused:
		return no("the bank link was turned away")
	case s.Last.IsZero():
		return no("never read")
	case m.Now.Sub(s.Last) > day:
		return no("last read %d hours ago", m.hours(s.Last))
	}
	return ok("read %d hours ago", m.hours(s.Last))
}

func recycleLeftAlone(_ context.Context, m *Machine) Result {
	list, read := m.needs()
	if !read {
		return cantTell("Downloads hasn't been looked through yet")
	}
	for _, n := range list {
		if strings.Contains(filepath.ToSlash(n.Path)+"/", "/recycle/") {
			return no("a replaced album is in Needs you")
		}
	}
	return ok("nothing replaced is in Needs you")
}

func songsRead(_ context.Context, m *Machine) Result {
	var g struct {
		Last  time.Time `json:"last"`
		Songs map[string]struct {
			Bad string `json:"bad"`
		} `json:"songs"`
	}
	if !jsonFile(filepath.Join(m.Root, "data", "music-guard.json"), &g) || len(g.Songs) == 0 {
		return cantTell("no song read yet")
	}
	bad := 0
	for _, s := range g.Songs {
		if s.Bad != "" {
			bad++
		}
	}
	if m.Now.Sub(g.Last) > 3*24*time.Hour {
		return no("%d songs read, none in the last %d hours", len(g.Songs), m.hours(g.Last))
	}
	return ok("%d songs read, %d to look at", len(g.Songs), bad)
}

func genresCounted(_ context.Context, m *Machine) Result {
	count := func(kind string) int {
		var titles map[string]string
		jsonFile(filepath.Join(m.Home, ".homelab-media", "genres-"+kind+".json"), &titles)
		return len(titles)
	}
	movies, tv := count("movies"), count("tv")
	if movies == 0 || tv == 0 {
		return cantTell("%d films and %d shows counted: press Count in Library", movies, tv)
	}
	return ok("%d films and %d shows counted", movies, tv)
}

func betterCopies(_ context.Context, m *Machine) Result {
	b := wiring.LoadBest(wiring.BestPath(m.Root))
	if !b.On {
		return cantTell("Best versions is off")
	}
	stuck, better := 0, 0
	for _, t := range b.Titles {
		if t.Never > 0 {
			stuck++
		}
	}
	for _, d := range b.Done {
		if d.Better {
			better++
		}
	}
	if len(b.Done) == 0 {
		return cantTell("none arrived yet, %d being tried again", stuck)
	}
	return ok("%d arrived lately, %d of them better; %d being tried again", len(b.Done), better, stuck)
}

// seerrPort is where Seerr listens in its container.
const seerrPort = 5055

// seerr asks it with the key in its own settings, which stays in the request.
func (m *Machine) seerr(ctx context.Context, c docker.Container, path string, into any) bool {
	var key string
	for _, mount := range c.Mounts {
		var s struct {
			Main struct {
				APIKey string `json:"apiKey"`
			} `json:"main"`
		}
		if mount.Target == "/app/config" && jsonFile(filepath.Join(mount.Source, "settings.json"), &s) {
			key = s.Main.APIKey
		}
	}
	port := 0
	for _, p := range c.Ports {
		if p.Port == seerrPort {
			port = p.HostPort
		}
	}
	if key == "" || port == 0 {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+strconv.Itoa(port)+"/api/v1"+path, nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-Api-Key", key)
	resp, err := m.HTTP.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(into) == nil
}

func requestsArrive(ctx context.Context, m *Machine) Result {
	c, up := m.App("seerr")
	if !up {
		return notInstalled
	}
	var count struct {
		Total      int `json:"total"`
		Processing int `json:"processing"`
		Available  int `json:"available"`
		// Seerr closes a request as completed once it is there, and then no longer counts it as available. An older one
		// doesn't say how many.
		Completed *int `json:"completed"`
	}
	var waiting struct {
		Results []struct {
			Created time.Time `json:"createdAt"`
		} `json:"results"`
	}
	if !m.seerr(ctx, c, "/request/count", &count) || !m.seerr(ctx, c, "/request?take=100&sort=added&filter=processing", &waiting) {
		return cantTell("Seerr didn't say")
	}
	arrived := count.Available
	if count.Completed != nil {
		arrived += *count.Completed
	}
	long := 0
	for _, r := range waiting.Results {
		if m.Now.Sub(r.Created) > 24*time.Hour {
			long++
		}
	}
	switch {
	case count.Total == 0:
		return cantTell("nothing was asked for")
	case arrived == 0 && count.Completed == nil:
		return cantTell("this Seerr doesn't say how many of %d arrived", count.Total)
	case arrived == 0:
		return no("none of %d arrived", count.Total)
	case long > 0: // one not out yet waits as well as one that is stuck
		return cantTell("%d of %d arrived, %d waiting over a day", arrived, count.Total, long)
	}
	return ok("%d of %d arrived, %d on the way", arrived, count.Total, count.Processing)
}

func nothingStuck(_ context.Context, m *Machine) Result {
	b := wiring.LoadBest(wiring.BestPath(m.Root))
	if !b.On {
		return cantTell("Best versions is off")
	}
	if n := b.NotArriving(wiring.LoadFiled(wiring.FiledPath(m.Root)), m.Now); n > 0 {
		return no("nothing arrives: %d sent several times", n)
	}
	var a struct {
		Restarted time.Time `json:"restarted"`
		Refused   bool      `json:"refused"`
	}
	if jsonFile(filepath.Join(m.Root, "data", "links-stuck.json"), &a) {
		if a.Refused {
			return no("TorBox turned the key down")
		}
		if !a.Restarted.IsZero() {
			return ok("requests arrive; restarted by itself %d hours ago", m.hours(a.Restarted))
		}
	}
	return ok("requests arrive, no restart needed")
}

func linksChecked(_ context.Context, m *Machine) Result {
	r := links.LoadReport(links.CheckPath(m.Root))
	switch {
	case r == nil:
		return cantTell("no check yet")
	case m.Now.Sub(r.CheckedAt) > day:
		return no("the last check was %d hours ago", m.hours(r.CheckedAt))
	case r.Playing == 0:
		return no("the check saw no link that plays")
	}
	return ok("%d play, %d broken, checked %d hours ago", r.Playing, r.Broken, m.hours(r.CheckedAt))
}
