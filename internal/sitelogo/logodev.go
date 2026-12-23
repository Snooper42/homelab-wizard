package sitelogo

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// LogoDevURL is where Logo.dev serves a company's logo by its website's
// name, or by a brand's name under name/; the tests answer for it.
var LogoDevURL = "https://img.logo.dev/"

// logoDevClient asks Logo.dev (the tests' server is on this machine, which
// client refuses).
var logoDevClient = client

var (
	// ErrNoLogo is Logo.dev's answer that it has no logo for what was
	// asked (fallback=404): asked, and not worth asking again.
	ErrNoLogo = errors.New("Logo.dev has no logo for it")
	// errLogoDevKey is the key refused (401, 403): nothing more is asked.
	errLogoDevKey = errors.New("Logo.dev refused the key in Settings (LOGO_DEV_TOKEN)")
	// errLogoDevBusy is too many asked for now (429): the rest wait.
	errLogoDevBusy = errors.New("Logo.dev asks to wait: the rest are asked later")
)

// FromLogoDev asks Logo.dev for the logo of the website typed (Site), with
// the household's publishable key (LOGO_DEV_TOKEN, opt-in). Only the site's
// name goes: never an amount or an account. A logo Logo.dev doesn't have is
// an error (fallback=404, not its monogram), so Get the real logo goes on to
// the site itself. Errors never carry the address, which holds the key.
func FromLogoDev(ctx context.Context, typed, token string) (Logo, error) {
	site, err := Site(typed)
	if err != nil {
		return Logo{}, err
	}
	host := strings.TrimPrefix(site.Hostname(), "www.")
	l, err := logoDev(ctx, url.PathEscape(host), host, token, 128)
	switch {
	case err == nil:
		return l, nil
	case errors.Is(err, errNoKey) || errors.Is(err, errLogoDevKey):
		return Logo{}, err
	case ctx.Err() != nil:
		return Logo{}, fmt.Errorf("Logo.dev didn't answer in time for %s", host)
	case errors.Is(err, errNotImage):
		return Logo{}, fmt.Errorf("Logo.dev sent something for %s that isn't an image", host)
	}
	return Logo{}, fmt.Errorf("Logo.dev has no logo for %s", host)
}

var (
	errNoKey    = errors.New("no Logo.dev key: add one in Settings (LOGO_DEV_TOKEN) to ask Logo.dev")
	errNotImage = errors.New("Logo.dev sent something that isn't an image")
	errLater    = errors.New("Logo.dev didn't answer this time")
)

// logoDev asks Logo.dev for one logo at path (a website's name, or name/
// and a brand's name), size pixels square drawn twice as fine, as a PNG.
// What it answers: the logo; ErrNoLogo (none there); errLogoDevKey or
// errLogoDevBusy (ask nothing more now); or anything else, to try again
// another time (a 202 is Logo.dev still fetching that logo, its picture
// a stand-in).
func logoDev(ctx context.Context, path, label, token string, size int) (Logo, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return Logo{}, errNoKey
	}
	address := LogoDevURL + path + "?" + url.Values{"token": {token}, "size": {fmt.Sprint(size)}, "format": {"png"}, "retina": {"true"}, "fallback": {"404"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Logo{}, errLater
	}
	req.Header.Set("Accept", "image/*")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; HomelabWizard logo lookup)")
	res, err := logoDevClient().Do(req)
	if err != nil {
		// The error names the address, which holds the key: never passed on.
		return Logo{}, errLater
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return Logo{}, ErrNoLogo
	case http.StatusUnauthorized, http.StatusForbidden:
		return Logo{}, errLogoDevKey
	case http.StatusTooManyRequests:
		return Logo{}, errLogoDevBusy
	default:
		return Logo{}, errLater
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxImage+1))
	if err != nil || len(body) > maxImage {
		return Logo{}, errLater
	}
	kind := imageType(body)
	if kind == "" {
		return Logo{}, errNotImage
	}
	return Logo{Image: "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(body), From: "Logo.dev (" + label + ")"}, nil
}

// Ask is one logo Finances would like from Logo.dev, by the key it is kept
// under in the plan (a brand's, or "name:" and a payee's name): by its
// website when the brand's is known, else by its name.
type Ask struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Site string `json:"site,omitempty"`
}

// Looked is what a round of asking found: each logo found by its key, the
// keys asked (found or not: never asked again), and why it stopped early,
// if it did (the key refused, or Logo.dev asking to wait).
type Looked struct {
	Found   map[string]string `json:"found,omitempty"`
	Asked   []string          `json:"asked,omitempty"`
	Stopped string            `json:"stopped,omitempty"`
}

// MaxAsks is the most asked in one round; the rest wait for the next.
const MaxAsks = 40

// LogoSize is the side, in pixels, a logo is kept at: asked of Logo.dev at
// half of it, drawn twice as fine: sharp at the largest Finances draws one
// (42 points) on a phone, and small enough to keep hundreds in the plan.
const LogoSize = 144

// maxName is the longest name asked of Logo.dev; a longer one is a bank's
// line, not a shop's name.
const maxName = 60

// LookUp asks Logo.dev, one after another, for the logos asks name (at most
// MaxAsks), with the household's key. Only a website's name or a shop's
// name goes, never an amount or an account; the key is in no error and
// nothing that comes back. A logo found, or Logo.dev saying it has none, is
// asked: kept so it is never asked again. A name that can't be a shop's (no
// letter, too long) is asked without asking. Anything else (no answer in
// time, a 500, a stand-in while Logo.dev fetches) is left for the next round.
func LookUp(ctx context.Context, token string, asks []Ask) Looked {
	return LookUpAt(ctx, token, asks, LogoSize)
}

// LookUpAt is LookUp for logos side pixels square.
func LookUpAt(ctx context.Context, token string, asks []Ask, side int) Looked {
	var out Looked
	if strings.TrimSpace(token) == "" {
		return out
	}
	seen := map[string]bool{}
	for _, a := range asks {
		if len(seen) >= MaxAsks || ctx.Err() != nil {
			break
		}
		a.Key = strings.TrimSpace(a.Key)
		if a.Key == "" || seen[a.Key] {
			continue
		}
		seen[a.Key] = true
		// The next way only when Logo.dev has none for the one before.
		l, err := Logo{}, error(ErrNoLogo)
		for _, w := range waysToAsk(a) {
			path, label, ok := askPath(w)
			if !ok {
				continue
			}
			one, cancel := context.WithTimeout(ctx, 10*time.Second)
			l, err = logoDev(one, path, label, token, side/2)
			cancel()
			if !errors.Is(err, ErrNoLogo) && !errors.Is(err, errNotImage) {
				break
			}
		}
		switch {
		case err == nil:
			if out.Found == nil {
				out.Found = map[string]string{}
			}
			out.Found[a.Key] = l.Image
			out.Asked = append(out.Asked, a.Key)
		case errors.Is(err, ErrNoLogo), errors.Is(err, errNotImage):
			out.Asked = append(out.Asked, a.Key)
		case errors.Is(err, errLogoDevKey), errors.Is(err, errLogoDevBusy):
			out.Stopped = err.Error()
			return out
		}
	}
	return out
}

// endings are the words after a shop's name that aren't its name. None says
// what the shop sells: "Corner Coffee" is not the company named Corner.
var endings = map[string]bool{"store": true, "stores": true, "online": true, "usa": true, "us": true, "inc": true, "llc": true, "co": true, "corp": true, "ltd": true, "supercenter": true, "superstore": true, "website": true}

// waysToAsk is what to try for an ask, best first: its website alone when
// it has one (its name isn't sent then), else its name, then its name
// without its ending.
func waysToAsk(a Ask) []Ask {
	if strings.TrimSpace(a.Site) != "" {
		return []Ask{a}
	}
	out := []Ask{a}
	words := strings.Fields(a.Name)
	n := len(words)
	for n > 1 && endings[strings.ToLower(strings.Trim(words[n-1], ".,"))] {
		n--
	}
	if n < len(words) {
		out = append(out, Ask{Key: a.Key, Name: strings.TrimRight(strings.Join(words[:n], " "), ",")})
	}
	return out
}

// askPath is where on Logo.dev an ask goes: its website's name when it has
// one (a public one: Site), else name/ and its name; not ok when neither
// can be asked.
func askPath(a Ask) (path, label string, ok bool) {
	if strings.TrimSpace(a.Site) != "" {
		site, err := Site(a.Site)
		if err != nil {
			return "", "", false
		}
		host := strings.TrimPrefix(site.Hostname(), "www.")
		return url.PathEscape(host), host, true
	}
	name := strings.Join(strings.Fields(a.Name), " ")
	if name == "" || len(name) > maxName || !strings.ContainsFunc(name, unicode.IsLetter) {
		return "", "", false
	}
	// As Logo.dev's own examples write it: AT&T as AT%26T, a space as %20.
	return "name/" + strings.ReplaceAll(url.QueryEscape(name), "+", "%20"), name, true
}
