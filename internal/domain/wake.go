package domain

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/npm"
)

const (
	wakeFrom = "# homelab: an app asleep wakes here"
	wakeTo   = "# homelab: end"
)

// wakeBlock is what an app's proxy host gets so that opening it wakes it: the proxy goes to the app itself, not the
// port the agent answers on for it (internal/wake), and a stopped one is only a 502 there. Only a visit goes on to the
// port: a change sent to an app that ended midway must never be sent a second time. The name is in a variable, as in
// the proxy's own settings: nginx refuses a whole host over a name it can't look up as it starts.
func wakeBlock(port int) string {
	return fmt.Sprintf(`%s
error_page 502 = @homelab_wake;
location @homelab_wake {
  if ($request_method !~ ^(GET|HEAD)$) { return 502; }
  set $homelab_wake host.docker.internal;
  proxy_set_header Host $host;
  proxy_set_header X-Forwarded-Proto $scheme;
  proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
  proxy_set_header X-Real-IP $remote_addr;
  proxy_http_version 1.1;
  proxy_connect_timeout 5s;
  proxy_read_timeout 200s;
  proxy_pass http://$homelab_wake:%d$request_uri;
}
%s`, wakeFrom, port, wakeTo)
}

// withWake is a host's own settings with the block for port, and all someone wrote there by hand kept. One with an
// error_page 502 of its own is left as it is.
func withWake(settings string, port int) string {
	rest := settings
	if before, after, ok := strings.Cut(settings, wakeFrom); ok {
		_, after, _ = strings.Cut(after, wakeTo)
		rest = strings.TrimSpace(strings.TrimSpace(before) + "\n" + strings.TrimSpace(after))
	}
	for line := range strings.Lines(rest) {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "error_page" && slices.Contains(f[1:], "502") {
			return settings
		}
	}
	return strings.TrimSpace(rest + "\n" + wakeBlock(port))
}

// WakeHosts has the proxy hosts among names wake their app, each by the port it has on this computer. A name without
// a host, and one switched off by hand, is left alone.
func WakeHosts(ctx context.Context, c *npm.Client, ports map[string]int) error {
	hosts, err := c.ProxyHosts(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, h := range hosts {
		for _, name := range h.DomainNames {
			port, ok := ports[strings.ToLower(name)]
			if !ok || h.Off() {
				continue
			}
			if want := withWake(h.AdvancedConfig, port); want != h.AdvancedConfig {
				h.AdvancedConfig = want
				if err := c.UpdateProxyHost(ctx, h.ID, h); err != nil {
					failed = append(failed, fmt.Errorf("%s: %w", name, err))
				}
			}
			break
		}
	}
	return errors.Join(failed...)
}
