package wake

import (
	"context"
	_ "embed"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// App is one asleep, and the address and port its page has on this computer.
type App struct {
	ID, Name string
	Addr     string
}

// Server answers for the apps asleep.
type Server struct {
	Root string
	// Asleep are the apps to answer for now, read every moment.
	Asleep func() []App
	// Start starts one and returns once its page answers.
	Start func(ctx context.Context, id string) error
	Say   func(format string, args ...any)

	mu       sync.Mutex
	starting map[string]*start
}

type start struct {
	done chan struct{}
	err  error
}

const (
	// again is how long a port something else has is left before it is tried again.
	again = time.Minute
	// startMost is how long an app may take to start.
	startMost = 3 * time.Minute
)

// open is one app's port, answered on.
type open struct {
	ln  net.Listener
	srv *http.Server
}

// Run answers until ctx ends, and lets every port go before it returns.
func (s *Server) Run(ctx context.Context) error {
	ports := map[App]open{}
	refused := map[string]time.Time{}
	told := false
	tell := func() (said bool) {
		k := kept{PID: os.Getpid()}
		for a := range ports {
			k.Addrs = append(k.Addrs, a.Addr)
		}
		slices.Sort(k.Addrs)
		err := k.save(s.Root)
		if err != nil && !told {
			told = true
			s.say("could not say which apps are answered for: %v", err)
		}
		return err == nil
	}
	shut := func(a App) {
		_ = ports[a].ln.Close() // who is being answered still is: only the port goes
		delete(ports, a)
	}
	defer func() {
		for a := range ports {
			srv := ports[a].srv
			shut(a)
			_ = srv.Close()
		}
		tell()
	}()
	changed := !tell()
	for {
		var want []App
		if !held(s.Root, time.Now()) {
			want = s.Asleep()
		}
		for a := range ports {
			if !slices.Contains(want, a) {
				shut(a)
				changed = true
			}
		}
		for _, a := range want {
			if _, ok := ports[a]; ok || time.Since(refused[a.Addr]) < again {
				continue
			}
			ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", a.Addr)
			if err != nil {
				if refused[a.Addr].IsZero() {
					s.say("%s can't be woken by its address: %v", a.Name, err)
				}
				refused[a.Addr] = time.Now()
				continue
			}
			delete(refused, a.Addr)
			srv := &http.Server{Handler: s.handler(ctx, a), ReadHeaderTimeout: 10 * time.Second}
			srv.SetKeepAlivesEnabled(false) // the next request must reach the app itself
			go func() { _ = srv.Serve(ln) }()
			ports[a] = open{ln, srv}
			changed = true
		}
		if changed {
			changed = !tell() // said at the next look, if not now
		}
		wait := look
		if len(ports) == 0 {
			wait = 8 * look // nobody waits for a port to be let go
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

func (s *Server) say(format string, args ...any) {
	if s.Say != nil {
		s.Say(format, args...)
	}
}

// wakes is whether a request is someone opening the app: not a check that it is up (each would keep it awake for good),
// nor another site's page asking behind the visitor's back.
func wakes(r *http.Request) bool {
	if r.Method == http.MethodHead || r.Method == http.MethodOptions || r.URL.Path == "/favicon.ico" || r.URL.Path == "/robots.txt" {
		return false
	}
	agent := strings.ToLower(r.UserAgent())
	for _, check := range []string{"uptime-kuma", "go-http-client", "curl/", "healthcheck", "homepage", "bot", "spider", "crawl"} {
		if strings.Contains(agent, check) {
			return false
		}
	}
	h := r.Header
	if strings.Contains(h.Get("Sec-Purpose")+h.Get("Purpose"), "prefetch") {
		return false
	}
	return h.Get("Sec-Fetch-Site") != "cross-site" || h.Get("Sec-Fetch-Mode") == "navigate" && h.Get("Sec-Fetch-Dest") == "document"
}

// wake starts id once, however many ask, and returns the start to wait for.
func (s *Server) wake(ctx context.Context, a App) *start {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.starting[a.ID]; st != nil {
		return st
	}
	if s.starting == nil {
		s.starting = map[string]*start{}
	}
	st := &start{done: make(chan struct{})}
	s.starting[a.ID] = st
	s.say("%s was opened by its address: starting it", a.Name)
	go func() {
		ctx, stop := context.WithTimeout(ctx, startMost)
		defer stop()
		st.err = s.Start(ctx, a.ID)
		if st.err != nil {
			s.say("%s didn't start: %v", a.Name, st.err)
		}
		forget := func() { s.mu.Lock(); delete(s.starting, a.ID); s.mu.Unlock() }
		if st.err != nil {
			time.AfterFunc(again, forget) // the page asks each second: one that fails isn't started each time
		} else {
			forget()
		}
		close(st.done)
	}()
	return st
}

//go:embed page.html
var pageHTML string

var page = template.Must(template.New("wake").Parse(pageHTML))

// waking marks an answer as this server's, not the app's own.
const waking = "X-Homelab-Waking"

func (s *Server) handler(ctx context.Context, a App) http.Handler {
	later := func(w http.ResponseWriter) {
		w.Header().Set("Retry-After", "10")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set(waking, "1")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !wakes(r) {
			later(w)
			http.Error(w, "asleep", http.StatusServiceUnavailable)
			return
		}
		st := s.wake(ctx, a)
		if r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html") {
			later(w)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = page.Execute(w, a)
			return
		}
		// A page's own request, or a phone's app: it waits, and gets the app's own answer.
		select {
		case <-st.done:
		case <-r.Context().Done():
			return
		}
		if st.err != nil {
			later(w)
			http.Error(w, "didn't start", http.StatusServiceUnavailable)
			return
		}
		pass(a.Addr).ServeHTTP(w, r)
	})
}

// pass hands a request on to the app, now that it has its port again.
func pass(addr string) http.Handler {
	host, port, err := net.SplitHostPort(addr)
	if ip := net.ParseIP(host); err != nil || ip == nil || ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	to := &url.URL{Scheme: "http", Host: net.JoinHostPort(host, port)}
	return &httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(to)
			p.Out.Host = p.In.Host
			// As the visitor's own proxy (Tailscale) said them.
			for _, k := range []string{"X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host"} {
				p.Out.Header[k] = p.In.Header[k]
			}
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			if !errors.Is(err, context.Canceled) {
				w.WriteHeader(http.StatusBadGateway)
			}
		},
	}
}
