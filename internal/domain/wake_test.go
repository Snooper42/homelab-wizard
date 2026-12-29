package domain

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/npm/npmtest"
)

func TestWakeHostsKeepsWhatIsThere(t *testing.T) {
	ctx := context.Background()
	srv := npmtest.NewFakeServer("me@example.com", "secret")
	defer srv.Close()
	c := npm.New(srv.URL)
	if err := c.Login(ctx, "me@example.com", "secret"); err != nil {
		t.Fatal(err)
	}
	routes := Routes(apps(t, "stirling-pdf", "komga", "vaultwarden"), "example.com", compose.MapLookup(nil))
	if _, err := Sync(ctx, c, routes, Settings{}); err != nil {
		t.Fatal(err)
	}
	set := func(app, conf string) {
		for id, h := range srv.Hosts {
			if strings.HasPrefix(h.DomainNames[0], app) {
				h.AdvancedConfig = conf
				srv.Hosts[id] = h
			}
		}
	}
	get := func(app string) string {
		for _, h := range srv.Hosts {
			if strings.HasPrefix(h.DomainNames[0], app) {
				return h.AdvancedConfig
			}
		}
		t.Fatalf("no host for %s", app)
		return ""
	}
	pdf, comics := routes[0].Host, routes[1].Host
	set(pdf, "client_max_body_size 525M;")
	to := Target(routes[0].ForwardHost, routes[0].ForwardPort)
	ports := map[string]int{to: 18095, "gone:80": 1}
	if err := WakeHosts(ctx, c, ports); err != nil {
		t.Fatal(err)
	}
	was := get(pdf)
	if !strings.HasPrefix(was, "client_max_body_size 525M;\n") || !strings.Contains(was, "$homelab_wake:18095$request_uri") {
		t.Errorf("%s", was)
	}
	if get(comics) != "" || get(routes[2].Host) != "" {
		t.Error("another app's host changed")
	}

	// Again is nothing, a new port replaces the old, and Set up the domain leaves it there.
	asked := len(srv.Requests)
	if err := WakeHosts(ctx, c, ports); err != nil || len(srv.Requests) != asked+1 {
		t.Errorf("written again: %v %v", err, srv.Requests[asked:])
	}
	ports[to] = 18096
	if err := WakeHosts(ctx, c, ports); err != nil || strings.Contains(get(pdf), "18095") || strings.Count(get(pdf), "error_page") != 1 {
		t.Errorf("%v\n%s", err, get(pdf))
	}
	was = get(pdf)
	if _, err := Sync(ctx, c, routes, Settings{}); err != nil || get(pdf) != was {
		t.Errorf("Set up the domain took it out: %v\n%s", err, get(pdf))
	}

	// Someone's own page for an app that is down stays theirs.
	set(comics, "error_page 500 502 /down.html;")
	if err := WakeHosts(ctx, c, map[string]int{Target(routes[1].ForwardHost, routes[1].ForwardPort): 25600}); err != nil || get(comics) != "error_page 500 502 /down.html;" {
		t.Errorf("%v %s", err, get(comics))
	}
}

// A real nginx, where there is one: an app that is down goes to the agent's port with its path, one that is up never
// does, and a change sent to it is never sent on.
func TestTheProxyGoesToTheAgentWhileTheAppIsDown(t *testing.T) {
	bin, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("no nginx here")
	}
	free := func() string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		return ln.Addr().String()
	}
	agent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(503)
		fmt.Fprintf(w, "opening %s %s", r.Host, r.URL)
	}))
	defer agent.Close()
	port := agent.Listener.Addr().(*net.TCPAddr).Port
	front, app, dir := free(), free(), t.TempDir()
	block := strings.Replace(wakeBlock(port), "host.docker.internal", "127.0.0.1", 1) // no such name here
	conf := fmt.Sprintf(`daemon off; pid %[1]s/pid; error_log stderr; events {}
http { access_log off; client_body_temp_path %[1]s/a; proxy_temp_path %[1]s/b; fastcgi_temp_path %[1]s/c; uwsgi_temp_path %[1]s/d; scgi_temp_path %[1]s/e;
server { listen %[2]s; set $server "%[3]s";
%[4]s
location / { proxy_pass http://$server$request_uri; } } }`, dir, front, app, block)
	path := filepath.Join(dir, "nginx.conf")
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-p", dir, "-c", path)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Signal(os.Interrupt); _ = cmd.Wait() }()
	ask := func(method, path string) (int, string) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			req, _ := http.NewRequest(method, "http://"+front+path, strings.NewReader(""))
			req.Host = "pdf.example.com"
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				if time.Now().After(end) {
					t.Fatal(err)
				}
				continue
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			return res.StatusCode, string(b)
		}
	}
	if code, body := ask("GET", "/doc?p=3&q=a%20b"); code != 503 || body != "opening pdf.example.com /doc?p=3&q=a%20b" {
		t.Errorf("asleep: %d %q", code, body)
	}
	if code, body := ask("POST", "/save"); code != 502 || strings.Contains(body, "opening") {
		t.Errorf("a change went on: %d %q", code, body)
	}
	ln, err := net.Listen("tcp", app)
	if err != nil {
		t.Fatal(err)
	}
	up := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken" {
			w.WriteHeader(502)
		}
		fmt.Fprint(w, "the app")
	})}
	go func() { _ = up.Serve(ln) }()
	defer up.Close()
	if code, body := ask("GET", "/"); code != 200 || body != "the app" {
		t.Errorf("up: %d %q", code, body)
	}
	if code, body := ask("GET", "/broken"); code != 502 || body != "the app" {
		t.Errorf("the app's own error: %d %q", code, body)
	}
}
