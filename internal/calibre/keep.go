// Package calibre looks after Calibre-Web Automated's files on this computer:
// the copy of its databases kept before its first start in Calibre-Web's
// place, and its Send to Kindle mail account, from .env.
package calibre

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the "sqlite" driver

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Service is the app's id, which it kept when it took Calibre-Web's place.
const Service = "calibre-web"

// KeptFolder is where the copy is, in recovery-staging.
const KeptFolder = "calibre-web-before-automated"

// Starts reports whether a Compose command makes the app's container, which
// may be its first on the new image: one that names it, or its whole project.
func Starts(project string, args []string) bool {
	if project != "homelab_media" || len(args) == 0 || (args[0] != "up" && args[0] != "create") {
		return false
	}
	named := slices.ContainsFunc(args[1:], func(a string) bool { return !strings.HasPrefix(a, "-") })
	return !named || slices.Contains(args[1:], Service)
}

// KeepBefore copies Calibre-Web's own database (app.db: people, shelves,
// settings) and the library's (metadata.db) aside, each copy checked, while
// Calibre-Web Automated has never run on them. It rewrites both on its first
// start, and the copy an update makes leaves the library's out, as that is on
// the media drive. root is the homelab folder and envFile its settings. Once
// it has run (its cwa.db is there) nothing is copied again, so the copy stays
// from before.
func KeepBefore(root, envFile string) error {
	env := map[string]string{}
	if f, err := envfile.Load(envFile); err == nil {
		env = f.Map()
	}
	config := filepath.Join(appdata.Resolve(root, env[appdata.Key]), Service)
	if !isFile(filepath.Join(config, "app.db")) || isFile(filepath.Join(config, "cwa.db")) {
		return nil
	}
	media := strings.TrimSpace(env["MEDIA_ROOT"])
	if media == "" {
		media = "/Volumes/Media"
	}
	from := []string{filepath.Join(config, "app.db")}
	if key := filepath.Join(config, ".key"); isFile(key) {
		from = append(from, key) // what its saved mail password opens with
	}
	if lib := filepath.Join(media, "Books", "metadata.db"); isFile(lib) {
		from = append(from, lib)
	}
	dir := filepath.Join(root, "recovery-staging", KeptFolder)
	next := dir + ".new"
	if err := os.RemoveAll(next); err != nil {
		return err
	}
	if err := os.MkdirAll(next, 0o700); err != nil {
		return err
	}
	for _, f := range from {
		if err := copyChecked(filepath.Dir(f), filepath.Base(f), filepath.Join(next, filepath.Base(f))); err != nil {
			_ = os.RemoveAll(next)
			return fmt.Errorf("copying %s before Calibre-Web Automated first starts, so it was not started: %w", f, err)
		}
	}
	// A copy from an earlier start that got no further goes only now.
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.Rename(next, dir)
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

// ErrBusy: the app kept writing to its database, so it runs now.
var ErrBusy = errors.New("it changed while it was copied")

// tries and pause: an app writing to its database during the copy.
var (
	tries = 5
	pause = time.Second
)

// copyChecked copies the file src in dir, with a database's journal, until the copy is
// the same as the file once it is made; then a database must read as whole.
func copyChecked(dir, src, dst string) error {
	var err error
	for i := range tries {
		if i > 0 {
			time.Sleep(pause)
		}
		if err = copyOnce(dir, src, dst); err == nil {
			break
		}
	}
	if err != nil || !strings.HasSuffix(src, ".db") {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dst))
	if err != nil {
		return err
	}
	defer db.Close()
	var said string
	if err := db.QueryRow("PRAGMA quick_check").Scan(&said); err != nil {
		return err
	}
	if said != "ok" {
		return fmt.Errorf("the database is damaged: %s", said)
	}
	return nil
}

func copyOnce(dir, src, dst string) error {
	// The folder is the app's: a link in it to a file elsewhere is no file of
	// the app's to copy.
	in, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer in.Close()
	kept, err := os.OpenRoot(filepath.Dir(dst))
	if err != nil {
		return err
	}
	defer kept.Close()
	parts := []string{""}
	if strings.HasSuffix(src, ".db") {
		parts = append(parts, "-journal", "-wal")
	}
	sums := map[string]string{}
	for _, p := range parts {
		sum, err := copySum(in, src+p, dst+p)
		if p != "" && errors.Is(err, os.ErrNotExist) {
			_ = os.Remove(dst + p) // from the try before
			continue
		}
		if err != nil {
			return err
		}
		sums[p] = sum
	}
	for _, p := range parts {
		now, err := copySum(in, src+p, "")
		if err != nil && !(p != "" && errors.Is(err, os.ErrNotExist)) {
			return err
		}
		copied, err := copySum(kept, filepath.Base(dst)+p, "")
		if err != nil && !(p != "" && errors.Is(err, os.ErrNotExist)) {
			return err
		}
		if now != sums[p] || copied != sums[p] {
			return ErrBusy
		}
	}
	return nil
}

// copySum copies src in the folder from to dst (nowhere, for "") and returns its SHA-256.
func copySum(from *os.Root, src, dst string) (sum string, err error) {
	in, err := from.Open(src)
	if err != nil {
		return "", lockedfile.Leaves(from.Name(), src, err)
	}
	defer in.Close()
	h := sha256.New()
	var to io.Writer = h
	if dst != "" {
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return "", err
		}
		defer func() { err = errors.Join(err, out.Close()) }()
		to = io.MultiWriter(h, out)
	}
	if _, err := io.Copy(to, in); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
