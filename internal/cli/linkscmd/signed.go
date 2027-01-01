package linkscmd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Decypharr can check each link before it plays. A new install does from its start. One from before is turned to it
// here, and only once every link it has would still play: those signed long ago are signed again first, and Jellyfin,
// which keeps each address itself, has to have the new ones.
const (
	signEvery = 24 * time.Hour   // looked at again, once links are checked
	signRetry = 30 * time.Minute // while something isn't ready for it, in the first hour
	signLater = 4 * time.Hour    // and after that
	signHeld  = 24 * time.Hour   // after a link couldn't be written, or it was turned on and one didn't play
	// jellyfinUnasked is how long Jellyfin has to read what was signed again when it can't be asked.
	jellyfinUnasked = 36 * time.Hour
)

// What it waits for, as kept in the record and said by homelab mac-check.
const (
	waitDrive    = "drive"    // the library can't be read whole
	waitWrite    = "write"    // links that couldn't be written
	waitKind     = "kind"     // links that have no signature to give
	waitUnknown  = "unknown"  // links at an address that isn't known to be the homelab's
	waitJellyfin = "jellyfin" // addresses it still has from before, or its answer
	waitPlaying  = "playing"
	waitTomorrow = "tomorrow" // a link didn't play with it on
)

// upWait and upPoll are how long Decypharr has to answer after a restart, and how often it is asked.
var upWait, upPoll = 2 * time.Minute, 2 * time.Second

// signRecord is kept in data/links-signed.json: never the secret, nor a signature.
type signRecord struct {
	Mark    string    `json:"mark,omitempty"` // which one, to see it change: some of a hash of it
	Tried   time.Time `json:"tried,omitzero"`
	Checked time.Time `json:"checked,omitzero"` // every link was right
	Signed  time.Time `json:"signed,omitzero"`  // some were signed again
	Held    time.Time `json:"held,omitzero"`
	// Trying is set while it is turned on and not yet seen to work: cut off there, it is looked at next time.
	Trying bool `json:"trying,omitempty"`

	Since time.Time `json:"since,omitzero"` // getting ready since
	Wait  string    `json:"wait,omitempty"` // for what, and how many are left
	Left  int       `json:"left,omitempty"`
	Told  int       `json:"told,omitempty"` // of so many that keep it off the household was told
}

// keptOff is why some links keep the check off, and for how long to come, in words; "" when none do.
func (r signRecord) keptOff() string {
	links, open, are := strconv.Itoa(r.Left)+" links", "open", "are"
	if r.Left == 1 {
		links, open, are = "1 link", "opens", "is"
	}
	switch r.Wait {
	case waitUnknown:
		return links + " " + open + " at an address the homelab doesn't know."
	case waitKind:
		return links + " " + are + " of an old kind that can't be checked."
	}
	return ""
}

func signPath(root string) string { return filepath.Join(root, "data", "links-signed.json") }

func loadSigned(root string) (r signRecord) {
	if b, err := lockedfile.Read(signPath(root)); err == nil {
		_ = json.Unmarshal(b, &r) // unreadable: looked at anew
	}
	return r
}

func (r signRecord) save(root string) error {
	data, _ := json.Marshal(r)
	return errors.Join(os.MkdirAll(filepath.Join(root, "data"), 0o755), lockedfile.Write(signPath(root), append(data, '\n'), 0o600))
}

// signAgain has the next round look at every link's signature.
func signAgain(root string) {
	if r := loadSigned(root); !r.Checked.IsZero() {
		r.Checked = time.Time{}
		_ = r.save(root) // else it is looked at within the day
	}
}

func (r signRecord) due(set decypharrconf.Links, now time.Time) bool {
	past := func(at time.Time, d time.Duration) bool { gap := now.Sub(at); return gap < 0 || gap >= d }
	switch {
	case r.Mark != "" && r.Mark != secretMark(set.Secret):
		return true
	case set.Checked && !r.Checked.IsZero():
		return past(r.Checked, signEvery)
	case !set.Checked && !past(r.Held, signHeld):
		return false
	case r.Wait == waitWrite:
		return past(r.Tried, signHeld)
	case r.Wait != waitPlaying && !r.Since.IsZero() && past(r.Since, time.Hour):
		return past(r.Tried, signLater)
	}
	return past(r.Tried, signRetry)
}

func secretMark(secret string) string {
	sum := sha256.Sum256([]byte("homelab links " + secret))
	return hex.EncodeToString(sum[:8])
}

// signer is what signing needs of the homelab, so that a test stands in for it.
type signer struct {
	root, conf, base string // the homelab; Decypharr's /app folder, and its address here
	household        string // where the household's players are to reach it
	own              links.Own
	expect           int // how many links the last check found
	read             func(ctx context.Context) ([]byte, error)
	write            func(ctx context.Context, some []links.Resign) error
	tell             func(ctx context.Context, paths []string) error
	// jellyfin is how many addresses Jellyfin still has signed with an old secret; known is false when it can't be asked.
	jellyfin func(ctx context.Context, secret string) (old int, known bool, err error)
	calm     func(ctx context.Context) bool // nothing plays that a restart would stop
	stopped  func(ctx context.Context, do func() error) error
}

// signed is what a round did.
type signed struct {
	Again int  // links signed again
	On    bool // links are checked from now on
	Back  bool // they were, a link didn't play, and it was turned back
	// KeptOff is why some links keep it off, a day on: said once, and again only when they are more.
	KeptOff string
}

func (s signer) round(ctx context.Context, now time.Time) (did signed, err error) {
	set, err := decypharrconf.ReadLinks(s.conf)
	rec := loadSigned(s.root)
	if err != nil || set.Secret == "" || !rec.due(set, now) {
		return did, nil // not there yet, or not now: tried again
	}
	rec.Tried, rec.Checked = now, time.Time{}
	if mark := secretMark(set.Secret); rec.Since.IsZero() || rec.Mark != mark {
		rec.Since, rec.Mark = now, mark
	}
	if rec.Wait == waitPlaying && !s.calm(ctx) {
		return did, rec.save(s.root) // the library needn't be read to know
	}
	if err := rec.save(s.root); err != nil {
		return did, err // not kept, it would be done every minute
	}
	wait := func(why string, left int, err error) (signed, error) {
		rec.Wait, rec.Left = why, left
		if off := rec.keptOff(); off != "" && left > rec.Told && now.Sub(rec.Since) >= 24*time.Hour {
			rec.Told, did.KeptOff = left, off
		}
		return did, errors.Join(err, rec.save(s.root))
	}
	look := func() (links.SignedLibrary, error) {
		out, err := s.read(ctx)
		return links.ParseSigned(out, set.Secret, s.ours(), s.own), err
	}
	l, err := look()
	if err != nil || l.Links < s.expect-s.expect/10 {
		return wait(waitDrive, 0, err) // away, or a part of it
	}
	if before := l.Old; len(before) > 0 {
		rec.Signed, rec.Since = now, now
		if err := rec.save(s.root); err != nil {
			return did, err
		}
		werr := s.write(ctx, before)
		if l, err = look(); err != nil {
			return wait(waitDrive, 0, errors.Join(werr, err))
		}
		left := map[string]bool{}
		for _, o := range l.Old {
			left[o.Path] = true
		}
		var done []string
		for _, o := range before {
			if !left[o.Path] {
				done = append(done, o.Path)
			}
		}
		did.Again = len(done)
		if len(done) > 0 {
			err = s.tell(ctx, done) // its own scan finds them too
		}
		if len(l.Old) > 0 {
			return wait(waitWrite, len(l.Old), errors.Join(werr, err))
		}
		if err != nil {
			return wait(waitJellyfin, 0, err)
		}
	}
	finish := func() error {
		rec.Checked, rec.Trying, rec.Since, rec.Wait, rec.Left, rec.Told = now, false, time.Time{}, "", 0, 0
		return rec.save(s.root)
	}
	if set.Checked {
		if rec.Trying && !s.proven(ctx, l.Some, nil) {
			return s.back(ctx, rec, now, did)
		}
		return did, finish()
	}
	if l.Unsignable > 0 {
		return wait(waitKind, l.Unsignable, nil)
	}
	if l.Others > 0 { // the homelab's all the same, perhaps, from long ago: with the check on it would stop playing
		return wait(waitUnknown, l.Others, nil)
	}
	old, known, err := s.jellyfin(ctx, set.Secret)
	if err != nil || old > 0 || !known && now.Sub(rec.Signed) < jellyfinUnasked {
		return wait(waitJellyfin, old, err)
	}
	if !s.calm(ctx) {
		return wait(waitPlaying, 0, nil)
	}
	before := s.answers(ctx, l.Some)
	rec.Trying, rec.Wait, rec.Left = true, "", 0
	if err := rec.save(s.root); err != nil {
		return did, err
	}
	err = s.stopped(ctx, func() error { return decypharrconf.CheckLinks(s.conf, true) })
	if err != nil || !s.proven(ctx, l.Some, before) {
		did, berr := s.back(ctx, rec, now, did)
		return did, errors.Join(err, berr)
	}
	did.On = true
	return did, finish()
}

// back turns it off again, whatever ended the try: links play as before.
func (s signer) back(ctx context.Context, rec signRecord, now time.Time, did signed) (signed, error) {
	did.Back = true
	if err := s.stopped(context.WithoutCancel(ctx), func() error { return decypharrconf.CheckLinks(s.conf, false) }); err != nil {
		return did, err // still being tried: looked at again
	}
	rec.Held, rec.Trying, rec.Since, rec.Wait, rec.Left = now, false, time.Time{}, waitTomorrow, 0
	return did, rec.save(s.root)
}

// status is what Decypharr answers for one address, by its number alone; 0 when it doesn't.
func (s signer) status(ctx context.Context, address string) int {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, address, nil)
	if err != nil {
		return 0
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req) // #nosec G704 -- this homelab's own Decypharr
	if err != nil {
		return 0
	}
	resp.Body.Close()
	return resp.StatusCode
}

// here is a link's address at Decypharr as this computer reaches it.
func (s signer) here(address string) string {
	u, err := url.Parse(address)
	b, berr := url.Parse(s.base)
	if err != nil || berr != nil {
		return ""
	}
	u.Scheme, u.Host, u.User = b.Scheme, b.Host, nil
	return u.String()
}

func (s signer) answers(ctx context.Context, some []string) []int {
	var out []int
	for _, a := range some {
		out = append(out, s.status(ctx, s.here(a)))
	}
	return out
}

// nobody is a release that doesn't exist: an address of it is refused for its signature, or, rightly signed, not found.
var nobody = "/stream/" + strings.Repeat("0", 40) + "/" + strings.Repeat("0", 16) + "/x.mkv"

// proven is whether links are checked now, and play as before.
func (s signer) proven(ctx context.Context, some []string, before []int) bool {
	set, err := decypharrconf.ReadLinks(s.conf)
	if err != nil {
		return false
	}
	base := strings.TrimRight(s.base, "/")
	for end := time.Now().Add(upWait); ; {
		if got := s.status(ctx, base+nobody); got != 0 && got < http.StatusInternalServerError {
			if got != http.StatusUnauthorized {
				return false
			}
			break
		}
		if time.Now().After(end) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(upPoll):
		}
	}
	if got := s.status(ctx, base+"/webdav/"); got == 0 || got/100 == 2 {
		return false
	}
	if right, _ := links.Sign(base+nobody, set.Secret); s.status(ctx, right) != http.StatusNotFound {
		return false
	}
	for i, got := range s.answers(ctx, some) {
		if got == 0 || got == http.StatusUnauthorized || i < len(before) && before[i] == http.StatusOK && got != http.StatusOK {
			return false
		}
	}
	return true
}

// signer is this homelab's, with its own Decypharr a.
func (h *Cmd) signer(a wiring.App, env map[string]string, now time.Time) signer {
	j := jellyfin{port: env["JELLYFIN_PORT"], key: strings.TrimSpace(env["JELLYFIN_API_KEY"])}
	own := h.ownLinks(env)
	return signer{
		own: own, root: h.Root, conf: a.ConfigDir, base: a.URL, household: a.Household, read: h.readLibrary, write: h.resign,
		tell: func(ctx context.Context, paths []string) error { return h.tellResigned(ctx, j, paths) },
		jellyfin: func(ctx context.Context, secret string) (int, bool, error) {
			if j.key == "" {
				return 0, false, nil
			}
			n, err := j.oldLinks(ctx, secret, own)
			return n, true, err
		},
		calm: func(ctx context.Context) bool {
			playing, known := h.playing(ctx, env)
			return !playing && (known || now.Local().Hour() == links.CheckHour)
		},
		stopped: func(ctx context.Context, do func() error) error {
			client, err := h.Docker(ctx)
			if err != nil {
				return err
			}
			containers, err := client.Containers(ctx)
			if err != nil {
				return err
			}
			c, up := cli.RunningContainer(detect.Analyze(h.Catalog, containers), "decypharr")
			if !up {
				return errors.New("Decypharr isn't running")
			}
			return client.WhileStopped(ctx, c.Name, do)
		},
	}
}

// signLinks is one round for this homelab.
func (h *Cmd) signLinks(ctx context.Context, w *wiring.Wirer, now time.Time) error {
	a, ok := w.Apps["decypharr"]
	if !ok || a.ConfigDir == "" || h.JobRunning() {
		return nil
	}
	s := h.signer(a, h.EnvMap(), now)
	s.expect = 1 // none at all, before any check: the drive may be away
	if last := links.LoadReport(links.CheckPath(h.Root)); last != nil {
		s.expect = last.Links
	}
	went, merr := s.follow(ctx, now)
	if went.Now > 0 {
		did := fmt.Sprintf("%d links open at the new address", went.Now)
		if went.Others > 0 {
			did += fmt.Sprintf("; %d at others' stay", went.Others)
		}
		h.Record("settings", "decypharr", history.ThisComputer, did)
	}
	if went.Late != "" {
		h.Alert(ctx, cli.DigestTopic, notify.Message{Kind: notify.KindLibrary, Title: "Homelab: links open at the old address", Body: lateWhy(went.Late), Priority: 4, Tags: []string{"link"}})
	}
	if merr != nil {
		h.warn("Links' address: %v", merr) // their signatures are still looked at
	}
	did, err := s.round(ctx, now)
	switch {
	case did.On:
		h.Record("settings", "decypharr", history.ThisComputer, "Decypharr's links are checked before they play")
	case did.Back:
		h.Alert(ctx, cli.DigestTopic, notify.Message{Kind: notify.KindLibrary, Title: "Homelab: link check turned back", Body: "A link didn't play with it on. It's tried again tomorrow.", Priority: 3, Tags: []string{"link"}})
	}
	if did.KeptOff != "" {
		h.Alert(ctx, cli.DigestTopic, notify.Message{Kind: notify.KindLibrary, Title: "Homelab: link protection is off", Body: did.KeptOff + " They play as before, and nothing needs doing.", Priority: 2, Tags: []string{"link"}})
	}
	if err != nil {
		return fmt.Errorf("Links: %w", err)
	}
	if err := h.moveLinks(ctx, w, now); err != nil {
		return fmt.Errorf("Moving links: %w", err)
	}
	return nil
}

// resign writes them again from inside Sonarr and Radarr, which may write in their own libraries; they are started
// when they rest.
func (h *Cmd) resign(ctx context.Context, some []links.Resign) error {
	(&mediacmd.Cmd{Homelab: h.Homelab}).UseArr(ctx, func(s string) { h.warn("%s", s) })
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.Catalog, containers)
	for _, app := range []string{"sonarr", "radarr"} {
		var its []links.Resign
		for _, r := range some {
			if strings.HasPrefix(r.Path, libraryFolder[app]+"/") {
				its = append(its, r)
			}
		}
		if len(its) == 0 {
			continue
		}
		c, up := cli.RunningContainer(report, app)
		if !up {
			err = errors.Join(err, fmt.Errorf("%s isn't running", h.AppName(app)))
			continue
		}
		// Only its count is said: an error could name a link.
		if out, werr := client.ExecStdin(ctx, strings.NewReader(links.ResignInput(its)), c.Name, "sh", "-c", links.ResignScript, "sh", libraryFolder[app]); werr != nil {
			err = errors.Join(err, fmt.Errorf("%s couldn't write them", h.AppName(app)))
		} else if n, _ := strconv.Atoi(strings.TrimSpace(string(out))); n > 0 {
			err = errors.Join(err, fmt.Errorf("%s couldn't write %d of %d", h.AppName(app), n, len(its)))
		}
	}
	return err
}

// tellResigned has Jellyfin read those links again.
func (h *Cmd) tellResigned(ctx context.Context, j jellyfin, paths []string) error {
	if j.key == "" {
		return nil
	}
	here, err := h.onThisComputer(ctx)
	if err != nil {
		return err
	}
	type update struct{ Path, UpdateType string }
	var updates []update
	told := map[string]bool{}
	for _, p := range paths {
		app := "radarr"
		if strings.HasPrefix(p, libraryFolder["sonarr"]+"/") {
			app = "sonarr"
		}
		if at := here(app, path.Dir(p)); at != "" && !told[at] {
			told[at] = true
			updates = append(updates, update{at, "Modified"})
		}
	}
	if len(updates) == 0 {
		return nil
	}
	return j.call(ctx, http.MethodPost, "/Library/Media/Updated", map[string]any{"Updates": updates}, nil)
}

// jellyfinPage is how many titles Jellyfin is asked for at a time.
const jellyfinPage = 200

// oldLinks is how many of the addresses Jellyfin plays from Decypharr aren't signed with this secret.
func (j jellyfin) oldLinks(ctx context.Context, secret string, own links.Own) (int, error) {
	old := 0
	for at := 0; ; at += jellyfinPage {
		var page struct {
			Items []struct {
				MediaSources []struct{ Path string }
			}
		}
		if err := j.call(ctx, http.MethodGet, fmt.Sprintf("/Items?Recursive=true&IncludeItemTypes=Movie,Episode&Fields=MediaSources&SortBy=SortName&EnableImages=false&StartIndex=%d&Limit=%d", at, jellyfinPage), nil, &page); err != nil {
			return 0, err
		}
		for _, it := range page.Items {
			for _, m := range it.MediaSources {
				if _, how := links.Sign(m.Path, secret); !own.Has(m.Path) && (how == links.Old || how == links.Unsignable) {
					old++
				}
			}
		}
		if len(page.Items) < jellyfinPage {
			return old, nil
		}
	}
}
