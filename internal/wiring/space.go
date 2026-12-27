package wiring

// Free up space: TV on the drive becomes TorBox links, for the shows the
// owner ticked and no others (the owner, Dec 26). It goes through links
// best's own rounds: a season at a time, the best TorBox has ready and at
// least as good as the file, and Sonarr files it in the file's place only
// once it opens and is as long as the episode. Sonarr moves the old file to
// its recycle bin; with none set, nothing is swapped at all.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/bestlinks"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

const (
	driveEvery    = time.Hour             // between two looks at what TV on the drive takes
	spaceAgain    = time.Hour             // before a season whose look failed is looked for again
	spaceSoon     = 5 * time.Minute       // before a show with some on their way is read again
	spaceSwaps    = 8 * 24 * time.Hour    // a swap for a file on the drive is kept as long as a grab can still arrive
	spaceKept     = 30 * 24 * time.Hour   // what found no copy isn't offered again for this long
	spaceBin      = "/downloads/recycled" // the bin made when Sonarr has none: not recycle, which other apps may use, and one the inbox leaves alone
	worthAShow    = 50 << 20              // on the drive, below which a show is all links
	noBinReason   = "no-bin"
	noDriveReason = "no-drive"
	offReason     = "off"
)

// SpaceShow is a show with episodes on the drive that could be links.
type SpaceShow struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Episodes int    `json:"episodes"`
	Size     int64  `json:"size"`
}

// SpaceTask is a show being freed: what it had, and what is still there.
type SpaceTask struct {
	SpaceShow
	Left     int       `json:"left"`
	LeftSize int64     `json:"leftSize"`
	Done     bool      `json:"done,omitempty"` // nothing more to swap: what's left stays
	Next     time.Time `json:"next,omitzero"`
}

// Space is one press of Free up space.
type Space struct {
	At      time.Time   `json:"at"`
	Shows   []SpaceTask `json:"shows"`
	Ended   time.Time   `json:"ended,omitzero"`
	Stopped bool        `json:"stopped,omitempty"`
	Why     string      `json:"why,omitempty"` // what holds it: no-bin
}

// Running is whether it still has shows to go through.
func (s *Space) Running() bool { return s != nil && s.Ended.IsZero() }

// SpaceBin is Sonarr's recycle bin, where the swapped files wait.
type SpaceBin struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Days int    `json:"days"` // after which Sonarr empties it by itself; 0 is never
	// Shared is the app whose own recycle bin it is too, and Unasked one that
	// couldn't say: either way it isn't emptied from here.
	Shared  string `json:"shared,omitempty"`
	Unasked string `json:"unasked,omitempty"`
}

// SpaceStatus is how it stands, for the app's TV page (a versioned
// contract: add fields only).
type SpaceStatus struct {
	// Shows are those that could be freed, the biggest first, and Size all of theirs.
	Shows []SpaceShow `json:"shows"`
	Size  int64       `json:"size"`
	// Running, and the episodes it began with, those gone through, those that are links now, and what that took off the shows.
	Running  bool      `json:"running"`
	Episodes int       `json:"episodes"`
	Swapped  int       `json:"swapped"`
	Freed    int64     `json:"freed"`
	Stay     int       `json:"stay"` // of those gone through, the ones that stay on the drive
	Ended    time.Time `json:"ended,omitzero"`
	Stopped  bool      `json:"stopped,omitempty"`
	Why      string    `json:"why,omitempty"` // what holds it: no-bin, off
	Bin      *SpaceBin `json:"bin,omitempty"`
}

// spaceAsk is what was asked for since the last round: the record is a
// round's to write, so an ask has a file of its own (as AskAgain's).
type spaceAsk struct {
	Shows   []int `json:"shows,omitempty"`
	Stop    bool  `json:"stop,omitempty"`
	Emptied bool  `json:"emptied,omitempty"`
}

func spacePath(best string) string { return filepath.Join(filepath.Dir(best), "links-space.json") }

func readSpaceAsk(best string) (a spaceAsk) {
	if data, err := lockedfile.Read(spacePath(best)); err == nil {
		_ = json.Unmarshal(data, &a)
	}
	return a
}

func writeSpaceAsk(best string, a spaceAsk) error {
	if err := os.MkdirAll(filepath.Dir(best), 0o755); err != nil {
		return err
	}
	data, _ := json.Marshal(a)
	return lockedfile.Write(spacePath(best), data, 0o600)
}

// AskSpace has the next round begin to free these shows.
func AskSpace(best string, shows []int) error {
	b := LoadBest(best)
	b.space(readSpaceAsk(best), time.Now())
	if b.Space.Running() {
		return errors.New("it's already freeing space")
	}
	for _, id := range shows {
		if !slices.ContainsFunc(b.offered(time.Now()), func(s SpaceShow) bool { return s.ID == id }) {
			return fmt.Errorf("no show %d with episodes on the drive to swap", id)
		}
	}
	if len(shows) == 0 {
		return errors.New("choose a show first")
	}
	return writeSpaceAsk(best, spaceAsk{Shows: shows})
}

// StopSpace has it stop: what is already swapped stays a link.
func StopSpace(best string) error { return writeSpaceAsk(best, spaceAsk{Stop: true}) }

// SpaceEmptied notes that the recycle bin was emptied.
func SpaceEmptied(best string) error { return writeSpaceAsk(best, spaceAsk{Emptied: true}) }

// TakeSpace does what was asked since the last round, once, and is whether
// anything was.
func (b *Best) TakeSpace(best string, now time.Time) bool {
	if _, err := os.Stat(spacePath(best)); err != nil {
		return false
	}
	a := readSpaceAsk(best)
	if os.Remove(spacePath(best)) != nil {
		return false
	}
	b.space(a, now)
	return true
}

// SeeSpace is TakeSpace for a look at how it stands: the ask stays for the round.
func (b *Best) SeeSpace(best string, now time.Time) { b.space(readSpaceAsk(best), now) }

func (b *Best) space(a spaceAsk, now time.Time) {
	switch {
	case a.Emptied:
		b.DriveAt = time.Time{}
		if b.Bin != nil {
			bin := *b.Bin
			bin.Size, b.Bin = 0, &bin
		}
	case a.Stop && b.Space.Running():
		s := *b.Space
		s.Ended, s.Stopped, b.Space = now, true, &s
		for h, w := range b.Swaps { // one on its way fills nothing now
			if w.Drive && !w.Said {
				w.IDs = nil
				b.Swaps[h] = w
			}
		}
	case len(a.Shows) > 0 && !b.Space.Running():
		s := &Space{At: now}
		for _, x := range b.Drive {
			if slices.Contains(a.Shows, x.ID) {
				s.Shows = append(s.Shows, SpaceTask{SpaceShow: x, Left: x.Episodes, LeftSize: x.Size})
			}
		}
		if len(s.Shows) > 0 {
			b.Space = s
		}
	}
}

// offered is the shows that could be freed: not those just gone through
// that found no copy for what's left.
func (b Best) offered(now time.Time) []SpaceShow {
	out := []SpaceShow{}
	for _, x := range b.Drive {
		tried := b.Space != nil && !b.Space.Stopped && now.Sub(b.Space.At) < spaceKept && slices.ContainsFunc(b.Space.Shows, func(t SpaceTask) bool {
			return t.ID == x.ID && t.Done && x.Episodes <= t.Left
		})
		if !tried {
			out = append(out, x)
		}
	}
	return out
}

// SpaceStatus is it all from the record; nil before the drive was read.
func (b Best) SpaceStatus(now time.Time) *SpaceStatus {
	if b.DriveAt.IsZero() && b.Space == nil && b.Bin == nil {
		return nil
	}
	st := &SpaceStatus{Shows: b.offered(now), Bin: b.Bin}
	for _, x := range st.Shows {
		st.Size += x.Size
	}
	if s := b.Space; s != nil {
		st.Running, st.Ended, st.Stopped = s.Running(), s.Ended, s.Stopped
		for _, t := range s.Shows {
			st.Episodes += t.Episodes
			st.Swapped += max(0, t.Episodes-t.Left)
			st.Freed += max(0, t.Size-t.LeftSize)
			if t.Done {
				st.Stay += t.Left
			}
		}
		if st.Running {
			if st.Why = s.Why; !b.On {
				st.Why = offReason
			}
		}
	}
	return st
}

// DiskLook is what only the drive itself says: the TV files that are there
// now, each with how many names it has (one also in downloads, still
// seeding, frees nothing when it goes), and what the recycle bin holds.
type DiskLook struct {
	Files map[string]int
	Bin   int64
}

// ReadDiskScript lists them, for ParseDisk: "f <names> <path>" a file and
// "b <KB>" for the recycle bin, $2 when given, of the TV folder $1.
const ReadDiskScript = `find "$1" -type f ! -name '._*' ! -name '*.strm' -size +1024k -exec stat -c 'f %h %n' {} + || exit 1
[ -z "$2" ] || [ ! -d "$2" ] || du -sk "$2" | awk '{print "b " $1}'`

// ParseDisk reads its output.
func ParseDisk(out []byte) DiskLook {
	look := DiskLook{Files: map[string]int{}}
	for _, line := range strings.Split(string(out), "\n") {
		what, rest, _ := strings.Cut(line, " ")
		switch what {
		case "b":
			kb, _ := strconv.ParseInt(rest, 10, 64)
			look.Bin = kb << 10
		case "f":
			names, p, ok := strings.Cut(rest, " ")
			if n, err := strconv.Atoi(names); ok && err == nil {
				look.Files[onDrive(p)] += n
			}
		}
	}
	return look
}

// alone is whether a file is on the drive, under that name alone.
func (d DiskLook) alone(p string) bool { return d.Files[onDrive(p)] == 1 }

// onDrive is a path as Sonarr and the drive can both be asked for it: a
// Mac's drive spells é in two letters, Sonarr in one. Two files that come to
// the same are neither alone.
func onDrive(p string) string {
	return strings.Map(func(r rune) rune {
		if r > '~' {
			return -1
		}
		return r
	}, accents.Replace(strings.ToLower(p)))
}

// swappable is whether an episode's file is a video on the drive that may
// become a link, and the grade a link has to be above. One of a quality that
// can't be told, or above what this homelab takes, stays; so does all of it
// while the drive is away, whatever Sonarr says it has.
func (f libraryFile) swappable(top int, look DiskLook) (int, bool) {
	if f.Path == "" || isLink(f.Path) || !look.alone(f.Path) {
		return 0, false
	}
	switch res := f.Quality.Resolution; {
	case res <= 0 || res > top:
		return 0, false
	case res < 720: // any link is better
		return 0, true
	}
	g := f.Quality.Grade(top)
	return g - 1, g > 0
}

// recycleBin is Sonarr's own setting. With set, one of its own is made when
// there's none, as a file swapped without one is gone for good, and when
// another app shares it, as it couldn't be emptied from here.
func (w *Wirer) recycleBin(ctx context.Context, key string, set bool) (SpaceBin, error) {
	var cfg resource
	if err := w.call(ctx, "sonarr", key, http.MethodGet, "config/mediamanagement", nil, &cfg); err != nil {
		return SpaceBin{}, err
	}
	at, _ := cfg["recycleBin"].(string)
	days, _ := cfg["recycleBinCleanupDays"].(float64)
	now := SpaceBin{Path: at, Days: int(days)}
	if !set || w.MakeFolder == nil || cfg["id"] == nil || at == spaceBin {
		return now, nil
	}
	if at != "" {
		if w.whoseBin(ctx, &now); now.Shared == "" {
			return now, nil
		}
	}
	if err := w.MakeFolder(ctx, spaceBin); err != nil {
		return SpaceBin{}, err
	}
	if at == "" {
		days = 0 // the owner empties it
	}
	cfg["recycleBin"], cfg["recycleBinCleanupDays"] = spaceBin, days
	if err := w.call(ctx, "sonarr", key, http.MethodPut, "config/mediamanagement/"+fmt.Sprint(cfg["id"]), cfg, nil); err != nil {
		return SpaceBin{}, err
	}
	return SpaceBin{Path: spaceBin, Days: int(days)}, nil
}

var binName = regexp.MustCompile(`(?i)recycl|trash`)

// OwnBin is whether a recycle bin is a folder of its own in downloads: only
// such a one is ever emptied, never the library or all of downloads.
func OwnBin(p string) bool {
	return path.Clean(p) == p && len(p) > len("/downloads/") && p[:len("/downloads/")] == "/downloads/" && binName.MatchString(path.Base(p))
}

// RecycleBin is Sonarr's recycle bin as it says now, and whose else it is.
func (w *Wirer) RecycleBin(ctx context.Context) (SpaceBin, error) {
	key, err := w.ready(ctx, "sonarr")
	if err != nil {
		return SpaceBin{}, err
	}
	bin, err := w.recycleBin(ctx, key, false)
	if err == nil && bin.Path != "" {
		w.whoseBin(ctx, &bin)
	}
	return bin, err
}

// binApps are the other apps that keep what they replace in a recycle bin.
// Their names are said here, as one that isn't running has none in Apps.
var binApps = []struct{ id, name string }{{"radarr", "Radarr"}, {"lidarr", "Lidarr"}, {"chaptarrng", "ChaptarrNG"}}

// whoseBin asks each of them for its own: films or songs in the same folder,
// or in one inside the other, aren't Sonarr's to delete. An app that is here
// and doesn't answer may have its files there.
func (w *Wirer) whoseBin(ctx context.Context, bin *SpaceBin) {
	place := w.Place
	if place == nil {
		place = func(_ context.Context, id, p string) (string, bool) { return p, w.has(id) }
	}
	mine, _ := place(ctx, "sonarr", bin.Path)
	for _, app := range binApps {
		id := app.id
		if _, here := place(ctx, id, ""); !here {
			continue
		}
		var cfg struct {
			Bin *string `json:"recycleBin"`
		}
		if !w.has(id) {
			bin.Unasked = app.name
			continue
		}
		key, err := w.ready(ctx, id)
		if err == nil {
			err = w.call(ctx, id, key, http.MethodGet, "config/mediamanagement", nil, &cfg)
		}
		if err != nil || cfg.Bin == nil {
			bin.Unasked = app.name
			continue
		}
		if *cfg.Bin == "" {
			continue
		}
		if its, _ := place(ctx, id, *cfg.Bin); within(mine, its) || within(its, mine) {
			bin.Shared = app.name
			return
		}
	}
}

// within is whether a folder is another or inside it, on a drive that may
// not tell capitals apart.
func within(p, dir string) bool {
	clean := func(s string) string {
		return strings.TrimRight(path.Clean(strings.ToLower(strings.ReplaceAll(s, `\`, "/"))), "/") + "/"
	}
	return strings.HasPrefix(clean(p), clean(dir))
}

// ReadDrive keeps, once an hour, which shows have episodes on the drive that
// could be links, and what the recycle bin holds.
func (w *Wirer) ReadDrive(ctx context.Context, b *Best, top int, now time.Time) error {
	if !b.On || !w.has("sonarr") || w.Disk == nil || now.Sub(b.DriveAt) < driveEvery {
		return nil
	}
	key, err := w.ready(ctx, "sonarr")
	if err != nil {
		return err
	}
	bin, err := w.RecycleBin(ctx)
	if err != nil {
		return err
	}
	look, err := w.Disk(ctx, bin.Path)
	if err != nil {
		return err
	}
	var shows []struct {
		ID         int    `json:"id"`
		Title      string `json:"title"`
		Statistics struct {
			Size int64 `json:"sizeOnDisk"`
		} `json:"statistics"`
	}
	if err := w.call(ctx, "sonarr", key, http.MethodGet, "series", nil, &shows); err != nil {
		return err
	}
	drive := []SpaceShow{}
	for _, s := range shows {
		if s.Statistics.Size < worthAShow {
			continue
		}
		files, episodes, err := w.season(ctx, key, s.ID)
		if err != nil {
			return err
		}
		x := SpaceShow{ID: s.ID, Name: s.Title}
		counted := map[int]bool{}
		for _, e := range episodes {
			f := files[e.FileID]
			if _, ok := f.swappable(top, look); !ok {
				continue
			}
			if x.Episodes++; !counted[f.ID] {
				counted[f.ID] = true
				x.Size += f.Size
			}
		}
		if x.Episodes > 0 {
			drive = append(drive, x)
		}
	}
	sort.SliceStable(drive, func(i, j int) bool { return drive[i].Size > drive[j].Size })
	b.Drive, b.DriveAt, b.Bin = drive, now, nil
	if bin.Path != "" {
		bin.Size = look.Bin
		b.Bin = &bin
	}
	return nil
}

// dueSpace is the next season to free; nil with none now. It keeps, for each
// show it reads, what is still on the drive.
func (w *Wirer) dueSpace(ctx context.Context, b *Best, top int, now time.Time) (*wanted, error) {
	j := b.Space
	if !j.Running() || !w.has("sonarr") || w.Disk == nil {
		return nil, nil
	}
	key, err := w.ready(ctx, "sonarr")
	if err != nil {
		return nil, err
	}
	bin, err := w.recycleBin(ctx, key, true)
	if err != nil || bin.Path == "" { // the rest of the round doesn't need it
		j.Why = noBinReason
		return nil, ctx.Err()
	}
	j.Why = ""
	look, err := w.Disk(ctx, "")
	if err != nil { // away, or back under a container that still holds the old one
		j.Why = noDriveReason
		return nil, ctx.Err()
	}
	read, open := 0, false
	for i := range j.Shows {
		s := &j.Shows[i]
		if s.Done {
			continue
		}
		open = true
		if now.Before(s.Next) {
			continue
		}
		if read++; read > showsAtOnce {
			break
		}
		files, episodes, err := w.season(ctx, key, s.ID)
		if gone := new(statusError); errors.As(err, &gone) && gone.code == http.StatusNotFound {
			s.Done, s.Left, s.LeftSize = true, 0, 0 // no longer in Sonarr
			continue
		} else if err != nil {
			return nil, err
		}
		if len(look.Files) == 0 && holdsVideos(files) { // the drive is away, not all of it swapped
			j.Why = noDriveReason
			return nil, nil
		}
		s.Left, s.LeftSize = 0, 0
		coming, counted, due := false, map[int]bool{}, map[int]*wanted{}
		for _, e := range episodes {
			f := files[e.FileID]
			above, ok := f.swappable(top, look)
			if !ok {
				continue
			}
			if s.Left++; !counted[f.ID] {
				counted[f.ID] = true
				s.LeftSize += f.Size
			}
			k := fmt.Sprintf("space-%d-%d", s.ID, e.Season)
			how, bad := b.Looked[k].space(e.ID, j.At, now)
			if how == spaceComing {
				coming = true
			}
			if how != spaceDue {
				continue
			}
			if bad != "" && w.came(bad) {
				b.Bad[bad] = now // it opened no video, or a short one: another is taken instead
			}
			if due[e.Season] == nil {
				due[e.Season] = &wanted{app: "sonarr", key: k, name: s.Name, better: true, drive: true, id: s.ID, season: e.Season, ids: map[int]int{}}
			}
			due[e.Season].ids[e.ID] = above
			due[e.Season].missed = due[e.Season].missed || bad != ""
		}
		var first *wanted
		for _, t := range due {
			if first == nil || t.season < first.season {
				first = t
			}
		}
		switch {
		case first != nil:
			return first, nil
		case coming:
			s.Next = now.Add(spaceSoon)
		default:
			s.Done = true
		}
	}
	if !open || !slices.ContainsFunc(j.Shows, func(s SpaceTask) bool { return !s.Done }) {
		j.Ended, b.DriveAt = now, time.Time{}
	}
	return nil, nil
}

// holdsVideos is whether Sonarr lists files here that aren't links.
func holdsVideos(files map[int]libraryFile) bool {
	for _, f := range files {
		if f.Path != "" && !isLink(f.Path) {
			return true
		}
	}
	return false
}

type spaceState int

const (
	spaceDue    spaceState = iota // to be looked for now
	spaceComing                   // sent, or to be looked for again soon
	spaceStays                    // no copy, or none that plays: it stays on the drive
)

// space is what a season's last look says of an episode still on the drive,
// and the release that was sent for it and didn't replace it.
func (l Look) space(id int, began, now time.Time) (spaceState, string) {
	since := now.Sub(l.At)
	switch {
	case l.At.Before(began):
		return spaceDue, ""
	case l.Failed && !l.Sent:
		if since < spaceAgain {
			return spaceComing, ""
		}
		return spaceDue, ""
	case !l.Sent:
		return spaceStays, ""
	}
	for _, p := range l.Picks {
		if !slices.Contains(p.IDs, id) {
			continue
		}
		switch {
		case since < arriveIn:
			return spaceComing, ""
		case l.Misses+1 >= missesMax:
			return spaceStays, ""
		}
		return spaceDue, p.Hash
	}
	if l.Failed { // the look ended before it got to this one
		if since < arriveIn {
			return spaceComing, ""
		}
		return spaceDue, ""
	}
	return spaceStays, ""
}

// mayReplace is whether a release sent for a file on the drive may still take
// its place: the file could have changed since, or the drive gone.
func (s Swap) mayReplace(f libraryFile, top int, look DiskLook) bool {
	var q bestlinks.Quality
	if !s.Drive || json.Unmarshal(s.Quality, &q) != nil {
		return false
	}
	above, ok := f.swappable(top, look)
	return ok && q.Grade(top) > above
}
