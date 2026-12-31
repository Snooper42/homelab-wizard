// Package health checks URLs and remembers what was failing, so alerts are
// sent when something breaks or recovers rather than on every check.
package health

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Result is one check.
type Result struct {
	Name string
	// Shown is what a person calls what it checks, where Name is only the
	// key it is kept, alerted and snoozed by: "Hobbies" for "disk space
	// (photos)". "" for a check whose name says it.
	Shown  string
	URL    string
	Status int
	Err    error
}

// OK means the app answered. Redirects and login prompts count: the app is
// up. 5xx (including Cloudflare's 52x tunnel errors) and no answer do not.
func (r Result) OK() bool { return r.Err == nil && r.Status > 0 && r.Status < 500 }

// Problem describes a failed check.
func (r Result) Problem() string {
	if r.Err != nil {
		return r.Err.Error()
	}
	return fmt.Sprintf("HTTP %d", r.Status)
}

// Check requests url without following redirects.
func Check(ctx context.Context, client *http.Client, name, url string) Result {
	r := Result{Name: name, URL: url}
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		r.Err = err
		return r
	}
	resp, err := c.Do(req)
	if err != nil {
		r.Err = errors.Unwrap(err)
		if r.Err == nil {
			r.Err = err
		}
		r.Err = plain(r.Err)
		return r
	}
	resp.Body.Close()
	r.Status = resp.StatusCode
	return r
}

// plain says the usual ways a request fails in a few words: "nothing
// answers on its port", "no answer in time", "the connection was reset".
func plain(err error) error {
	p := err.Error()
	switch {
	case strings.Contains(p, "refused"):
		return errors.New("nothing answers on its port")
	case strings.Contains(p, "deadline") || strings.Contains(p, "timeout"):
		return errors.New("no answer in time")
	case strings.Contains(p, "reset"):
		return errors.New("the connection was reset")
	}
	return err
}

// State is what was failing at the last check, keyed by check name:
// confirmed failures, and checks that failed once and are waiting for a
// second run.
type State struct {
	Failing map[string]time.Time `json:"failing"`
	Pending map[string]int       `json:"pending,omitempty"`
	// The last run, for the desktop app: when, how many checks, and what
	// each failing check said.
	LastRun  time.Time         `json:"lastRun"`
	Checks   int               `json:"checks,omitempty"`
	Problems map[string]string `json:"problems,omitempty"`
	// Names are the checks the last run made, Check now's too: what passed is
	// said by name (Home's Test everything).
	Names []string `json:"names,omitempty"`
	// Shown is what people call what a check is about, by its name, for
	// those whose name doesn't say it (Result.Shown).
	Shown map[string]string `json:"shown,omitempty"`
	// Checked is the last Check now (Recheck): when the checks last ran
	// outside the schedule. LastRun stays the schedule's.
	Checked time.Time `json:"checked,omitzero"`
	// Found are checks a Check now saw failing that the schedule hasn't
	// confirmed: shown on Home at once (the owner, Dec 3), alerted about
	// only once the schedule confirms them. Since when it was seen.
	Found map[string]time.Time `json:"found,omitempty"`
	// Days counts each check's passing and total runs per day (local date),
	// for the last KeepDays days: how each app did this week, and the
	// Overview's fourteen squares.
	Days map[string]map[string][2]int `json:"days,omitempty"`
	// Outages are each check's times down in the last KeepDays days, oldest
	// first: what "94% up this week" was, for its hover.
	Outages map[string][]Outage `json:"outages,omitempty"`
	// Quick are failures the look every minute confirmed (Glance) before the
	// schedule did, each with how many scheduled runs in a row saw it too.
	// At two it is as any other: an app is restarted no sooner for being
	// alerted about sooner.
	Quick map[string]int `json:"quick,omitempty"`
	// Memory is the apps' memory at the last run (StepMemory).
	Memory *Memory `json:"memory,omitempty"`
}

// Outage is one time a check was down: from its first failing run in a row
// to the run that passed again (zero while it still fails), and what the
// check said last. A single failing run that passes the next time (a blip)
// is no outage, as it is no alert.
type Outage struct {
	From    time.Time `json:"from"`
	To      time.Time `json:"to,omitzero"`
	Problem string    `json:"problem"`
}

// WeekDays is the days "% up this week" counts; KeepDays how many Days and
// Outages keep (lane D, D3: the Overview's Apps card shows fourteen).
const (
	WeekDays = 7
	KeepDays = 14
)

// Week is each check's share of passing runs over the last WeekDays days to
// the last run, 0 to 1.
func (s State) Week() map[string]float64 {
	out := map[string]float64{}
	oldest := ""
	if !s.LastRun.IsZero() {
		oldest = s.LastRun.AddDate(0, 0, -(WeekDays - 1)).Format("2006-01-02")
	}
	for name, days := range s.Days {
		ok, all := 0, 0
		for d, c := range days {
			if d < oldest {
				continue
			}
			ok, all = ok+c[0], all+c[1]
		}
		if all > 0 {
			out[name] = float64(ok) / float64(all)
		}
	}
	return out
}

// StatePath is where the watchdog keeps its state in the homelab folder.
func StatePath(root string) string {
	return filepath.Join(root, "scripts", "logs", "watchdog-state.json")
}

// LoadState reads path; a missing file is an empty state.
func LoadState(path string) State {
	data, _ := os.ReadFile(path)
	return parseState(data)
}

func parseState(data []byte) State {
	var s State
	_ = json.Unmarshal(data, &s)
	if s.Failing == nil {
		s.Failing = map[string]time.Time{}
	}
	if s.Pending == nil {
		s.Pending = map[string]int{}
	}
	return s
}

// Forget drops a check from the state, as if it had never run: for an app
// taken out of the homelab, which is then neither missing nor failing.
func (s *State) Forget(name string) {
	delete(s.Failing, name)
	delete(s.Pending, name)
	delete(s.Quick, name)
	delete(s.Problems, name)
	delete(s.Days, name)
	delete(s.Outages, name)
}

// Save writes the state whole (Status, the app, and the menu bar read it
// at any moment), only this account's to read.
func (s State) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return lockedfile.Write(path, data, 0o600)
}

// UpdateState reads the state, lets change change it, and saves it, under
// the lock beside it: two watchdog runs at once, or one and homelab
// remove, never save over each other.
func UpdateState(path string, change func(*State)) error {
	return lockedfile.Update(path, 0o600, func(old []byte) ([]byte, bool) {
		s := parseState(old)
		change(&s)
		data, err := json.MarshalIndent(s, "", "  ")
		return data, err == nil
	})
}

// Update records results and returns what newly failed and what recovered.
// A check counts as failed on its second failing run in a row, so a single
// blip (waking from sleep, an update recreating a container) never alerts.
func (s *State) Update(results []Result, now time.Time) (failed []Result, recovered []string) {
	prev := s.LastRun
	s.LastRun, s.Checks, s.Problems, s.Names, s.Shown = now, len(results), map[string]string{}, namesOf(results), shownOf(results)
	if s.Days == nil {
		s.Days = map[string]map[string][2]int{}
	}
	if s.Outages == nil {
		s.Outages = map[string][]Outage{}
	}
	if s.Failing == nil {
		s.Failing = map[string]time.Time{}
	}
	if s.Pending == nil {
		s.Pending = map[string]int{}
	}
	day, oldest := now.Format("2006-01-02"), now.AddDate(0, 0, -(KeepDays-1)).Format("2006-01-02")
	seen := map[string]bool{}
	for _, r := range results {
		seen[r.Name] = true
		if s.Days[r.Name] == nil {
			s.Days[r.Name] = map[string][2]int{}
		}
		c := s.Days[r.Name][day]
		if r.OK() {
			c[0]++
		}
		c[1]++
		s.Days[r.Name][day] = c
		if !r.OK() {
			s.Problems[r.Name] = r.Problem()
		}
		_, was := s.Failing[r.Name]
		if n, quick := s.Quick[r.Name]; quick {
			if r.OK() || n >= 1 {
				delete(s.Quick, r.Name)
			} else {
				s.Quick[r.Name] = n + 1
			}
		}
		switch {
		case r.OK():
			delete(s.Pending, r.Name)
			delete(s.Found, r.Name)
			if was {
				delete(s.Failing, r.Name)
				recovered = append(recovered, r.Name)
			}
			s.endOutage(r.Name, now)
		case was:
			if o := s.Outages[r.Name]; len(o) > 0 && o[len(o)-1].To.IsZero() {
				o[len(o)-1].Problem = r.Problem()
			} else {
				// Down since before outages were kept: from when it was confirmed.
				s.Outages[r.Name] = append(o, Outage{From: s.Failing[r.Name], Problem: r.Problem()})
			}
		case s.Pending[r.Name] > 0:
			delete(s.Pending, r.Name)
			delete(s.Found, r.Name)
			s.Failing[r.Name] = now
			failed = append(failed, r)
			// It was down from the run before, the first that failed.
			from := prev
			if from.IsZero() || !from.Before(now) {
				from = now
			}
			s.Outages[r.Name] = append(s.Outages[r.Name], Outage{From: from, Problem: r.Problem()})
		default:
			s.Pending[r.Name]++
		}
	}
	// Days past the kept ones, and checks that no longer exist, are dropped quietly.
	for name, days := range s.Days {
		for d := range days {
			if d < oldest {
				delete(days, d)
			}
		}
		if len(days) == 0 {
			delete(s.Days, name)
		}
	}
	for name := range s.Failing {
		if !seen[name] {
			delete(s.Failing, name)
			delete(s.Quick, name)
		}
	}
	// A check no longer run ends its outage at the last run that saw it; an
	// outage that ended before the first kept day is dropped.
	start := now.AddDate(0, 0, -(KeepDays - 1))
	start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, now.Location())
	for name, list := range s.Outages {
		if !seen[name] {
			s.endOutage(name, prev)
			list = s.Outages[name]
		}
		kept := list[:0]
		for _, o := range list {
			if o.To.IsZero() || o.To.After(start) {
				kept = append(kept, o)
			}
		}
		if len(kept) == 0 {
			delete(s.Outages, name)
		} else {
			s.Outages[name] = kept
		}
	}
	for name := range s.Pending {
		if !seen[name] {
			delete(s.Pending, name)
		}
	}
	for name := range s.Found {
		if !seen[name] || s.Failing[name] != (time.Time{}) {
			delete(s.Found, name)
		}
	}
	sort.Strings(recovered)
	return failed, recovered
}

// Recheck records a run outside the schedule (Check now): a check that
// passes now recovers at once, what a failing one says is brought up to
// date, and a new failure is Found: shown at once, but never confirmed,
// counted toward confirming, or alerted about. Those stay the schedule's,
// two runs apart, so a blip still never alerts; nor does it add to the days'
// runs, so the week's share is not weighted by how often someone looked.
// recovered is as Update's.
func (s *State) Recheck(results []Result, now time.Time) (recovered []string) {
	s.Checked, s.Names, s.Shown = now, namesOf(results), shownOf(results)
	if s.Problems == nil {
		s.Problems = map[string]string{}
	}
	for _, r := range results {
		_, was := s.Failing[r.Name]
		switch {
		case r.OK():
			delete(s.Pending, r.Name)
			delete(s.Quick, r.Name)
			delete(s.Problems, r.Name)
			delete(s.Found, r.Name)
			if was {
				delete(s.Failing, r.Name)
				recovered = append(recovered, r.Name)
				s.endOutage(r.Name, now)
			}
		case !was:
			if s.Found == nil {
				s.Found = map[string]time.Time{}
			}
			if _, ok := s.Found[r.Name]; !ok {
				s.Found[r.Name] = now
			}
			s.Problems[r.Name] = r.Problem()
		case was:
			s.Problems[r.Name] = r.Problem()
			if o := s.Outages[r.Name]; len(o) > 0 && o[len(o)-1].To.IsZero() {
				o[len(o)-1].Problem = r.Problem()
			}
		}
	}
	sort.Strings(recovered)
	return recovered
}

// Glance records what the look every minute is sure of: down failed several
// looks in a row, the first at since, and back passes again. Only what it
// changes is given back, to alert about. The days' runs and LastRun stay the
// schedule's, as does acting on a failure (Quick).
func (s *State) Glance(down []Result, since map[string]time.Time, back []string, now time.Time) (failed []Result, recovered []string) {
	for _, r := range down {
		if s.Confirmed(r.Name) {
			continue
		}
		if s.Quick == nil {
			s.Quick = map[string]int{}
		}
		if s.Problems == nil {
			s.Problems = map[string]string{}
		}
		if s.Outages == nil {
			s.Outages = map[string][]Outage{}
		}
		s.Quick[r.Name] = s.Pending[r.Name]
		delete(s.Pending, r.Name)
		delete(s.Found, r.Name)
		s.Failing[r.Name], s.Problems[r.Name] = now, r.Problem()
		if r.Shown != "" {
			if s.Shown == nil {
				s.Shown = map[string]string{}
			}
			s.Shown[r.Name] = r.Shown
		}
		from := since[r.Name]
		if from.IsZero() || from.After(now) {
			from = now
		}
		s.Outages[r.Name] = append(s.Outages[r.Name], Outage{From: from, Problem: r.Problem()})
		failed = append(failed, r)
	}
	for _, name := range back {
		if !s.Confirmed(name) {
			continue
		}
		delete(s.Failing, name)
		delete(s.Quick, name)
		delete(s.Problems, name)
		s.endOutage(name, now)
		recovered = append(recovered, name)
	}
	sort.Strings(recovered)
	return failed, recovered
}

func namesOf(results []Result) []string {
	names := make([]string, 0, len(results))
	for _, r := range results {
		names = append(names, r.Name)
	}
	return names
}

func shownOf(results []Result) map[string]string {
	shown := map[string]string{}
	for _, r := range results {
		if r.Shown != "" {
			shown[r.Name] = r.Shown
		}
	}
	return shown
}

// endOutage closes name's open outage at t, if it has one.
func (s *State) endOutage(name string, t time.Time) {
	if o := s.Outages[name]; len(o) > 0 && o[len(o)-1].To.IsZero() {
		o[len(o)-1].To = t
	}
}

// Failure is a check that has failed long enough to count.
type Failure struct {
	Name    string    `json:"name"`
	Shown   string    `json:"shown,omitempty"` // Result.Shown
	Problem string    `json:"problem"`
	Since   time.Time `json:"since"`
	// Found: seen by Check now, not yet confirmed by the schedule (no alert
	// has gone to the phone about it).
	Found bool `json:"found,omitempty"`
}

// Summary is the last run as the desktop app shows it.
type Summary struct {
	LastRun time.Time `json:"lastRun"` // zero when the watchdog has not run
	// Checked is the last Check now, when it is later than LastRun.
	Checked time.Time `json:"checked,omitzero"`
	Checks  int       `json:"checks"`
	// Names are the checks that run made, in its order.
	Names   []string  `json:"names,omitempty"`
	Failing []Failure `json:"failing"` // oldest first
	// Shown is what people call what a check is about, by its name (State.Shown).
	Shown   map[string]string `json:"shown,omitempty"`
	Pending int               `json:"pending"` // failed once; checked again on the next run
	// Week is each check's share of passing runs this week, 0 to 1.
	Week map[string]float64 `json:"week"`
	// Days are each check's passing and total runs per day (local date,
	// 2006-01-02), the last KeepDays: an app's page draws a week of them as
	// its bars.
	Days map[string]map[string][2]int `json:"days,omitempty"`
	// Outages are each check's times down in the last KeepDays, oldest first.
	Outages map[string][]Outage `json:"outages,omitempty"`
	// Daily is the last KeepDays days to today, oldest first, all checks
	// together: the Overview's Apps card draws a square for each.
	Daily []Day `json:"daily"`
	// Memory is there while the apps' memory has stayed high long enough
	// to alert: Status lists the biggest apps, each with Stop.
	Memory *Memory `json:"memory,omitempty"`
	// Snoozed are the checks not alerted about for now, and until when
	// (notify.Snoozes; the desktop app fills it in).
	Snoozed map[string]time.Time `json:"snoozed,omitempty"`
}

// Day is one day of the watchdog's checks, all apps together.
type Day struct {
	Date string `json:"date"` // local, 2006-01-02
	// Failed is how many checks were down at some point that day: an outage,
	// not a blip that passed the next run (as it is no alert either).
	Failed int `json:"failed"`
	// Runs is how many checks ran that day; 0 when the watchdog didn't (the
	// machine off or asleep, or before it kept fourteen days).
	Runs int `json:"runs"`
}

// Summary lists the confirmed failures with what each said last.
func (s State) Summary() Summary { return s.SummaryAt(time.Now()) }

// SummaryAt is Summary, with its days to now's.
func (s State) SummaryAt(now time.Time) Summary {
	sum := Summary{LastRun: s.LastRun, Checks: s.Checks, Names: s.Names, Shown: s.Shown, Failing: []Failure{}, Pending: len(s.Pending), Week: s.Week(), Days: s.Days, Outages: s.Outages, Daily: s.daily(now)}
	if s.Checked.After(s.LastRun) {
		sum.Checked = s.Checked
	}
	if s.Memory != nil && s.Memory.Alerted {
		sum.Memory = s.Memory
	}
	for name, since := range s.Failing {
		sum.Failing = append(sum.Failing, Failure{Name: name, Shown: s.Shown[name], Problem: s.Problems[name], Since: since})
	}
	for name, since := range s.Found {
		if _, ok := s.Failing[name]; !ok {
			sum.Failing = append(sum.Failing, Failure{Name: name, Shown: s.Shown[name], Problem: s.Problems[name], Since: since, Found: true})
		}
	}
	sort.Slice(sum.Failing, func(i, j int) bool {
		a, b := sum.Failing[i], sum.Failing[j]
		return a.Since.Before(b.Since) || a.Since.Equal(b.Since) && a.Name < b.Name
	})
	return sum
}

// daily is the last KeepDays days to now's, oldest first.
func (s State) daily(now time.Time) []Day {
	out := make([]Day, 0, KeepDays)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for i := KeepDays - 1; i >= 0; i-- {
		start := today.AddDate(0, 0, -i)
		end := start.AddDate(0, 0, 1)
		d := Day{Date: start.Format("2006-01-02")}
		for _, days := range s.Days {
			d.Runs += days[d.Date][1]
		}
		for _, list := range s.Outages {
			for _, o := range list {
				if o.From.Before(end) && (o.To.IsZero() || !o.To.Before(start)) {
					d.Failed++
					break
				}
			}
		}
		out = append(out, d)
	}
	return out
}

// Confirmed reports whether a check has failed long enough to count.
func (s State) Confirmed(name string) bool {
	_, ok := s.Failing[name]
	return ok
}

// Settled is Confirmed by the schedule's own two runs: what a restart waits
// for.
func (s State) Settled(name string) bool {
	_, quick := s.Quick[name]
	return s.Confirmed(name) && !quick
}

// Heartbeat reports a watchdog run to an external monitor such as
// healthchecks.io: the URL when every check passed, URL/fail otherwise, with
// the failures as the body. The monitor alerts when pings stop arriving,
// which covers this machine, its runtime, or its network being down.
func Heartbeat(ctx context.Context, client *http.Client, url string, failures []string) error {
	target := strings.TrimRight(url, "/")
	if len(failures) > 0 {
		target += "/fail"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(strings.Join(failures, "\n")))
	if err != nil {
		return errors.New("heartbeat: HEARTBEAT_URL isn't an address") // the parser's error quotes it
	}
	resp, err := client.Do(req)
	if err != nil {
		// The URL is a credential: report only what went wrong.
		var ue *neturl.Error
		if errors.As(err, &ue) {
			return fmt.Errorf("heartbeat: %w", ue.Err)
		}
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("heartbeat: %s", resp.Status)
	}
	return nil
}
