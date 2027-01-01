package cli

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/settings"
)

// SecretValues are the values in .env that must never leave this machine.
func (h *Homelab) SecretValues() map[string]string {
	return settings.SecretValues(h.Root, h.EnvMap())
}

// EndOfLog reads the last minute of a container's log, both its streams, with
// the homelab's secrets taken out; "" when it can't.
func (h *Homelab) EndOfLog(client *docker.Client) func(ctx context.Context, container string) string {
	return func(ctx context.Context, container string) string {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		out, err := procattr.Hide(exec.CommandContext(ctx, client.Bin, "logs", "--since", "1m", "--tail", "400", container)).CombinedOutput()
		if err != nil {
			return ""
		}
		return Redact(string(out), h.SecretValues())
	}
}

var tokenPatterns = []*regexp.Regexp{
	regexp.MustCompile(`tk_[A-Za-z0-9]{8,}`),                         // ntfy access tokens
	regexp.MustCompile(`eyJ[A-Za-z0-9_-]{10,}(?:\.[A-Za-z0-9_-]+)*`), // JWTs and tunnel tokens
	regexp.MustCompile(`(?i)((?:bearer|basic)\s+)[A-Za-z0-9._~+/=-]{12,}`),
	regexp.MustCompile(`(?i)(hc-ping\.com/)[A-Za-z0-9-]{8,}`), // healthchecks.io ping URLs
	regexp.MustCompile(`(://)[^/\s:@]+:[^/\s@]+@`),            // passwords in URLs
	regexp.MustCompile(`(?i)(auth=)[A-Za-z0-9_-]{12,}`),       // ntfy's auth query parameter
	// What lets a streamed link play.
	regexp.MustCompile(`(?i)([?&](?:s|sig|signature)=)[0-9a-f]{32,}`),
	// An app's own secrets, which .env does not hold: a password it made
	// and prints (qBittorrent's "A temporary password is provided for this
	// session: …"), and key=value or JSON forms (Jellyfin's ?api_key=…).
	regexp.MustCompile(`(?i)((?:temporary|initial|generated|default|admin|administrator)\s+password\b[^:\n]{0,60}:\s*)[^\s"'\[]+`),
	regexp.MustCompile(`(?i)((?:password|passwd|secret|token|api[_-]?key|apikey)["']?\s*[:=]\s*["']?)[^\s"',;&\[]+`),
}

// Redact replaces each secret value, and anything shaped like a token,
// with a marker naming what was there.
func Redact(text string, secrets map[string]string) string {
	text = settings.Hide(text, secrets)
	for _, re := range tokenPatterns {
		text = re.ReplaceAllStringFunc(text, func(m string) string {
			sub := re.FindStringSubmatch(m)
			if len(sub) > 1 && sub[1] != "" && strings.HasPrefix(m, sub[1]) {
				return sub[1] + "[redacted]"
			}
			return "[redacted]"
		})
	}
	return text
}
