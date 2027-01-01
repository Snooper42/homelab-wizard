package linkscmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/stream"
)

// mover gives one title at a time from Decypharr to the homelab's own player, and back. A link is written only once the
// film opens where it is to go.
type mover struct {
	signer
	secret string // the player's
	files  func(ctx context.Context, hash string) (map[string]int64, error)
}

// played is kept in data/links-player.json: how each link the homelab plays itself read at Decypharr, by its release and
// file, without its signature. Going back signs it again.
type played map[string]string

func playedPath(root string) string { return filepath.Join(root, "data", "links-player.json") }

// loadPlayed fails on a record that can't be read: written over, the way back of every other link would be lost.
func loadPlayed(root string) (played, error) {
	p := played{}
	b, err := lockedfile.Read(playedPath(root))
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	if err != nil {
		return nil, errors.New("the record of how links played at Decypharr can't be read")
	}
	return p, nil
}

func (p played) save(root string) error {
	data, _ := json.Marshal(p)
	return errors.Join(os.MkdirAll(filepath.Join(root, "data"), 0o755), lockedfile.Write(playedPath(root), append(data, '\n'), 0o600))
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

var errAlready = errors.New("already there")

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
		return links.Resign{}, errors.New("its link opens at an address the homelab doesn't know, so it stays")
	}
	files, err := m.files(ctx, link.Hash)
	if err != nil {
		return links.Resign{}, err
	}
	file, err := fileOf(files, link)
	if err != nil {
		return links.Resign{}, err
	}
	now := stream.Address(m.own.Address, link.Hash, file, m.secret)
	if v, err := links.Probe(ctx, nil, m.own.Address, now); err != nil || v.Size != files[file] {
		return links.Resign{}, errors.New("it doesn't open at the homelab's player, so it stays with Decypharr")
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
	set, err := decypharrconf.ReadLinks(m.conf)
	if was == "" || err != nil || m.opensAt() == "" {
		return links.Resign{}, errors.New("how Decypharr played it isn't known any more, so it stays")
	}
	now, _ := links.Sign(links.Rebase(was, m.opensAt()), set.Secret)
	if v, err := links.Probe(ctx, nil, m.base, now); err != nil || v.Size == 0 {
		return links.Resign{}, errors.New("Decypharr doesn't play it any more, so it stays")
	}
	return links.Resign{Path: link.Path, Was: line, Now: now}, nil
}

// change writes that link, and is nil only once it reads as it should. What Jellyfin isn't told it finds by itself.
func (m mover) change(ctx context.Context, r links.Resign) error {
	werr := m.write(ctx, []links.Resign{r})
	out, err := m.read(ctx)
	if err != nil {
		return errors.Join(werr, err)
	}
	if !strings.Contains("\n"+string(out), "\n"+r.Path+"\t"+r.Now+"\n") {
		return errors.Join(werr, errors.New("its link couldn't be written, and is as it was"))
	}
	_ = m.tell(ctx, []string{r.Path})
	return nil
}

func (h *Cmd) mover(ctx context.Context) (mover, error) {
	env := h.EnvMap()
	a, ok, err := h.decypharr(ctx)
	if err != nil {
		return mover{}, err
	}
	if !ok || a.ConfigDir == "" {
		return mover{}, errors.New("Decypharr isn't running in the homelab")
	}
	s := stream.New(TorBoxAPI, func() stream.Keys { return stream.Keys{TorBox: env["TORBOX_API_KEY"]} }, func(string) {})
	return mover{signer: h.signer(a, env, time.Now()), secret: env["STREAM_SECRET"], files: s.Files}, nil
}

// moveOne is homelab links stream --move <title>.
func (h *Cmd) moveOne(ctx context.Context, words string, apply bool) error {
	if !StreamOn(h.EnvMap()) {
		return errors.New("Play without Decypharr is off")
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
	kept, err := loadPlayed(m.root)
	if err != nil {
		return err
	}
	kept[playsKey(r.Now)] = strings.TrimSpace(links.Unsigned(line))
	if err := kept.save(m.root); err != nil {
		return err
	}
	if err := m.change(ctx, r); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	h.Record("settings", "decypharr", history.ThisComputer, "1 link plays without Decypharr")
	h.UI.OK("%s plays without Decypharr", name)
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
	if err := m.change(ctx, r); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	h.Record("settings", "decypharr", history.ThisComputer, "1 link plays through Decypharr again")
	h.UI.OK("Decypharr plays %s again", name)
	return nil
}
