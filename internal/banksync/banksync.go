// Package banksync brings the household's bank into Finances by itself,
// once a day, through the SimpleFIN link kept in .env (internal/simplefin;
// docs/Bank Sync.md). Only the accounts matched by hand once are read into
// the ledger, each new transaction waits under To review, and nothing about
// money is written in a log or an alert.
package banksync

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

const (
	// Key keeps SimpleFIN's access link in .env (0600).
	Key = "SIMPLEFIN_ACCESS_SECRET"
	// Days is how far back a read asks: SimpleFIN keeps about 90 days.
	Days = 90
	// maxReads is the most asked of SimpleFIN in 24 hours, by hand or by
	// itself: it turns a link off that asks more than 24 times a day.
	maxReads = 20
	// The day's read is at a random minute from firstHour, for windowMinutes.
	firstHour, windowMinutes = 5, 180
	// A read that failed is tried again after retry, maxTries times a day.
	retry, maxTries = 2 * time.Hour, 4
	// keepSeen is how long a transaction's ID is remembered: longer than a read goes back.
	keepSeen = 2 * Days
)

// ErrTooOften is a read refused here, before SimpleFIN turns the link off.
var ErrTooOften = errors.New("the bank was read 20 times today, the most SimpleFIN allows: try again tomorrow")

// State is data/finance-bank.json: when the bank is read, and what came of it.
type State struct {
	Next  time.Time   `json:"next,omitzero"` // the next read by itself
	Last  time.Time   `json:"last,omitzero"` // the last that worked
	Reads []time.Time `json:"reads,omitempty"`
	Tries int         `json:"tries,omitempty"` // that failed since the last that worked
	// Refused: SimpleFIN no longer lets this homelab in. Nothing is asked
	// of it again until the bank is connected again (Connected).
	Refused bool   `json:"refused,omitempty"`
	Problem string `json:"problem,omitempty"`
	// Asks is how many reads in a row a bank asked to be signed in to again.
	Asks int               `json:"asks,omitempty"`
	Seen map[string]string `json:"seen,omitempty"` // each transaction's ID there, and its day
}

// Path is the sync's record in the homelab folder.
func Path(root string) string { return filepath.Join(root, "data", "finance-bank.json") }

// Load reads the record; none yet, or one that can't be read, is an empty one.
func Load(root string) State {
	var s State
	if data, err := os.ReadFile(Path(root)); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

// change saves the record as f leaves it, owner-only.
func change(root string, f func(*State)) error {
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		return err
	}
	return lockedfile.Update(Path(root), 0o600, func(old []byte) ([]byte, bool) {
		var s State
		_ = json.Unmarshal(old, &s)
		f(&s)
		data, err := json.MarshalIndent(s, "", "  ")
		return append(data, '\n'), err == nil
	})
}

// Connected starts the sync afresh for a bank connected now; the
// transactions seen stay known, as the same bank's have the same IDs.
func Connected(root string) error {
	return change(root, func(s *State) { *s = State{Seen: s.Seen, Reads: s.Reads} })
}

// Allow counts one read of SimpleFIN, or refuses it with ErrTooOften.
func Allow(root string, now time.Time) error {
	over := false
	if err := change(root, func(s *State) {
		kept := s.Reads[:0]
		for _, t := range s.Reads {
			if now.Sub(t) < 24*time.Hour {
				kept = append(kept, t)
			}
		}
		if s.Reads = kept; len(kept) >= maxReads {
			over = true
			return
		}
		s.Reads = append(s.Reads, now)
	}); err != nil {
		return err
	}
	if over {
		return ErrTooOften
	}
	return nil
}

// tomorrow is a random minute of the window on the day after now.
func tomorrow(now time.Time) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d+1, firstHour, rand.IntN(windowMinutes), 0, 0, now.Location()) // #nosec G404 -- spreads the load, no secret
}

// Due is whether the bank is read by itself now: connected, an account
// matched to one there, not refused, and the day's time has come (or went
// by while the computer slept). The first time, it picks tomorrow's.
func Due(root, access string, now time.Time) bool {
	if access == "" {
		return false
	}
	s := Load(root)
	if s.Refused || !s.Next.IsZero() && now.Before(s.Next) {
		return false
	}
	if p, err := finance.Load(finance.Path(root)); err != nil || !matched(p) || finance.HasSealed(root) {
		return false
	}
	if s.Next.IsZero() {
		_ = change(root, func(s *State) { s.Next = tomorrow(now) })
		return false
	}
	return true
}

func matched(p finance.Plan) bool {
	for _, a := range p.Accounts {
		if a.SimpleFIN != "" {
			return true
		}
	}
	return false
}

// ErrNotSet is a sync with no bank connected, or no account matched yet.
var ErrNotSet = errors.New("no bank to read: connect one in Finances › Transactions › From the bank, and bring each account in once by hand")

// Outcome is one sync: what came in, and what the household is told, once.
type Outcome struct {
	Result
	// Reconnect: SimpleFIN no longer lets this homelab in, said now for the
	// first time. SignIn: a bank has asked to be signed in to again, twice.
	Reconnect bool `json:"reconnect"`
	SignIn    bool `json:"signIn"`
}

// Fetch reads SimpleFIN; the tests answer for it.
var Fetch = simplefin.Fetch

// Sync reads the bank and brings in what is new. With apply off it says
// what would come in and saves nothing but the read it cost.
func Sync(ctx context.Context, root, access string, now time.Time, apply bool) (Outcome, error) {
	var out Outcome
	p, err := finance.Load(finance.Path(root))
	if err != nil {
		return out, err
	}
	if access == "" || !matched(p) || finance.HasSealed(root) {
		return out, ErrNotSet
	}
	if err := Allow(root, now); err != nil {
		if apply {
			_ = change(root, func(s *State) { s.Next = tomorrow(now) })
		}
		return out, err
	}
	read, err := Fetch(ctx, access, now.AddDate(0, 0, -Days), now.Location())
	if err != nil {
		if !apply {
			return out, err
		}
		return failed(root, now, err)
	}
	seen := Load(root).Seen
	if !apply {
		_, out.Result, err = merge(root, read, seen, now, false)
		return out, err
	}
	seen, out.Result, err = merge(root, read, seen, now, true)
	if err != nil {
		return failed(root, now, err)
	}
	old := now.AddDate(0, 0, -keepSeen).Format(time.DateOnly)
	err = change(root, func(s *State) {
		s.Last, s.Next, s.Tries, s.Refused, s.Problem = now, tomorrow(now), 0, false, ""
		if s.Seen == nil {
			s.Seen = map[string]string{}
		}
		for id, day := range seen {
			s.Seen[id] = day
		}
		for id, day := range s.Seen {
			if day < old {
				delete(s.Seen, id)
			}
		}
		if out.Missing > 0 {
			s.Problem = "An account matched here isn't at SimpleFIN: match it again in From the bank"
		}
		if len(read.Problems) == 0 {
			s.Asks = 0
			return
		}
		s.Asks++
		s.Problem = "A bank needs a look at simplefin.org"
		out.SignIn = s.Asks == 2 // one day's hiccup is not worth an alert
	})
	return out, err
}

// merge brings the read into Finances as they are now. The plan or the
// ledger saved meanwhile on another device is read again, never written over.
func merge(root string, read simplefin.Read, was map[string]string, now time.Time, apply bool) (seen map[string]string, res Result, err error) {
	for range 3 {
		seen = map[string]string{}
		for id, day := range was {
			seen[id] = day
		}
		var p finance.Plan
		var l finance.Ledger
		if p, err = finance.Load(finance.Path(root)); err != nil {
			return seen, res, err
		}
		if l, err = finance.LoadLedger(finance.LedgerPath(root)); err != nil {
			return seen, res, err
		}
		var again Result
		p, l, again = bringIn(p, l, read, seen, now)
		// What the ledger took before the plan's save was refused is in already now.
		res.Added, res.Matched, res.Balances = res.Added+again.Added, res.Matched+again.Matched, again.Balances
		res.Missing = again.Missing
		if !apply {
			return seen, res, nil
		}
		if again.Added+again.Matched > 0 {
			if _, err = finance.SaveLedger(finance.LedgerPath(root), l, p); errors.Is(err, finance.ErrChanged) {
				res = Result{}
				continue
			}
			if err != nil {
				return seen, Result{}, err
			}
		}
		if again.Balances > 0 {
			if _, err = finance.Save(finance.Path(root), p); errors.Is(err, finance.ErrChanged) {
				continue
			}
		}
		return seen, res, err
	}
	return seen, res, err
}

// failed notes a read that didn't work and when to try again: in a couple
// of hours, a few times, then tomorrow; never while SimpleFIN refuses.
func failed(root string, now time.Time, why error) (Outcome, error) {
	var out Outcome
	err := change(root, func(s *State) {
		s.Problem = why.Error()
		if errors.Is(why, simplefin.ErrRefused) {
			out.Reconnect = !s.Refused
			s.Refused = true
			return
		}
		s.Tries++
		s.Next = now.Add(retry)
		if s.Tries%maxTries == 0 || errors.Is(why, simplefin.ErrPayment) {
			s.Next = tomorrow(now)
		}
	})
	return out, errors.Join(why, err)
}
