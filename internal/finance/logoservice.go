package finance

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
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
// key asked in LogosAsked and LogosTried. An image the service gave before,
// kept small, gives way to the same picture drawn finer. A save another device makes at the same moment
// is waited out (read again, up to three times). Nothing new: the plan as
// it is, unsaved.
func KeepLogos(path string, found map[string]string, asked []string) (Plan, error) {
	for range 3 {
		p, err := Load(path)
		if err != nil {
			return p, err
		}
		changed := false
		was, tried := setOf(p.LogosAsked), setOf(p.LogosTried)
		finer := map[string]bool{}
		for k, img := range found {
			k = strings.TrimSpace(k)
			finer[k] = was[k] && finerCopy(p.Logos[k], img)
		}
		for _, k := range asked {
			if k = strings.TrimSpace(k); k == "" || tried[k] {
				continue
			}
			tried[k] = true
			p.LogosTried = append(p.LogosTried, k)
			changed = true
			// An image there that the service never gave is the household's.
			if !was[k] && p.Logos[k] == "" {
				was[k] = true
				p.LogosAsked = append(p.LogosAsked, k)
			}
		}
		for k, img := range found {
			if k = strings.TrimSpace(k); k == "" || (p.Logos[k] != "" && !finer[k]) || len(keptLogos(map[string]string{k: img})) == 0 {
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
	asked, tried := setOf(p.LogosAsked), setOf(p.LogosTried)
	var left []sitelogo.Ask
	var fine []string
	for _, x := range asks {
		k := strings.TrimSpace(x.Key)
		switch img := p.Logos[k]; {
		case tried[k], img != "" && !asked[k]:
		case img != "" && logoSide(img) >= fineSide:
			fine = append(fine, k)
		default:
			left = append(left, x)
		}
	}
	if len(left)+len(fine) == 0 {
		return nil, "", nil
	}
	got := sitelogo.LookUp(ctx, token, left)
	got.Asked = append(got.Asked, fine...)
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

func setOf(keys []string) map[string]bool {
	out := map[string]bool{}
	for _, k := range keys {
		out[k] = true
	}
	return out
}

// fineSide is the side, in pixels, from which a kept logo is sharp enough
// as it is (Finances draws none past 42 points, on a phone 126 pixels).
const fineSide = 120

// logoImage is a kept logo's picture; nil for one that can't be read here
// (a WebP, which only a device makes, is never the service's).
func logoImage(dataURL string) image.Image {
	_, b64, ok := strings.Cut(dataURL, ";base64,")
	if !ok {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || c.Width > MaxLogoSide || c.Height > MaxLogoSide {
		return nil
	}
	m, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	return m
}

func logoSide(dataURL string) int {
	m := logoImage(dataURL)
	if m == nil {
		return 0
	}
	return max(m.Bounds().Dx(), m.Bounds().Dy())
}

// finerCopy says whether next is the picture kept as now, only larger: a
// logo changed by hand since isn't the same picture, and stays.
func finerCopy(now, next string) bool {
	a, b := logoImage(now), logoImage(next)
	if a == nil || b == nil || max(a.Bounds().Dx(), a.Bounds().Dy()) >= fineSide || max(b.Bounds().Dx(), b.Bounds().Dy()) < fineSide {
		return false
	}
	x, y := thumb(a), thumb(b)
	var off float64
	for i := range x {
		off += max(x[i]-y[i], y[i]-x[i])
	}
	return off/float64(len(x)) < 0.06
}

// thumb is a picture as 12 by 12 averages over white, each 0 to 1, so two
// sizes of one picture can be compared.
func thumb(m image.Image) []float64 {
	const n = 12
	r := m.Bounds()
	sum, count := make([]float64, n*n*3), make([]float64, n*n)
	for y := range r.Dy() {
		for x := range r.Dx() {
			at := (y*n/r.Dy())*n + x*n/r.Dx()
			cr, cg, cb, ca := m.At(r.Min.X+x, r.Min.Y+y).RGBA()
			for c, v := range [3]uint32{cr, cg, cb} {
				sum[at*3+c] += float64(v+0xffff-ca) / 0xffff
			}
			count[at]++
		}
	}
	for i := range sum {
		sum[i] /= max(count[i/3], 1)
	}
	return sum
}
