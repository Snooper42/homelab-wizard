// Package servicelogo keeps the real logo of each paid service the apps
// replace (Home › Subscriptions), found on Logo.dev with the household's key
// (LOGO_DEV_TOKEN, opt-in) by the service's website, docs/Savings.md's
// services alone. Each website is asked once: what's found and every one
// asked, found or not, are kept in data/service-logos.json (0600, changed
// under its lock), so nothing is asked twice and the logos are there at once
// next time. Without the key nothing is asked of anyone. Only a website's
// name goes out (internal/sitelogo), never anything of the household's.
package servicelogo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/savings"
	"github.com/Snooper42/homelab-wizard/internal/sitelogo"
)

// Path is the record in the homelab folder.
func Path(root string) string { return filepath.Join(root, "data", "service-logos.json") }

// Kept is the record: each logo found, by the service as docs/Savings.md
// names it ("Hulu (No Ads)"), a PNG data URL; and every service asked.
type Kept struct {
	Logos map[string]string `json:"logos,omitempty"`
	Asked []string          `json:"asked,omitempty"`
	// Sharp are the services asked at side. A logo kept before that, at a smaller one, is asked once more.
	Sharp []string `json:"sharp,omitempty"`
}

// side is what a logo is asked at, in pixels: sharp on a tablet with the page pinched four times larger.
const side = 256

// Logos is what Subscriptions draws: whether the logo service is on (the
// household's key), each logo kept, and whether a round is asking now (the
// page asks again a little later).
type Logos struct {
	On      bool              `json:"on"`
	Logos   map[string]string `json:"logos,omitempty"`
	Finding bool              `json:"finding,omitempty"`
	// Stopped is why the last round stopped early (the key refused, Logo.dev asking to wait), if it did.
	Stopped string `json:"stopped,omitempty"`
}

// The most a logo may be (one of side is some 10 KB, a photo of a logo more) and the most kept.
const (
	maxLogo = 192 << 10
	maxKept = 500
)

// Load is the record; empty when there is none or it can't be read.
func Load(root string) Kept {
	var k Kept
	if data, err := lockedfile.Read(Path(root)); err == nil {
		_ = json.Unmarshal(data, &k)
	}
	return k
}

// keep adds what a round found and asked to the record at root, read fresh
// under its lock so a round from another device isn't lost.
func keep(root string, found map[string]string, asked []string) error {
	return lockedfile.Update(Path(root), 0o600, func(old []byte) ([]byte, bool) {
		var k Kept
		_ = json.Unmarshal(old, &k)
		seen := map[string]bool{}
		for _, a := range k.Asked {
			seen[a] = true
		}
		for _, a := range asked {
			if a = strings.TrimSpace(a); a != "" && !seen[a] && len(k.Asked) < maxKept {
				seen[a] = true
				k.Asked = append(k.Asked, a)
			}
			if !slices.Contains(k.Sharp, a) && slices.Contains(k.Asked, a) {
				k.Sharp = append(k.Sharp, a)
			}
		}
		for key, img := range found {
			if key = strings.TrimSpace(key); key == "" || !isLogo(img) || len(k.Logos) >= maxKept {
				continue
			}
			if k.Logos == nil {
				k.Logos = map[string]string{}
			}
			k.Logos[key] = img
		}
		data, err := json.Marshal(k)
		if err != nil {
			return nil, false
		}
		return append(data, '\n'), true
	})
}

// isLogo is whether img is a PNG data URL, small, that decodes as one.
func isLogo(img string) bool {
	data, ok := strings.CutPrefix(img, "data:image/png;base64,")
	if !ok || len(img) > maxLogo {
		return false
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return false
	}
	c, err := png.DecodeConfig(bytes.NewReader(b))
	return err == nil && c.Width > 0 && c.Width <= 512 && c.Height <= 512
}

// Asks are the services in docs/Savings.md not asked yet, and those whose logo was kept smaller than side, each by its website.
func Asks(root string, k Kept) []sitelogo.Ask {
	rows, err := savings.Load(root)
	if err != nil {
		return nil
	}
	asked := map[string]bool{}
	for _, a := range k.Asked {
		asked[a] = k.Logos[a] == "" || slices.Contains(k.Sharp, a)
	}
	var out []sitelogo.Ask
	for _, r := range rows {
		site := savings.Site(r.Replaces)
		if site == "" || asked[r.Replaces] {
			continue
		}
		asked[r.Replaces] = true
		out = append(out, sitelogo.Ask{Key: r.Replaces, Name: savings.Service(r.Replaces), Site: site})
	}
	return out
}

// One round at a time for this computer; Stopped is the last one's reason.
var (
	mu      sync.Mutex
	running = map[string]bool{}
	stopped = map[string]string{}
)

// lookUp is sitelogo.LookUpAt side; the tests answer for it.
var lookUp = func(ctx context.Context, token string, asks []sitelogo.Ask) sitelogo.Looked {
	return sitelogo.LookUpAt(ctx, token, asks, side)
}

// Get is what Subscriptions draws, at once: the logos kept. With the
// household's key, and services not asked yet, it starts a round on this
// computer (one at a time), and says Finding; the page asks again.
func Get(root, token string) Logos {
	if strings.TrimSpace(token) == "" {
		return Logos{Logos: Load(root).Logos}
	}
	// The record is read under the lock a round clears running under, after its save: read before it, a look as a
	// round ends would see the old record and no round, and ask every service again.
	mu.Lock()
	defer mu.Unlock()
	k := Load(root)
	out := Logos{On: true, Logos: k.Logos}
	out.Stopped = stopped[root]
	if running[root] {
		out.Finding = true
		return out
	}
	asks := Asks(root, k)
	// After the key was refused or Logo.dev asked to wait, nothing more is asked until the computer starts again.
	if len(asks) == 0 || out.Stopped != "" {
		return out
	}
	running[root] = true
	out.Finding = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		got := lookUp(ctx, token, asks)
		_ = keep(root, got.Found, got.Asked)
		mu.Lock()
		running[root] = false
		if got.Stopped != "" {
			stopped[root] = got.Stopped
		}
		mu.Unlock()
	}()
	return out
}
