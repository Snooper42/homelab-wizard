package linkscmd

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// waitAddress is a new address that no film opens at yet (its certificate, a name not known everywhere so far).
const waitAddress = "address"

// movedTries is how many links are tried at a new address before any is written. TorBox may lack one or two.
const movedTries = 5

// movedRecord is kept in data/links-address.json: no link, and never a signature.
type movedRecord struct {
	Address string    `json:"address,omitempty"` // where links open
	Own     string    `json:"own,omitempty"`     // and those the homelab plays itself
	Earlier []string  `json:"earlier,omitempty"` // and where they did
	Tried   time.Time `json:"tried,omitzero"`
	Since   time.Time `json:"since,omitzero"` // moving since
	Done    time.Time `json:"done,omitzero"`
	Wait    string    `json:"wait,omitempty"`   // for what
	Left    int       `json:"left,omitempty"`   // still at another address
	Moved   int       `json:"moved,omitempty"`  // moved to this one
	Others  int       `json:"others,omitempty"` // left alone: not known to be the homelab's
	Told    bool      `json:"told,omitempty"`   // that they still aren't moved
}

func movedPath(root string) string { return filepath.Join(root, "data", "links-address.json") }

func loadMoved(root string) (r movedRecord) {
	if b, err := lockedfile.Read(movedPath(root)); err == nil {
		_ = json.Unmarshal(b, &r) // unreadable: looked at anew
	}
	return r
}

func (r movedRecord) save(root string) error {
	data, _ := json.Marshal(r)
	return errors.Join(os.MkdirAll(filepath.Join(root, "data"), 0o755), lockedfile.Write(movedPath(root), append(data, '\n'), 0o600))
}

func (r movedRecord) due(now time.Time) bool {
	every := signRetry
	if now.Sub(r.Since) >= time.Hour {
		every = signLater
	}
	gap := now.Sub(r.Tried)
	return r.Done.IsZero() && (gap < 0 || gap >= every)
}

// moved is what a round of it did.
type moved struct {
	Now    int    // links given the new address
	Others int    // and those left alone: not known to be the homelab's
	Late   string // an hour on they still aren't all, and what for: said once
}

// follow gives every link of the library the address Decypharr's open at, once Connect apps has given Decypharr that
// one. Nothing is written before a film opened there. Back to an earlier address, they go the same way.
func (s signer) follow(ctx context.Context, now time.Time) (did moved, err error) {
	address := strings.TrimRight(s.household, "/")
	set, err := decypharrconf.ReadLinks(s.conf)
	rec, at := loadMoved(s.root), s.opensAt()
	if at != "" && at != address && at != rec.Address && !slices.Contains(rec.Earlier, at) {
		// Where links open until Connect apps says otherwise: known by the time it does.
		rec.Earlier = append(rec.Earlier, at)
		if err := rec.save(s.root); err != nil {
			return did, err
		}
	}
	if address == "" || err != nil || set.Secret == "" || at != address {
		return did, nil // not there yet
	}
	if rec.Address != address {
		earlier := slices.DeleteFunc(rec.Earlier, func(a string) bool { return a == address || a == rec.Address })
		if rec.Address != "" {
			earlier = append(earlier, rec.Address)
		}
		rec = movedRecord{Address: address, Own: s.own.Address, Earlier: earlier, Since: now}
	}
	if s.own.Address != "" && rec.Own != s.own.Address {
		rec = movedRecord{Address: address, Own: s.own.Address, Earlier: rec.Earlier, Since: now}
	}
	if !rec.due(now) {
		return did, nil
	}
	rec.Tried = now
	if err := rec.save(s.root); err != nil {
		return did, err // not kept, it would be done every minute
	}
	wait := func(why string, left int, err error) (moved, error) {
		rec.Wait, rec.Left = why, left
		if !rec.Told && now.Sub(rec.Since) >= time.Hour {
			rec.Told, did.Late = true, why
		}
		return did, errors.Join(err, rec.save(s.root))
	}

	look := func() (links.MovedLibrary, error) {
		out, err := s.read(ctx)
		return links.ParseMoved(out, set.Secret, address, s.ours(), s.own), err
	}
	l, err := look()
	if err != nil || l.Links < s.expect-s.expect/10 {
		return wait(waitDrive, 0, err) // away, or a part of it
	}
	if before := len(l.Old) + len(l.Own); before > 0 {
		// Each kind has an address of its own, and goes there once a film opens at it.
		var old []links.Resign
		for _, its := range [][]links.Resign{l.Old, l.Own} {
			if len(its) > 0 && s.opens(ctx, its) {
				old = append(old, its...)
			}
		}
		if len(old) == 0 {
			return wait(waitAddress, before, ctx.Err())
		}
		werr := s.write(ctx, old)
		if l, err = look(); err != nil {
			return wait(waitDrive, 0, errors.Join(werr, err))
		}
		left := map[string]bool{}
		for _, o := range slices.Concat(l.Old, l.Own) {
			left[o.Path] = true
		}
		var done []string
		for _, o := range old {
			if !left[o.Path] {
				done = append(done, o.Path)
			}
		}
		did.Now = len(done)
		rec.Moved += len(done)
		if len(done) > 0 {
			err = s.tell(ctx, done) // its own scan finds them too
		}
		switch {
		case len(done) < len(old):
			return wait(waitWrite, len(left), errors.Join(werr, err))
		case len(left) > 0:
			return wait(waitAddress, len(left), err)
		}
	}
	did.Others = l.Left
	rec.Done, rec.Wait, rec.Left, rec.Others = now, "", 0, l.Left
	return did, errors.Join(err, rec.save(s.root))
}

// lateWhy is what the alert says of links that couldn't be moved yet.
func lateWhy(wait string) string {
	switch wait {
	case waitAddress:
		return "This computer can't open a film at the new address, so they stay as they are. If that's a Tailscale address, turn Tailscale on here; if it's your domain, open Decypharr there in a browser. It's tried again every few hours."
	case waitDrive:
		return "The media drive can't be read. Plug it in; it's tried again every few hours."
	}
	return "Sonarr or Radarr can't write some of them. Check that the media drive isn't full or read-only; it's tried again every few hours."
}

// opensAt is the address Decypharr writes in its own links; "" when it says none.
func (s signer) opensAt() string {
	var f struct {
		At string `json:"app_url"`
	}
	data, err := lockedfile.ReadIn(s.conf, decypharrconf.Path)
	if err != nil || json.Unmarshal(data, &f) != nil {
		return ""
	}
	return strings.TrimRight(f.At, "/")
}

// ours is whether an address is the homelab's own Decypharr, now or before. Any other may be somebody else's, also
// while nothing answers there: a link of theirs, signed or moved by us, would be broken for good.
func (s signer) ours() func(base string) bool {
	rec, here := loadMoved(s.root), strings.TrimRight(s.base, "/")
	own := append([]string{s.opensAt(), strings.TrimRight(s.household, "/"), rec.Address, here, strings.Replace(here, "//localhost:", "//127.0.0.1:", 1)}, rec.Earlier...)
	return func(base string) bool {
		return base != "" && slices.ContainsFunc(own, func(o string) bool { return strings.EqualFold(o, base) })
	}
}

// opens is whether one of some links, taken from all over the library, is a film at its new address.
func (s signer) opens(ctx context.Context, some []links.Resign) bool {
	client := &http.Client{Timeout: time.Minute}
	n := min(movedTries, len(some))
	for i := range n {
		at := some[i*len(some)/n].Now
		if v, err := links.Probe(ctx, client, links.Base(at), at); err == nil && v.Size > 0 {
			return true
		}
	}
	return false
}
