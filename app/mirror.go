package main

// The mirror: this app on another computer, showing the homelab's computer (the host) 1:1 and
// running no homelab of its own. Paired once with a code from the host (Settings › Phones), as a
// phone is; then every screen's call goes to the host's companion (homelab serve), and the host's
// changes come back as events. What acts on this computer (its look, its own updates, a file
// saved here) stays here, and what needs someone at the host says so (companion.OnlyOnHost).

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/hashicorp/mdns"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// mirrorConf is the pairing this computer keeps with its host, in a file only this account reads
// (the owner's pick, Dec 3: a private file, not the system's keychain).
type mirrorConf struct {
	URL   string `json:"url"`   // the host's companion: https://… where changes can be made
	Token string `json:"token"` // as a phone's: it stops working once removed on the host
	Host  string `json:"host"`  // the host's name ("Mac mini")
	Via   string `json:"via"`   // "wifi" or "tailscale"
	OS    string `json:"os"`    // the host's system (darwin, linux, windows)
}

// mirrorFile is where the pairing is kept: this account's own settings folder.
var mirrorFile = func() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Homelab Wizard", "mirror.json")
}

func loadMirror() *mirrorConf {
	path := mirrorFile()
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path) // #nosec G304 -- this account's own settings folder
	if err != nil {
		return nil
	}
	var c mirrorConf
	if json.Unmarshal(b, &c) != nil || c.URL == "" || c.Token == "" {
		return nil
	}
	return &c
}

// saveMirror writes the pairing readable by this account alone (0600, in a 0700 folder), whole or
// not at all.
func saveMirror(c mirrorConf) error {
	path := mirrorFile()
	if path == "" {
		return errors.New("this computer has no settings folder to keep the pairing in")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// mirror is the host this app mirrors, nil when it runs the homelab here.
type mirror struct {
	mu   sync.Mutex
	conf *mirrorConf
	up   bool // the host answered last time
	// gone is the host that removed this computer, until it pairs again or
	// forgets the host itself.
	gone string
	// following: followHost runs (one at a time).
	following bool
	// running are the goroutines reading the host (its stream, an answer's events after its result).
	running sync.WaitGroup
	http    *http.Client
}

var hostMirror = &mirror{conf: loadMirror(), http: &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()}}

func (m *mirror) get() *mirrorConf {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.conf == nil {
		return nil
	}
	c := *m.conf
	return &c
}

func (m *mirror) set(c *mirrorConf) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.conf, m.gone = c, ""
}

// removed says why there is no host: the one that removed this computer, or none was paired.
func (m *mirror) removed() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gone == "" {
		return errors.New("this computer mirrors no homelab")
	}
	return errors.New(m.gone + " no longer knows this computer: pair it again")
}

// reached records whether the host answered, and tells the window when that changes (the foot).
func (a *App) reached(up bool) {
	hostMirror.mu.Lock()
	was := hostMirror.up
	hostMirror.up = up
	hostMirror.mu.Unlock()
	if was != up && a.ctx != nil {
		emitEvent(a.ctx, "mirror:state", a.MirrorState())
	}
}

// MirrorInfo is what the window knows of the mirror: whether this app mirrors a host, which, how
// it reaches it, and what stays where.
type MirrorInfo struct {
	Connected bool   `json:"connected"`
	Host      string `json:"host,omitempty"`
	Via       string `json:"via,omitempty"`
	// Reachable: the host answered the last call or the stream of its changes.
	Reachable bool `json:"reachable"`
	// OnTheMirror are the methods this computer does itself; HostOnly those that need someone at the host.
	OnTheMirror []string `json:"onTheMirror"`
	HostOnly    []string `json:"hostOnly"`
	// HostOnlyJobs are Library's jobs ("kind action") that need someone at the host (companion.OnlyOnHostJobs).
	HostOnlyJobs []string `json:"hostOnlyJobs"`
}

// MirrorState says whether this app mirrors a host.
func (a *App) MirrorState() MirrorInfo {
	info := MirrorInfo{OnTheMirror: slices.Clone(companion.OnTheMirror), HostOnly: slices.Clone(companion.OnlyOnHost), HostOnlyJobs: slices.Clone(companion.OnlyOnHostJobs)}
	if c := hostMirror.get(); c != nil {
		hostMirror.mu.Lock()
		info.Connected, info.Host, info.Via, info.Reachable = true, c.Host, c.Via, hostMirror.up
		hostMirror.mu.Unlock()
	}
	return info
}

// MirrorFound is a homelab this computer can mirror: its computer's name, where it answers, and
// how ("wifi": Bonjour on the same network; "tailscale": a device on the tailnet).
type MirrorFound struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Via     string `json:"via"`
	Version string `json:"version,omitempty"`
}

// MirrorFind looks for homelabs: Bonjour on this network, and the devices on the tailnet when
// this computer is on one. A few seconds; what answers, each once.
func (a *App) MirrorFind() []MirrorFound {
	ctx, cancel := context.WithTimeout(a.ctx, 6*time.Second)
	defer cancel()
	var mu sync.Mutex
	var out []MirrorFound
	add := func(f MirrorFound) {
		mu.Lock()
		defer mu.Unlock()
		if !slices.ContainsFunc(out, func(o MirrorFound) bool { return o.URL == f.URL }) {
			out = append(out, f)
		}
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); lookOnWiFi(ctx, hostMirror.http, add) }()
	go func() { defer wg.Done(); findOnTailnet(ctx, hostMirror.http, tailnetPeers(ctx), add) }()
	wg.Wait()
	slices.SortStableFunc(out, func(x, y MirrorFound) int {
		if x.Via != y.Via {
			return strings.Compare(viaOrder(x.Via), viaOrder(y.Via))
		}
		return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	})
	return out
}

// lookOnWiFi is findOnWiFi; a test stands in for Bonjour.
var lookOnWiFi = findOnWiFi

func viaOrder(via string) string {
	if via == "wifi" {
		return "0"
	}
	return "1"
}

// hello asks base's /api/hello; ok only when a homelab answered.
func hello(ctx context.Context, client *http.Client, base string) (companion.Hello, bool) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/api/hello", nil)
	if err != nil {
		return companion.Hello{}, false
	}
	res, err := client.Do(req)
	if err != nil {
		return companion.Hello{}, false
	}
	defer res.Body.Close()
	var h companion.Hello
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&h) != nil || h.App != "homelab-wizard" {
		return companion.Hello{}, false
	}
	return h, true
}

// findOnWiFi browses Bonjour for companion.BonjourType. Each host is offered at its https address
// (secure=, where changes can be made) when that answers from here, else at its home address.
func findOnWiFi(ctx context.Context, client *http.Client, add func(MirrorFound)) {
	entries := make(chan *mdns.ServiceEntry, 16)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for e := range entries {
			name, base, secure := bonjourEntry(e)
			if base == "" {
				continue
			}
			for _, u := range []string{secure, base} {
				if u == "" {
					continue
				}
				if h, ok := hello(ctx, client, u); ok {
					add(MirrorFound{Name: cmpOr(h.Name, name), URL: u, Via: "wifi", Version: h.Version})
					break
				}
			}
		}
	}()
	_ = mdns.QueryContext(ctx, &mdns.QueryParam{Service: companion.BonjourType, Domain: "local", Timeout: 2 * time.Second, Entries: entries,
		DisableIPv6: true, Logger: log.New(io.Discard, "", 0)})
	close(entries)
	<-done
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// bonjourEntry is a Bonjour answer's name ("Mac mini"), its home address, and the https address
// its TXT names.
func bonjourEntry(e *mdns.ServiceEntry) (name, base, secure string) {
	name = strings.TrimSuffix(e.Name, "."+companion.BonjourType+".local.")
	name = strings.ReplaceAll(strings.ReplaceAll(name, `\032`, " "), `\ `, " ")
	name = strings.ReplaceAll(name, `\`, "")
	if e.AddrV4 != nil && e.Port > 0 {
		base = "http://" + net.JoinHostPort(e.AddrV4.String(), strconv.Itoa(e.Port))
	}
	for _, f := range e.InfoFields {
		if v, ok := strings.CutPrefix(f, "secure="); ok {
			if u, err := url.Parse(v); err == nil && u.Scheme == "https" && u.Host != "" {
				secure = v
			}
		}
	}
	return name, base, secure
}

// tailnetPeers are the tailnet's devices online now, by their full names, from this computer's own
// Tailscale; none without it.
var tailnetPeers = func(ctx context.Context) []string {
	cli := tailnet.HostCLI()
	if cli == "" {
		return nil
	}
	out, err := procattr.Hide(exec.CommandContext(ctx, cli, "status", "--json")).Output() // #nosec G204 -- this computer's own Tailscale
	if err != nil {
		return nil
	}
	return onlinePeers(out)
}

// onlinePeers reads `tailscale status --json`: each online peer's DNS name, without its last dot. A device shared
// into the tailnet from someone else's is not asked (as tailnet.ParseDevices leaves it out).
func onlinePeers(status []byte) []string {
	var st struct {
		Peer map[string]struct {
			DNSName    string
			Online     bool
			ShareeNode bool
		}
	}
	if json.Unmarshal(status, &st) != nil {
		return nil
	}
	var out []string
	for _, p := range st.Peer {
		if name := strings.TrimSuffix(p.DNSName, "."); p.Online && !p.ShareeNode && name != "" {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// findOnTailnet asks each peer's companion (https, on its port) whether it is a homelab.
func findOnTailnet(ctx context.Context, client *http.Client, peers []string, add func(MirrorFound)) {
	var wg sync.WaitGroup
	for _, p := range peers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			base := "https://" + net.JoinHostPort(p, strconv.Itoa(companion.Port))
			if h, ok := hello(ctx, client, base); ok {
				add(MirrorFound{Name: cmpOr(h.Name, p), URL: base, Via: "tailscale", Version: h.Version})
			}
		}()
	}
	wg.Wait()
}

// MirrorPair pairs this computer with the host at base, with the code its Settings › Phones
// shows, keeps the pairing, and opens the host's app in this window.
func (a *App) MirrorPair(base, code, via string) (MirrorInfo, error) {
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return a.MirrorState(), errors.New("that is not a homelab's address")
	}
	base = strings.TrimRight(base, "/")
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	h, ok := hello(ctx, hostMirror.http, base)
	if !ok {
		return a.MirrorState(), errors.New("no homelab answers there")
	}
	name, _ := os.Hostname()
	body, _ := json.Marshal(map[string]string{"code": strings.ToUpper(strings.TrimSpace(code)), "name": strings.TrimSuffix(name, ".local")})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/pair", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := hostMirror.http.Do(req)
	if err != nil {
		return a.MirrorState(), fmt.Errorf("%s can't be reached", cmpOr(h.Name, "the homelab"))
	}
	defer res.Body.Close()
	var answer struct {
		Token string `json:"token"`
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&answer)
	if res.StatusCode != http.StatusOK || answer.Token == "" {
		return a.MirrorState(), errors.New(cmpOr(answer.Error, "the code was not taken"))
	}
	if via != "tailscale" {
		via = "wifi"
	}
	c := mirrorConf{URL: base, Token: answer.Token, Host: cmpOr(h.Name, u.Hostname()), Via: via, OS: h.OS}
	if err := saveMirror(c); err != nil {
		return a.MirrorState(), err
	}
	hostMirror.set(&c)
	a.reached(true)
	hostMirror.running.Add(1)
	go func() { defer hostMirror.running.Done(); a.followHost() }()
	reloadWindow(a.ctx)
	return a.MirrorState(), nil
}

// MirrorForget stops mirroring: the pairing is forgotten here (the host lists it in Settings ›
// Phones until removed there), and the window opens on this computer again.
func (a *App) MirrorForget() error { return a.forget("") }

// forget is MirrorForget, for the host named when it was the one that removed this computer: a call
// or the stream of its changes finds that out, whichever asks first, and both say so.
func (a *App) forget(removedBy string) error {
	if path := mirrorFile(); path != "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	hostMirror.mu.Lock()
	hostMirror.conf, hostMirror.gone = nil, removedBy
	hostMirror.mu.Unlock()
	reloadWindow(a.ctx)
	return nil
}

// The kinds of failure the window tells apart (web/src/mirror.ts reads the [name] in front).
const (
	errHostOnly   = "[HostOnly] "
	errNotOnPhone = "[NotOnPhone] "
	errAway       = "[Away] "
)

// MirrorCall is one of the desktop app's methods, answered by the host: its result as the host's
// app gives it, the lines a command printed as cli:log here, and the events of an answer that comes
// in lines (Status' cards, an install's steps) as this window's own.
func (a *App) MirrorCall(method string, args []json.RawMessage) (json.RawMessage, error) {
	c := hostMirror.get()
	switch {
	case c == nil:
		return nil, hostMirror.removed()
	case companion.IsHostOnly(method):
		return nil, errors.New(errHostOnly + companion.HostOnly(c.OS))
	case companion.IsOnTheMirror(method):
		return nil, fmt.Errorf("%s is this computer's own", method)
	case method == "TidyRun" && hostOnlyJob(args):
		return nil, errors.New(errHostOnly + companion.HostOnly(c.OS))
	}
	if args == nil {
		args = []json.RawMessage{}
	}
	body, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(a.ctx, http.MethodPost, c.URL+"/api/call/"+url.PathEscape(method), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/x-ndjson") // a longer job's steps as they come (internal/companion/job.go)
	req.Header.Set("Authorization", "Bearer "+c.Token)
	res, err := hostMirror.http.Do(req)
	if err != nil {
		a.reached(false)
		return nil, errors.New(errAway + c.Host + " can't be reached")
	}
	a.reached(true)
	return a.answer(res, c)
}

// hostOnlyJob is whether TidyRun's arguments (kind, action, …) are a Library job only someone at
// the host runs (companion.OnlyOnHostJobs): refused here, never sent.
func hostOnlyJob(args []json.RawMessage) bool {
	var kind, action string
	if len(args) < 2 || json.Unmarshal(args[0], &kind) != nil || json.Unmarshal(args[1], &action) != nil {
		return false
	}
	var rest []string
	if len(args) > 2 {
		_ = json.Unmarshal(args[2], &rest)
	}
	return companion.IsHostOnlyJob(kind, action, rest...)
}

// answer reads the host's answer to a call.
func (a *App) answer(res *http.Response, c *mirrorConf) (json.RawMessage, error) {
	if strings.HasPrefix(res.Header.Get("Content-Type"), "application/x-ndjson") {
		return a.lines(res)
	}
	defer res.Body.Close()
	var body struct {
		Result   json.RawMessage `json:"result"`
		Log      []string        `json:"log"`
		Error    string          `json:"error"`
		HostOnly bool            `json:"hostOnly"`
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	_ = json.Unmarshal(raw, &body)
	for _, line := range body.Log {
		emitEvent(a.ctx, "cli:log", line)
	}
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		// Removed on the host: this computer opens on itself again, to pair anew.
		_ = a.forget(c.Host)
		return nil, hostMirror.removed()
	case body.HostOnly:
		return nil, errors.New(errHostOnly + companion.HostOnly(c.OS))
	case res.StatusCode == http.StatusNotFound:
		return nil, errors.New(errNotOnPhone + cmpOr(body.Error, "update Homelab Wizard on "+c.Host))
	case res.StatusCode != http.StatusOK:
		return nil, errors.New(cmpOr(body.Error, refusedWhy(res, raw, c.Host)))
	}
	if len(body.Result) == 0 {
		return json.RawMessage("null"), nil
	}
	return body.Result, nil
}

// refusedWhy is a refusal that came without the companion's own words, in
// a few: its plain-text answer (it refuses a caller that isn't at home or on
// the tailnet that way), CrowdSec's block page on the host's proxy (a call
// it took for an attack), or another page from the proxy; never a bare
// "403 Forbidden" (DEV-20, Windows mirroring the Mac).
func refusedWhy(res *http.Response, raw []byte, host string) string {
	text := strings.TrimSpace(string(raw))
	kind := res.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(kind, "text/plain") && text != "" && len(text) <= 200 && !strings.Contains(text, "<"):
		return text
	case strings.Contains(strings.ToLower(text), "crowdsec"):
		return host + "'s proxy blocked it (CrowdSec)"
	case res.StatusCode == http.StatusRequestEntityTooLarge:
		return "too large for " + host + "'s proxy"
	case res.StatusCode == http.StatusBadGateway || res.StatusCode == http.StatusServiceUnavailable || res.StatusCode == http.StatusGatewayTimeout:
		return "Homelab Wizard on " + host + " isn't answering"
	}
	server := strings.ToLower(res.Header.Get("Server"))
	if strings.Contains(server, "nginx") || strings.Contains(server, "openresty") || strings.HasPrefix(kind, "text/html") {
		return fmt.Sprintf("%s's proxy turned it down (%d)", host, res.StatusCode)
	}
	return fmt.Sprintf("%s turned it down (%d)", host, res.StatusCode)
}

// lines reads an answer that comes in lines: each event emitted as it comes, the result returned
// as soon as it is known, and the events after it still emitted until the answer ends.
func (a *App) lines(res *http.Response) (json.RawMessage, error) {
	type answer struct {
		result json.RawMessage
		err    error
	}
	got := make(chan answer, 1)
	hostMirror.running.Add(1)
	go func() {
		defer hostMirror.running.Done()
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 64<<10), 64<<20)
		answered := false
		for sc.Scan() {
			var l struct {
				Result json.RawMessage `json:"result"`
				Error  *string         `json:"error"`
				Event  string          `json:"event"`
				Data   json.RawMessage `json:"data"`
			}
			if json.Unmarshal(sc.Bytes(), &l) != nil {
				continue
			}
			switch {
			case l.Event != "":
				emitEvent(a.ctx, l.Event, l.Data)
			case !answered && l.Error != nil:
				answered = true
				got <- answer{err: errors.New(*l.Error)}
			case !answered:
				answered = true
				got <- answer{result: cmpRaw(l.Result)}
			}
		}
		if !answered {
			got <- answer{err: errors.New("the answer ended early")}
		}
	}()
	r := <-got
	return r.result, r.err
}

func cmpRaw(r json.RawMessage) json.RawMessage {
	if len(r) == 0 {
		return json.RawMessage("null")
	}
	return r
}

// followHost follows the host's changes (/api/events) for as long as this app mirrors it, each
// as status:changed in this window, as on the host itself; it starts again a few seconds after
// the stream ends.
func (a *App) followHost() {
	hostMirror.mu.Lock()
	if hostMirror.following {
		hostMirror.mu.Unlock()
		return
	}
	hostMirror.following = true
	hostMirror.mu.Unlock()
	defer func() { hostMirror.mu.Lock(); hostMirror.following = false; hostMirror.mu.Unlock() }()
	for a.ctx.Err() == nil {
		c := hostMirror.get()
		if c == nil {
			return
		}
		a.followOnce(c)
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (a *App) followOnce(c *mirrorConf) {
	req, err := http.NewRequestWithContext(a.ctx, http.MethodGet, c.URL+"/api/events", nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	res, err := hostMirror.http.Do(req)
	if err != nil {
		a.reached(false)
		return
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		_ = a.forget(c.Host)
		return
	}
	if res.StatusCode != http.StatusOK {
		return
	}
	a.reached(true)
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		var change struct {
			Open json.RawMessage `json:"open"`
		}
		if json.Unmarshal([]byte(data), &change) != nil || len(change.Open) > 0 {
			continue // a page the host sent a phone is that phone's
		}
		emitEvent(a.ctx, "status:changed", json.RawMessage(data))
	}
	a.reached(false)
}

// reloadWindow opens the window again on its page: the mirror's, or this computer's own (tests stand in for it).
var reloadWindow = runtime.WindowReloadApp

// mirrorPage serves index.html marked as a mirror of the host (companion.MirrorPage) while this app
// mirrors one, so the window's first call already goes there.
func mirrorPage(index func() ([]byte, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := hostMirror.get()
			if c == nil || (r.URL.Path != "/" && r.URL.Path != "/index.html") {
				next.ServeHTTP(w, r)
				return
			}
			page, err := index()
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(companion.MirrorPage(page, c.Host, c.OS))
		})
	}
}
