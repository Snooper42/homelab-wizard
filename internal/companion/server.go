package companion

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/engine"
)

// Method is one of the desktop app's methods, answered for a phone.
type Method struct {
	// Change: only a device allowed to make changes may call it.
	Change bool
	// Private: the household's own setup (the Settings form, with its
	// addresses, folders, and email in it), sent only over an encrypted
	// connection and never to a wall screen, which anyone walking past can
	// read.
	Private bool
	// Member: a household member's phone (Device.Person) may call it too.
	// Every other method is the owner's alone. What a member's call
	// answers is theirs (Caller says whose): their own apps, their own
	// Finances.
	Member bool
	// Own: a change a household member makes to what is theirs (their own
	// Home, a stuck app of their own). Only a member's phone may call it, and
	// only over an encrypted connection; it needs no leave to make changes,
	// as it changes nothing of the homelab's for anyone else.
	Own bool
	// Finances is the Finances level a device needs to call it
	// (FinancesView or FinancesEdit), over an encrypted connection only;
	// "" for a method that is not about money.
	Finances string
	// Call gets the method's arguments as the page sent them, and returns
	// its result and, for commands, the lines they printed. A Change's ctx
	// is not the request's: it runs to its end when the device goes (job.go).
	Call func(ctx context.Context, args []json.RawMessage) (result any, log []string, err error)
	// Stream, in place of Call, answers in lines of JSON as they come
	// (application/x-ndjson): {"result": ...} or {"error": "..."} once, as
	// soon as it is known, and {"event": name, "data": ...} for each event,
	// before or after it; the answer ends when Stream returns.
	Stream func(ctx context.Context, args []json.RawMessage, result func(any, error), event func(name string, data any))
	// HostOnlyFor, when set, says which calls of it need someone at this computer (Library's
	// jobs that remove media, and every Undo: IsHostOnlyJob): refused as Only on the Mac, as a
	// method in OnlyOnHost is, before it runs.
	HostOnlyFor func(args []json.RawMessage) bool
}

// Server is homelab serve's handler: the frontend, pairing, and the
// methods, for callers on the home network or the tailnet only.
type Server struct {
	Store   *Store
	Methods map[string]Method
	// Version is this computer's Homelab Wizard version, as /api/me says it.
	Version string
	// Name is this computer's own name (a Mac's Computer Name), as /api/hello
	// says it to a mirror looking for it; "" leaves it to the mirror.
	Name  string
	Files fs.FS // the desktop app's frontend (web.Files)
	// Changes are the engine's changes, streamed to paired phones at
	// /api/events so Status updates as on the computer; nil leaves it out.
	Changes *engine.Hub
	// ProxyKey is COMPANION_PROXY_KEY, which the companion's own proxy host
	// sends in ProxyHeader (N25); nil or "" before a domain is set up again.
	ProxyKey func() string
	// ForMember is what a household member's phone may see of a change on
	// /api/events: their own apps only, or nothing (false). Nil: a
	// member's phone does not follow changes.
	ForMember func(d Device, c engine.Change) (engine.Change, bool)
	// Calendar is Finances' calendar feed for a link's key (the paydays and
	// bills as iCalendar), ok false for a key that is not the plan's; nil
	// leaves /finances.ics out.
	Calendar func(key string) (ics []byte, ok bool)
	// AddSpend keeps a purchase an iPhone's Shortcut sends, by the
	// Shortcut's own key, which can do nothing else, and answers it in a
	// line; nil leaves /finances/add out.
	AddSpend func(key string, body []byte) (said string, err error)
	// Now is the clock; nil is time.Now.
	Now func() time.Time

	mu       sync.Mutex
	failures []time.Time // recent wrong pairing codes
	// open are the unlocks of devices with a lock, by the hash of what their page sends; asked, the
	// challenges their passkeys are to sign, by device (lock.go). Kept in memory: a restart locks them.
	open  map[string]unlocked
	asked map[string]challenge
	// jobs are the changes begun, by device and the page's ID, to pick up again after a lost line (job.go).
	jobs map[string]*job
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// MaxFailures is how many wrong pairing codes are taken in PairFor before
// pairing stops answering until the oldest falls out of the window.
const MaxFailures = 10

// Handler serves everything.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/pair", s.pair)
	mux.HandleFunc("/api/me", s.me)
	mux.HandleFunc("/api/lock", s.lock)
	mux.HandleFunc("GET /api/hello", s.hello)
	mux.HandleFunc("/api/call/", s.call)
	mux.HandleFunc("GET /api/job/{id}", s.job)
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("/manifest.webmanifest", manifest)
	mux.HandleFunc("GET /finances.ics", s.calendar)
	mux.HandleFunc("POST /finances/add", s.addSpend)
	mux.HandleFunc("GET /favicon.ico", s.icon("favicon.ico", "image/x-icon"))
	mux.HandleFunc("GET /apple-touch-icon.png", s.icon("icon-180.png", "image/png"))
	mux.HandleFunc("GET /apple-touch-icon-precomposed.png", s.icon("icon-180.png", "image/png"))
	mux.HandleFunc("/", s.files)
	return s.guard(mux)
}

// guard turns away everything that is not from this machine, the home
// network, or the tailnet: nothing of the companion is on the internet. What
// came through Cloudflare (its headers) is refused like any other outsider;
// the way in through Cloudflare's tunnel is gone, every device being on
// Tailscale (the owner, Dec 18, DEV-05; ADR-0023 superseded).
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !Local(r) {
			http.Error(w, "the phone companion answers only at home and on the tailnet", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		// 'wasm-unsafe-eval' lets the page compile WebAssembly, the household
		// member's private Finances read forward on her phone (finance.wasm),
		// and nothing else: no string is ever run as script.
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
		next.ServeHTTP(w, r)
	})
}

var (
	// tailnet is Tailscale's address range (CGNAT space).
	tailnet = netip.MustParsePrefix("100.64.0.0/10")
	// tailnet6 is Tailscale's IPv6 range.
	tailnet6 = netip.MustParsePrefix("fd7a:115c:a1e0::/48")
	// thisNetwork holds OrbStack's address for the Mac as containers see it
	// (0.250.250.254), so the proxy's requests are let in; nothing on the
	// internet can come from it.
	thisNetwork = netip.MustParsePrefix("0.0.0.0/8")
)

// Local reports whether the request comes from a private address (this
// machine, the home network, a container, or the tailnet) and not through
// Cloudflare.
func Local(r *http.Request) bool {
	if r.Header.Get("Cf-Connecting-Ip") != "" || r.Header.Get("Cf-Ray") != "" {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || tailnet.Contains(ip) || thisNetwork.Contains(ip)
}

// Encrypted reports whether a request reached the companion in a way
// nobody on the home Wi-Fi can read: from this machine (Tailscale Serve's
// https), over the tailnet (WireGuard), from OrbStack's containers (the
// proxy), or through the proxy's https, which it says in X-Forwarded-Proto. Plain
// HTTP from the home network is not. The header could be sent by anyone,
// but only someone holding a pairing code or a token gains by it, and the
// point is that a token is never sent where others can read it.
// ProxyHeader carries the companion's proxy host's key.
const ProxyHeader = "X-Homelab-Proxy"

// encrypted is Encrypted, believing "https" from the proxy only on its
// key once COMPANION_PROXY_KEY is set (N25): X-Forwarded-Proto alone can be
// sent by any device on the Wi-Fi, and through the proxy too, which passes
// a client's own on. The companion's proxy host sets it from what the proxy
// received and adds the key. With no key yet (a domain set up before), it is
// Encrypted as it was, until Set up the domain runs again.
func (s *Server) encrypted(r *http.Request) bool {
	key := ""
	if s.ProxyKey != nil {
		key = s.ProxyKey()
	}
	if key == "" {
		return Encrypted(r)
	}
	if r.TLS != nil {
		return true
	}
	if got := r.Header.Get(ProxyHeader); got != "" {
		return subtle.ConstantTimeCompare([]byte(got), []byte(key)) == 1 && r.Header.Get("X-Forwarded-Proto") == "https"
	}
	return direct(r)
}

func Encrypted(r *http.Request) bool {
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		return true
	}
	return direct(r)
}

// direct reports whether a request reached the companion straight from
// where nobody on the Wi-Fi can read it: this machine (Tailscale Serve's
// https), the tailnet, or OrbStack's address for this Mac.
func direct(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsLoopback() || tailnet.Contains(ip) || thisNetwork.Contains(ip)
}

// calendar answers a calendar app subscribed to Finances' feed: by the
// link's key, as Finances on a phone, over an encrypted connection only,
// and never kept along the way.
func (s *Server) calendar(w http.ResponseWriter, r *http.Request) {
	if s.Calendar == nil {
		http.NotFound(w, r)
		return
	}
	if !s.encrypted(r) {
		http.Error(w, "the Finances calendar needs the Tailscale (https) link; over the home Wi-Fi it is not sent", http.StatusForbidden)
		return
	}
	ics, ok := s.Calendar(r.URL.Query().Get("key"))
	if !ok {
		http.Error(w, "no such calendar: make a new link in Finances › Pay", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(ics)
}

// addSpend takes a purchase from an iPhone's Shortcut: by its key, in a
// header so no log keeps it, over an encrypted connection only.
func (s *Server) addSpend(w http.ResponseWriter, r *http.Request) {
	if s.AddSpend == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if !s.encrypted(r) {
		http.Error(w, "this needs the Tailscale (https) link; over the home Wi-Fi it is not taken", http.StatusForbidden)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
	if err != nil {
		http.Error(w, "that is more than a purchase", http.StatusRequestEntityTooLarge)
		return
	}
	said, err := s.AddSpend(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, said+"\n")
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) device(r *http.Request) (Device, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return Device{}, false
	}
	return s.Store.Lookup(strings.TrimSpace(token))
}

// Me is what a phone learns about itself.
type Me struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CanChange bool   `json:"canChange"`
	Finances  string `json:"finances,omitempty"`
	// Person is the household member whose phone it is; "" for the owner's.
	Person     string `json:"person,omitempty"`
	PersonName string `json:"personName,omitempty"`
	// Lock is its passkey's id while its Face ID lock is on (lock.go), which its page asks for; "" when off.
	Lock string `json:"lock,omitempty"`
	// Computer is what the computer can do; nil from one older than this.
	Computer *Computer `json:"computer,omitempty"`
}

// Computer is what the computer can do (unison-handoff.md section 4, item
// 3): its version, every call it answers, and what else it serves, so a
// phone newer than the computer hides what the computer lacks and says
// "Update Homelab Wizard on the computer" rather than failing. Which of
// those this phone may make is still the computer's call on each request.
type Computer struct {
	Version string   `json:"version"`
	Methods []string `json:"methods"`
	// Features beyond the calls: "away" (SetAppSetting takes "away": a
	// public app reached away from home, or home only). "tunnel" stays in
	// the list for the phone app built against it (its contract test reads
	// it, and apple-client/ is frozen); the way in through Cloudflare is gone
	// (DEV-05), and pairing hands out no tunnel key, so nothing can use it.
	Features []string `json:"features"`
	// HostOnly are the desktop app's methods that need someone at this
	// computer (OnlyOnHost): the mirror says so ("Only on the Mac") for them
	// before anything is pressed. Absent from a computer older than the mirror.
	HostOnly []string `json:"hostOnly,omitempty"`
	// HostOnlyJobs are Library's jobs ("kind action") that need someone at this computer
	// (OnlyOnHostJobs): those that remove media, and every Undo.
	HostOnlyJobs []string `json:"hostOnlyJobs,omitempty"`
}

// Features are what this companion serves beyond its methods.
var Features = []string{"tunnel", "away"}

func meOf(d Device) Me {
	m := Me{ID: d.ID, Name: d.Name, CanChange: d.CanChange, Finances: d.Finances, Person: d.Person, PersonName: d.PersonName}
	if d.Lock != nil {
		m.Lock = d.Lock.Credential
	}
	return m
}

// MeFor is d's /api/me answer, with what this computer can do.
func (s *Server) MeFor(d Device) Me {
	m := meOf(d)
	methods := make([]string, 0, len(s.Methods))
	for name := range s.Methods {
		methods = append(methods, name)
	}
	slices.Sort(methods)
	m.Computer = &Computer{Version: s.Version, Methods: methods, Features: slices.Clone(Features), HostOnly: slices.Clone(OnlyOnHost), HostOnlyJobs: slices.Clone(OnlyOnHostJobs)}
	return m
}

type deviceKey struct{}

// WithCaller is ctx answering d, as a call from it is: for a method
// called in-process (and tests).
func WithCaller(ctx context.Context, d Device) context.Context {
	return context.WithValue(ctx, deviceKey{}, d)
}

// Caller is the paired device a method is answering, from its context.
func Caller(ctx context.Context) (Device, bool) {
	d, ok := ctx.Value(deviceKey{}).(Device)
	return d, ok
}

// Hello is what /api/hello says to a mirror (Homelab Wizard on another
// computer) looking for its homelab: this computer's name and version,
// nothing of the household's. Only on the home network and the tailnet (guard).
type Hello struct {
	App     string `json:"app"` // always "homelab-wizard": an answer from something else is not a homelab
	Name    string `json:"name"`
	Version string `json:"version"`
	// OS is its system (darwin, linux, windows), so the mirror names it as it is ("This Mac").
	OS string `json:"os"`
}

func (s *Server) hello(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, Hello{App: "homelab-wizard", Name: s.Name, Version: s.Version, OS: runtime.GOOS})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	d, ok := s.device(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "this phone is not paired")
		return
	}
	writeJSON(w, http.StatusOK, s.MeFor(d))
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, http.StatusMethodNotAllowed, "POST a code")
		return
	}
	var body struct {
		Code, Name string
		Kiosk      bool // a TV or wall screen: never allowed changes
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "send {\"code\": \"...\"}")
		return
	}
	if s.tooMany() {
		fail(w, http.StatusTooManyRequests, "too many wrong codes: wait 10 minutes, then make a new one on the computer")
		return
	}
	d, token, err := s.Store.Pair(body.Code, body.Name)
	if errors.Is(err, ErrBadCode) {
		s.failed()
		fail(w, http.StatusForbidden, err.Error())
		return
	}
	if err == nil && body.Kiosk {
		// Kiosk mode hides the buttons, and anyone at the screen could
		// show them again, so the screen itself may not make changes, nor
		// show the household's money to whoever walks past; and it is
		// remembered as a screen, so neither is given back later (N26).
		d, err = s.Store.MarkKiosk(d.ID)
	}
	if err == nil && !s.encrypted(r) {
		// Its token will cross the home Wi-Fi readable with every request
		// (a page keeps it per address, so this phone keeps using this
		// one): someone on the Wi-Fi could copy it, so it may only look.
		d, err = s.Store.MarkUnencrypted(d.ID)
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	answer := map[string]any{"token": token, "device": meOf(d)}
	writeJSON(w, http.StatusOK, answer)
}

func (s *Server) tooMany() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	cut := time.Now().Add(-PairFor)
	recent := s.failures[:0]
	for _, t := range s.failures {
		if t.After(cut) {
			recent = append(recent, t)
		}
	}
	s.failures = recent
	return len(recent) >= MaxFailures
}

func (s *Server) failed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures = append(s.failures, time.Now())
}

// MaxCall is the most a paired device may send in one call. A phone that
// may change Finances sends the whole plan, with the household's own logos
// (finance.MaxLogo each), so 64 KB, the limit before them, refused a save
// once there were a few.
const MaxCall = 4 << 20

func (s *Server) call(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, http.StatusMethodNotAllowed, "POST the arguments")
		return
	}
	d, ok := s.device(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "this phone is not paired")
		return
	}
	open, fresh := s.opened(d, r)
	if !open {
		failLocked(w, "locked")
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/api/call/")
	if IsHostOnly(name) {
		// Someone at this computer does it (rule 6 for taking the homelab off or moving it):
		// the mirror says so, never a failing call.
		writeJSON(w, http.StatusForbidden, map[string]any{"error": HostOnly(runtime.GOOS), "hostOnly": true})
		return
	}
	m, ok := s.Methods[name]
	if !ok {
		fail(w, http.StatusNotFound, "not on the phone: use Homelab Wizard on the computer")
		return
	}
	if code, msg := allowed(d, m, s.encrypted(r)); code != 0 {
		fail(w, code, msg)
		return
	}
	if m.Change && !fresh {
		failLocked(w, "again")
		return
	}
	var args []json.RawMessage
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxCall))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("too large for the computer: at most %d MB", MaxCall>>20))
		return
	}
	if err == nil && len(bytes.TrimSpace(data)) > 0 {
		err = json.Unmarshal(data, &args)
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "the arguments must be a JSON array")
		return
	}
	if m.HostOnlyFor != nil && m.HostOnlyFor(args) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": HostOnly(runtime.GOOS), "hostOnly": true})
		return
	}
	r = r.WithContext(WithCaller(r.Context(), d))
	j, kept := s.begin(r, d, name, m, args)
	s.reply(j, w, r, kept)
}

// allowed is whether device d may call m, and why not (an HTTP status and
// what to say) when it may not; encrypted is whether the call came where
// nobody on the Wi-Fi can read it. The home network and the tunnel both
// ask it, so the two never drift apart.
func allowed(d Device, m Method, encrypted bool) (int, string) {
	if d.Person != "" && !m.Member {
		return http.StatusForbidden, "this is " + d.PersonName + "'s phone: it shows their own apps and their own Finances, not the rest of the homelab"
	}
	if m.Own && (d.Person == "" || d.Kiosk) {
		return http.StatusForbidden, "this is for a household member's own phone"
	}
	if m.Own && (!encrypted || d.Unencrypted) {
		return http.StatusForbidden, "changes from a phone need the Tailscale (https) link; over the home Wi-Fi it can only look"
	}
	if m.Change && d.CanChange && !encrypted {
		return http.StatusForbidden, "changes from a phone need the Tailscale (https) link; over the home Wi-Fi it can only look"
	}
	if m.Change && !d.CanChange {
		return http.StatusForbidden, "this phone can look but not change anything: on the computer, homelab phone allow " + d.ID
	}
	if m.Private && d.Kiosk {
		return http.StatusForbidden, "a wall screen does not see this: use a phone, or Homelab Wizard on the computer"
	}
	if m.Private && !encrypted {
		return http.StatusForbidden, "this needs the https link on a phone; over the home Wi-Fi it is not sent"
	}
	if m.Finances != "" && !encrypted {
		return http.StatusForbidden, "Finances on a phone need the Tailscale (https) link; over the home Wi-Fi they are not sent"
	}
	if !FinancesAllow(d.Finances, m.Finances) {
		switch d.Finances {
		case "":
			return http.StatusForbidden, "this phone cannot see Finances: on the computer, Settings › Devices, or homelab phone finances " + d.ID + " view"
		case FinancesCard:
			return http.StatusForbidden, "this screen sees only the money card: on the computer, Settings › Devices, or homelab phone finances " + d.ID + " view"
		default:
			return http.StatusForbidden, "this phone can see Finances but not change them: on the computer, Settings › Devices, or homelab phone finances " + d.ID + " edit"
		}
	}
	return 0, ""
}

// streamRecheck is how often a phone following Status changes is looked
// up again, so one removed on the computer stops getting them.
var streamRecheck = 5 * time.Second

// events streams the engine's changes to a paired phone, for as long as it
// stays paired: a stream stays open for hours, so the phone is looked up
// again every few seconds, and one removed on the computer (by another
// process too) is cut off, as its token stops working (N23).
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	d, ok := s.device(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "this phone is not paired")
		return
	}
	if open, _ := s.opened(d, r); !open {
		failLocked(w, "locked")
		return
	}
	if s.Changes == nil || (d.Person != "" && s.ForMember == nil) {
		fail(w, http.StatusNotFound, "no changes to follow")
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	// Read here, while the handler runs: the goroutine can start after it
	// returns, and the server waits for its handlers, not for that.
	every := streamRecheck
	go func() {
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				now, ok := s.device(r)
				if ok {
					// A page that follows changes is open, so its unlock lasts; locked again, it is cut off.
					ok, _ = s.opened(now, r)
				}
				if !ok {
					cancel()
					return
				}
			}
		}
	}()
	s.Changes.StreamOnly(w, r.WithContext(ctx), func(c engine.Change) (engine.Change, bool) {
		// A page sent from the computer goes to the one phone it was sent to,
		// and to no other (Send to my phone).
		if c.Open != nil {
			return engine.Change{Open: c.Open}, c.Open.Device == d.ID && s.passOpen(r, c.Open)
		}
		if d.Person != "" {
			return s.ForMember(d, c)
		}
		return c, true
	})
}

// passOpen reports whether a page sent from the computer goes to the phone
// following r's stream: the phone it was sent to, as it is paired now
// (the desktop app checked when it sent, but a phone may since have become
// a wall screen, a member's, or lost Finances, and a file in the send
// folder may not be the desktop app's), allowed to open it (MayOpen); a
// member's own apps are those ForMember passes.
func (s *Server) passOpen(r *http.Request, o *engine.Open) bool {
	d, ok := s.device(r)
	if !ok || d.ID != o.Device {
		return false
	}
	return MayOpen(d, o.Link, func(id string) bool {
		if s.ForMember == nil {
			return false
		}
		_, theirs := s.ForMember(d, engine.Change{Apps: []string{id}})
		return theirs
	})
}

// icon answers where a browser looks for an icon by itself, before it has read
// the page (Safari drew a letter, the owner, Dec 23). favicon.ico is a real
// .ico: Safari is reported to take one before any PNG (WebKit bug 315573), and a
// PNG under that name still left the letter (the owner's iPad, Dec 24).
func (s *Server) icon(name, kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", kind)
		http.ServeFileFS(w, r, s.Files, name)
	}
}

// files serves the frontend. index.html gets the companion's script (in
// place of the desktop app's bridge) and what makes it installable.
func (s *Server) files(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		w.Header().Set("Cache-Control", "no-cache")
		if strings.HasPrefix(r.URL.Path, "/applogos/") { // kept a day: every one was asked for again on each visit
			w.Header().Set("Cache-Control", "max-age=86400")
		}
		http.FileServerFS(s.Files).ServeHTTP(w, r)
		return
	}
	page, err := fs.ReadFile(s.Files, "index.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(s.freshIcons(Page(page, runtime.GOOS)))
}

// freshIcons gives the page's icons an address that changes with their
// picture. Safari remembers that a site had none and doesn't ask the same
// address again, so its tab kept a letter after the logo was there (the
// owner's iPad, Dec 23).
func (s *Server) freshIcons(page []byte) []byte {
	for _, name := range []string{"favicon.ico", "favicon.png", "icon-180.png", "icon-180-dark.png"} {
		icon, err := fs.ReadFile(s.Files, name)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(icon)
		page = bytes.Replace(page, []byte(`="`+name+`"`), []byte(`="`+name+`?v=`+hex.EncodeToString(sum[:4])+`"`), 1)
	}
	return page
}

// Page turns the desktop app's index.html into the phone's, marked with this computer's
// system (a GOOS): the page names the homelab's computer, never the device it's on.
func Page(index []byte, hostOS string) []byte {
	head := `<link rel="manifest" href="manifest.webmanifest">
<meta name="apple-mobile-web-app-capable" content="yes">
<meta name="mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-title" content="Homelab">
<meta name="apple-mobile-web-app-status-bar-style" content="default">
<meta name="theme-color" content="` + barLight(hostOS) + `" media="(prefers-color-scheme: light)">
<meta name="theme-color" content="` + barDark + `" media="(prefers-color-scheme: dark)">
<link rel="icon" type="image/x-icon" sizes="16x16 32x32 48x48" href="favicon.ico">
<link rel="icon" type="image/png" sizes="96x96" href="favicon.png">
<link rel="apple-touch-icon" sizes="180x180" href="icon-180.png" data-dark="icon-180-dark.png">
</head>`
	out := bytes.Replace(index, []byte("</head>"), []byte(head), 1)
	out = bytes.Replace(out, []byte(`<html lang="en">`), []byte(`<html lang="en" class="companion" data-host-os="`+hostOS+`">`), 1)
	return bytes.Replace(out, []byte(`<script src="app.js"></script>`), []byte(`<script src="companion.js"></script>
<script src="app.js"></script>`), 1)
}

// Icons are the phone's Home Screen icons (web/dist, made from
// assets/appicon-phone.svg by app/preview/icons.mjs): PNGs, since an
// iPhone takes no SVG for one, and the 512 also maskable, its shield inside
// the middle 80% that Android's shapes keep.
var Icons = []map[string]string{
	{"src": "icon-192.png", "sizes": "192x192", "type": "image/png", "purpose": "any"},
	{"src": "icon-512.png", "sizes": "512x512", "type": "image/png", "purpose": "any"},
	{"src": "icon-512.png", "sizes": "512x512", "type": "image/png", "purpose": "maskable"},
	{"src": "logo.svg", "sizes": "any", "type": "image/svg+xml", "purpose": "any"},
}

// splashLight is the app's own background (style.css's --bg): the splash
// Android shows while the app opens from the Home Screen (a manifest has one
// colour, so the light one).
const splashLight = "#f4f6fa"

// barDark is the page's colour in the dark (style.css's --fin-night): the bar
// above the app takes it, so the page shows no edge under it.
const barDark = "#0d0d0f"

// barLight is the same in the light: --bg, which the page takes from the
// homelab's system.
func barLight(hostOS string) string {
	switch hostOS {
	case "darwin":
		return "#f5f5f7"
	case "windows":
		return "#f9f9f9"
	case "linux":
		return "#fafafb"
	}
	return splashLight
}

func manifest(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":               "./",
		"name":             "Homelab",
		"short_name":       "Homelab",
		"description":      "Your homelab's apps, backups, and alerts",
		"start_url":        "./",
		"scope":            "./",
		"display":          "standalone",
		"background_color": splashLight,
		"theme_color":      splashLight,
		"icons":            Icons,
	})
}
