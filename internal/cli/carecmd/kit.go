package carecmd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/kit"
)

// KitCmd is the homelab folder as the desktop app carries it:
//
//	homelab kit                    which kit this folder was made from
//	homelab kit pack -o FILE       write a kit of this checkout (release builds)
//	homelab kit update FILE        update a folder the app made from a newer kit
func (h *Cmd) KitCmd(ctx context.Context, args []string) error {
	fs := cli.NewFlags("kit")
	out := fs.String("o", kit.FileName, "")
	commit := fs.String("commit", "", "")
	apply := cli.ApplyFlag(fs)
	rest, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	sub := ""
	if len(rest) > 0 {
		sub, rest = rest[0], rest[1:]
	}
	switch sub {
	case "":
		m, ok := kit.Installed(h.Root)
		if !ok {
			h.UI.Info("%s is a git checkout: homelab upgrade updates it from GitHub", h.Root)
			return nil
		}
		h.UI.OK("made by the desktop app from kit %s (version %s); new app versions bring updates", m.Short(), m.Version)
		return nil
	case "pack":
		return h.kitPack(ctx, *out, *commit)
	case "update":
		if len(rest) != 1 {
			return fmt.Errorf("usage: homelab kit update <%s>", kit.FileName)
		}
		return h.kitUpdate(ctx, rest[0], *apply)
	}
	return fmt.Errorf("unknown kit command %q (pack, update)", sub)
}

func (h *Cmd) kitPack(ctx context.Context, out, commit string) error {
	git := func(args ...string) (string, error) {
		c := exec.CommandContext(ctx, "git", append([]string{"-C", h.Root}, args...)...)
		b, err := c.Output()
		return strings.TrimSpace(string(b)), err
	}
	list, err := git("ls-files", "-z")
	if err != nil {
		return fmt.Errorf("kit pack needs the git checkout: %w", err)
	}
	if commit == "" {
		if commit, err = git("rev-parse", "HEAD"); err != nil {
			return err
		}
	}
	files := strings.Split(strings.Trim(list, "\x00"), "\x00")
	// The page the CLI serves is built, not committed: a folder made from a
	// kit without it could not build the CLI where Go is installed.
	if slices.Contains(files, "web/web.go") {
		for _, f := range kit.Built {
			if _, err := os.Stat(filepath.Join(h.Root, filepath.FromSlash(f))); err != nil {
				return fmt.Errorf("kit pack needs %s built first (make frontend): %w", f, err)
			}
			if !slices.Contains(files, f) {
				files = append(files, f)
			}
		}
	}
	var buf bytes.Buffer
	// When it was made: an app never puts an older kit over a newer one.
	at, err := git("show", "-s", "--format=%ct", commit)
	if err != nil { // a checkout without that commit: its own is what it packs
		if at, err = git("show", "-s", "--format=%ct", "HEAD"); err != nil {
			return fmt.Errorf("when %s was made: %w", commit, err)
		}
	}
	made, err := strconv.ParseInt(at, 10, 64)
	if err != nil {
		return fmt.Errorf("when %s was made: %w", commit, err)
	}
	m, err := kit.Pack(&buf, h.Root, files, h.RepoVersion(), commit, made)
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
		return err
	}
	h.UI.OK("wrote %s: %d files from %s, %d KB", out, len(m.Files), m.Short(), buf.Len()/1024)
	return nil
}

func (h *Cmd) kitUpdate(ctx context.Context, archive string, apply bool) error {
	old, ok := kit.Installed(h.Root)
	if !ok {
		return fmt.Errorf("%s is a git checkout: update it with homelab upgrade", h.Root)
	}
	m, err := kit.Info(archive)
	if err != nil {
		return err
	}
	if m.Commit == old.Commit {
		h.UI.OK("already at kit %s", m.Short())
		return nil
	}
	if err := h.GoAhead(apply, fmt.Sprintf("Update the homelab folder from kit %s to %s? Settings, data, and your own apps are kept; a file you changed is saved beside it as .local.", old.Short(), m.Short())); err != nil {
		return err
	}
	m, changes, err := kit.Update(archive, h.Root)
	if err != nil {
		return err
	}
	for _, c := range changes {
		h.UI.Println(fmt.Sprintf("  %s: %s", c.Path, c.What))
	}
	h.UI.OK("updated to kit %s (%d files changed); run homelab up to apply it", m.Short(), len(changes))
	return nil
}
