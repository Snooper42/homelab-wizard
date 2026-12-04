package finance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/sitelogo"
)

// MaxLogosAsked is the most keys LogosAsked keeps: the newest, past which
// the oldest would be asked again (no household has this many payees).
const MaxLogosAsked = 5000

// keptAsked is LogosAsked with no blank and no key twice, the newest
// MaxLogosAsked; none is nil.
func keptAsked(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, k := range in {
		k = strings.TrimSpace(k)
		if k == "" || len(k) > 200 || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	if len(out) > MaxLogosAsked {
		out = out[len(out)-MaxLogosAsked:]
	}
	return out
}

// KeepLogos keeps what the logo service found in the plan at path, read
// fresh (so nothing another device saved meanwhile is lost): each logo
// under its key unless the household has an image there already, and every
// key asked in LogosAsked. A save another device makes at the same moment
// is waited out (read again, up to three times). Nothing new: the plan as
// it is, unsaved.
func KeepLogos(path string, found map[string]string, asked []string) (Plan, error) {
	for range 3 {
		p, err := Load(path)
		if err != nil {
			return p, err
		}
		changed := false
		was := map[string]bool{}
		for _, k := range p.LogosAsked {
			was[k] = true
		}
		for _, k := range asked {
			if k = strings.TrimSpace(k); k != "" && !was[k] {
				was[k] = true
				p.LogosAsked = append(p.LogosAsked, k)
				changed = true
			}
		}
		for k, img := range found {
			if k = strings.TrimSpace(k); k == "" || p.Logos[k] != "" || len(keptLogos(map[string]string{k: img})) == 0 {
				continue
			}
			if p.Logos == nil {
				p.Logos = map[string]string{}
			}
			p.Logos[k] = img
			changed = true
		}
		if !changed {
			return p, nil
		}
		saved, err := Save(path, p)
		if !errors.Is(err, ErrChanged) {
			return saved, err
		}
	}
	return Plan{}, ErrChanged
}

// FindLogos is a round of the logo service for the computer and the web
// page alike: asked, kept, and Finances as they are now (nil when nothing
// was asked).
func FindLogos(ctx context.Context, root, token string, asks []sitelogo.Ask) (*View, string, error) {
	p, err := Load(Path(root))
	if err != nil {
		return nil, "", err
	}
	asked := map[string]bool{}
	for _, k := range p.LogosAsked {
		asked[k] = true
	}
	var left []sitelogo.Ask
	for _, x := range asks {
		if !asked[strings.TrimSpace(x.Key)] && p.Logos[strings.TrimSpace(x.Key)] == "" {
			left = append(left, x)
		}
	}
	if len(left) == 0 {
		return nil, "", nil
	}
	got := sitelogo.LookUp(ctx, token, left)
	if len(got.Asked) == 0 {
		return nil, got.Stopped, nil
	}
	saved, err := KeepLogos(Path(root), got.Found, got.Asked)
	if err != nil {
		return nil, got.Stopped, err
	}
	ledger, _ := LoadLedger(LedgerPath(root))
	v := ProjectWith(saved, ledger, time.Now(), Ahead)
	return &v, got.Stopped, nil
}
