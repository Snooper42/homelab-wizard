package linkscmd

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/stream"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// mover gives one title at a time from Decypharr to the homelab's own player, and back. A link is written only once the
// film opens where it is to go.
type mover struct {
	signer
	secret string // the player's
	files  func(ctx context.Context, hash string) (map[string]int64, error)
	theirs func(ctx context.Context) (map[string]string, error) // the link files Decypharr keeps of its own
}

// played is kept in data/links-player.json: how each link the homelab plays itself read at Decypharr, by its release and
// file, without its signature. Going back signs it again.
type played map[string]string

func playedPath(root string) string { return filepath.Join(root, "data", "links-player.json") }

// loadPlayed fails on a record that can't be read: written over, the way back of every other link would be lost.
func loadPlayed(root string) (played, error) {
	b, err := lockedfile.Read(playedPath(root))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errPlayed
	}
	return readPlayed(b)
}

var errPlayed = errors.New("the record of how links played at Decypharr can't be read")

func readPlayed(b []byte) (played, error) {
	p := played{}
	if len(b) > 0 && (json.Unmarshal(b, &p) != nil || p == nil) {
		return nil, errPlayed
	}
	return p, nil
}

// keep adds those to the record. One film tried while the rest are moving adds its own, and neither loses the other's.
func (p played) keep(root string) error {
	var bad error
	err := lockedfile.Update(playedPath(root), 0o600, func(old []byte) ([]byte, bool) {
		all, err := readPlayed(old)
		if err != nil {
			bad = err
			return nil, false
		}
		maps.Copy(all, p)
		data, err := json.Marshal(all)
		bad = err
		return append(data, '\n'), err == nil
	})
	return errors.Join(bad, err)
}

var playsRe = regexp.MustCompile(`/stream/([0-9a-fA-F]{32,64}/[0-9A-Za-z_-]+)/`)

// playsKey is an address's release and file.
func playsKey(line string) string {
	if m := playsRe.FindStringSubmatch(line); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

// title is the one link a few words name, and its first line.
func (m mover) title(ctx context.Context, words string) (links.LinkFile, string, error) {
	out, err := m.read(ctx)
	if err != nil {
		return links.LinkFile{}, "", err
	}
	link, err := pick(links.ParseLibrary(out), words)
	if err != nil {
		return link, "", err
	}
	for line := range strings.Lines(string(out)) {
		if p, body, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t"); ok && p == link.Path {
			return link, body, nil
		}
	}
	return link, "", errors.New("its link can't be read")
}

var (
	errAlready   = errors.New("already there")
	errUnwritten = errors.New("its link couldn't be written, and is as it was")
	errOff       = errors.New("Play without Decypharr is off")
	// errStays is a link that can't go, whatever the player does: it stays with Decypharr.
	errStays = errors.New("so it stays")
	errShut  = errors.New("it doesn't open at the homelab's player, so it stays with Decypharr")
)

// there is the change that has the homelab play a link itself, once it opens at the household's address as the whole
// file TorBox has.
func (m mover) there(ctx context.Context, link links.LinkFile, line string) (links.Resign, error) {
	if m.own.Has(line) {
		return links.Resign{}, errAlready
	}
	set, err := decypharrconf.ReadLinks(m.conf)
	if err != nil {
		return links.Resign{}, errors.New("Decypharr's settings can't be read")
	}
	if _, how := links.Sign(line, set.Secret); how != links.Right && !m.ours()(links.Base(line)) {
		return links.Resign{}, fmt.Errorf("its link opens at an address the homelab doesn't know, %w", errStays)
	}
	files, err := m.files(ctx, link.Hash)
	if stream.Missing(err) {
		return links.Resign{}, fmt.Errorf("%w, %w", err, errStays)
	} else if err != nil {
		return links.Resign{}, err
	}
	file, err := fileOf(files, link)
	if err != nil {
		return links.Resign{}, fmt.Errorf("%w, %w", err, errStays)
	}
	now := stream.Address(m.own.Address, link.Hash, file, m.secret)
	if v, err := links.Probe(ctx, nil, m.own.Address, now); err != nil || v.Size != files[file] {
		return links.Resign{}, errShut
	}
	return links.Resign{Path: link.Path, Was: line, Now: now}, nil
}

// back is the change that gives a link to Decypharr again, as it was, at the address Decypharr has today.
func (m mover) back(ctx context.Context, link links.LinkFile, line string) (links.Resign, error) {
	if !m.own.Has(line) {
		return links.Resign{}, errAlready
	}
	kept, err := loadPlayed(m.root)
	if err != nil {
		return links.Resign{}, err
	}
	was := kept[playsKey(line)]
	if was == "" {
		if was, err = m.again(ctx, link); err != nil {
			return links.Resign{}, err
		}
	}
	set, err := decypharrconf.ReadLinks(m.conf)
	if err != nil || m.opensAt() == "" {
		return links.Resign{}, errors.New("Decypharr's settings can't be read, so it stays")
	}
	now, _ := links.Sign(links.Rebase(was, m.opensAt()), set.Secret)
	if v, err := links.Probe(ctx, nil, m.base, now); err != nil || v.Size == 0 {
		return links.Resign{}, errors.New("Decypharr doesn't play it any more, so it stays")
	}
	return links.Resign{Path: link.Path, Was: line, Now: now}, nil
}

// again finds how Decypharr plays a link whose record is lost: it numbers each file by chance, and its own link file for
// the same one has that number. One it doesn't have, or has twice, can't be told.
func (m mover) again(ctx context.Context, link links.LinkFile) (string, error) {
	all, err := m.theirs(ctx)
	if err != nil {
		return "", fmt.Errorf("the record of how it played is lost, and Decypharr's own links can't be read now: %w", err)
	}
	found := map[string]string{}
	for p, line := range all {
		for _, l := range links.ParseLibrary([]byte(p + "\t" + line)) {
			if l.Hash == link.Hash && l.Name == link.Name && !m.own.Has(line) {
				found[playsKey(line)] = strings.TrimSpace(links.Unsigned(line))
			}
		}
	}
	if len(found) != 1 {
		return "", errors.New("the record of how it played is lost, and Decypharr doesn't have it any more, so it stays")
	}
	for _, was := range found {
		return was, nil
	}
	return "", nil
}

// change writes those links, and is the ones that now read as they should. What Jellyfin isn't told it finds by itself.
func (m mover) change(ctx context.Context, some []links.Resign) (done []string, err error) {
	if len(some) == 0 {
		return nil, nil
	}
	werr := m.write(ctx, some)
	out, err := m.read(ctx)
	if err != nil {
		return nil, errors.Join(werr, err)
	}
	now := "\n" + string(out)
	for _, r := range some {
		if strings.Contains(now, "\n"+r.Path+"\t"+r.Now+"\n") {
			done = append(done, r.Path)
		}
	}
	if len(done) > 0 {
		_ = m.tell(ctx, done)
	}
	return done, werr
}

func (h *Cmd) mover(ctx context.Context) (mover, error) {
	a, ok, err := h.decypharr(ctx)
	if err != nil {
		return mover{}, err
	}
	if !ok || a.ConfigDir == "" {
		return mover{}, errors.New("Decypharr isn't running in the homelab")
	}
	return h.moverFor(a, h.EnvMap(), time.Now()), nil
}

func (h *Cmd) moverFor(a wiring.App, env map[string]string, now time.Time) mover {
	s := stream.New(TorBoxAPI, func() stream.Keys { return stream.Keys{TorBox: env["TORBOX_API_KEY"]} }, func(string) {})
	m := mover{signer: h.signer(a, env, now), secret: env["STREAM_SECRET"], files: s.Files, theirs: once(func(ctx context.Context) (map[string]string, error) { return h.folder(ctx, decypharrconf.StrmDir) })}
	m.expect = 1 // none at all: the drive may be away
	if last := links.LoadReport(links.CheckPath(h.Root)); last != nil {
		m.expect = max(1, last.Links)
	}
	return m
}

// once asks the first time only, and keeps the answer, a failure too: taking every link back with the record lost wants it
// at each one.
func once(read func(context.Context) (map[string]string, error)) func(context.Context) (map[string]string, error) {
	var got map[string]string
	var err error
	asked := false
	return func(ctx context.Context) (map[string]string, error) {
		if !asked {
			got, err = read(ctx)
			asked = true
		}
		return got, err
	}
}

// filmsAtMost is how many a search answers with.
const filmsAtMost = 20

// films is the links a few words name, by name, and with no words the ones the homelab plays itself.
func (m mover) films(ctx context.Context, words string) (links.Films, error) {
	d := links.Films{Films: []links.Film{}}
	out, err := m.read(ctx)
	if err != nil {
		return d, err
	}
	words = strings.ToLower(strings.TrimSpace(words))
	for line := range strings.Lines(string(out)) {
		p, body, _ := strings.Cut(line, "\t")
		if len(links.ParseLibrary([]byte(line))) == 0 {
			continue
		}
		name, own := strings.TrimSuffix(path.Base(p), ".strm"), m.own.Has(body)
		if words == "" && own || words != "" && strings.Contains(strings.ToLower(name), words) {
			d.Films = append(d.Films, links.Film{Path: p, Name: name, Own: own})
		}
	}
	slices.SortFunc(d.Films, func(a, b links.Film) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Path, b.Path))
	})
	if n := len(d.Films); n > filmsAtMost {
		d.Films, d.More = d.Films[:filmsAtMost], n-filmsAtMost
	}
	return d, nil
}

// findFilms is homelab links stream --find <words>: which link --move and --back would take.
func (h *Cmd) findFilms(ctx context.Context, words string) error {
	m, err := h.mover(ctx)
	if err != nil {
		return err
	}
	d, err := m.films(ctx, words)
	if err != nil {
		return err
	}
	if h.UI.JSON {
		cli.Emit(h.UI, "links-films", d)
		return nil
	}
	if len(d.Films) == 0 {
		h.UI.Info("None")
		return nil
	}
	var rows [][]string
	for _, f := range d.Films {
		rows = append(rows, []string{f.Name, map[bool]string{true: "The homelab", false: "Decypharr"}[f.Own]})
	}
	h.UI.Table([]string{"Name", "Played by"}, rows)
	if d.More > 0 {
		h.UI.Info("And %d more: say more of the name", d.More)
	}
	return nil
}

// moveOne is homelab links stream --move <title>.
func (h *Cmd) moveOne(ctx context.Context, words string, apply bool) error {
	if !StreamOn(h.EnvMap()) {
		return errOff
	}
	m, err := h.mover(ctx)
	if err != nil {
		return err
	}
	return h.moveWith(ctx, m, words, apply)
}

func (h *Cmd) moveWith(ctx context.Context, m mover, words string, apply bool) error {
	link, line, err := m.title(ctx, words)
	if err != nil {
		return err
	}
	name := strings.TrimSuffix(path.Base(link.Path), ".strm")
	r, err := m.there(ctx, link, line)
	if errors.Is(err, errAlready) {
		h.UI.Info("The homelab plays %s itself already", name)
		return nil
	} else if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	h.UI.Info("%s opens at the homelab's own player. Its link changes, and no other.", name)
	if err := h.GoAhead(apply, "\nMove it?"); err != nil {
		return err
	}
	// The way back first: without it the link isn't touched.
	if done, err := m.give(ctx, []links.Resign{r}); len(done) == 0 {
		return fmt.Errorf("%s: %w", name, errors.Join(err, errUnwritten))
	}
	h.Record("settings", "decypharr", h.Who(), "1 link plays without Decypharr")
	h.UI.OK("%s plays without Decypharr", name)
	h.UI.Info("To check it: play it in Infuse and in Jellyfin, skip ahead twice, and stop.")
	h.UI.Info("To go back: homelab links stream --back %q --apply", name)
	return nil
}

// backOne is homelab links stream --back <title>.
func (h *Cmd) backOne(ctx context.Context, words string, apply bool) error {
	m, err := h.mover(ctx)
	if err != nil {
		return err
	}
	return h.backWith(ctx, m, words, apply)
}

func (h *Cmd) backWith(ctx context.Context, m mover, words string, apply bool) error {
	if loadMoving(m.root).On {
		return errors.New("links are moving, and this one would go again: homelab links stream --stop first")
	}
	link, line, err := m.title(ctx, words)
	if err != nil {
		return err
	}
	name := strings.TrimSuffix(path.Base(link.Path), ".strm")
	r, err := m.back(ctx, link, line)
	if errors.Is(err, errAlready) {
		h.UI.Info("Decypharr plays %s already", name)
		return nil
	} else if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	h.UI.Info("%s opens at Decypharr. Its link goes back.", name)
	if err := h.GoAhead(apply, "\nGo back?"); err != nil {
		return err
	}
	if done, err := m.change(ctx, []links.Resign{r}); len(done) == 0 {
		return fmt.Errorf("%s: %w", name, errors.Join(err, errUnwritten))
	}
	h.Record("settings", "decypharr", h.Who(), "1 link plays through Decypharr again")
	h.UI.OK("Decypharr plays %s again", name)
	return nil
}
