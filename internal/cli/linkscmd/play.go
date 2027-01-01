package linkscmd

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/stream"
)

// playFor is how long it goes on when nobody ends it.
const playFor = 6 * time.Hour

// play is homelab links play: one title of the library played by the homelab itself (internal/stream), without
// Decypharr, for as long as the command runs. It is there to try players with: no link, app or setting changes, and the
// address, signed with a secret made for this run, ends with it.
func (h *Cmd) play(ctx context.Context, args []string) error {
	fs := cli.NewFlags("links play")
	on := fs.String("on", "127.0.0.1", "")
	rest, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	title := strings.TrimSpace(strings.Join(rest, " "))
	if title == "" {
		return errors.New("homelab links play [--on <this computer's Tailscale address>] <part of a title>")
	}
	if !stream.Local(*on) {
		return errors.New("--on takes this computer's Tailscale address (100.…), or 127.0.0.1")
	}
	key := h.EnvMap()["TORBOX_API_KEY"]
	if key == "" {
		return errors.New("Sign-in details has no TorBox key")
	}
	library, err := h.library(ctx)
	if err != nil {
		return err
	}
	link, err := pick(library, title)
	if err != nil {
		return err
	}
	secret := rand.Text()
	s := stream.New(TorBoxAPI, func() stream.Keys { return stream.Keys{TorBox: key, Secret: secret} }, func(l string) { h.UI.Warn("%s", l) })
	files, err := s.Files(ctx, link.Hash)
	if err != nil {
		return err
	}
	file, err := fileOf(files, link)
	if err != nil {
		return err
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(*on, "0"))
	if err != nil {
		return fmt.Errorf("couldn't listen on %s", *on)
	}
	h.UI.Info("%s", strings.TrimSuffix(path.Base(link.Path), ".strm"))
	h.UI.Println(stream.AddressUntil("http://"+l.Addr().String(), link.Hash, file, secret, time.Now().Add(playFor)))
	h.UI.Info("Open that address in a player. Control-C ends it.")
	ctx, end := context.WithTimeout(ctx, playFor)
	defer end()
	if err := s.Serve(ctx, l); err != nil {
		return err
	}
	h.UI.Info("Connections at once, at most: %d", s.Most())
	return nil
}

// fileOf is which of a release's files a link plays: the one of its name.
func fileOf(files map[string]int64, link links.LinkFile) (string, error) {
	file := ""
	for p := range files {
		if path.Base(p) == link.Name {
			if file != "" {
				return "", errors.New("the release has two files of that name")
			}
			file = p
		}
	}
	if file == "" {
		return "", errors.New("TorBox has the release, but not that file")
	}
	return file, nil
}

// pick is the one link of the library a few words name: in its path, in any case. A whole path is that one alone.
func pick(library []links.LinkFile, words string) (links.LinkFile, error) {
	var found []links.LinkFile
	for _, l := range library {
		if l.Path == words {
			return l, nil
		}
		if strings.Contains(strings.ToLower(l.Path), strings.ToLower(words)) {
			found = append(found, l)
		}
	}
	switch len(found) {
	case 0:
		return links.LinkFile{}, fmt.Errorf("no link in the library is called %q", words)
	case 1:
		return found[0], nil
	}
	var names []string
	for _, l := range found {
		names = append(names, "  "+strings.TrimSuffix(path.Base(l.Path), ".strm"))
	}
	slices.Sort(names)
	more := ""
	if len(names) > 10 {
		names, more = names[:10], fmt.Sprintf("\n  and %d more", len(names)-10)
	}
	return links.LinkFile{}, fmt.Errorf("%d links are called that; say more of one:\n%s%s", len(found), strings.Join(names, "\n"), more)
}
