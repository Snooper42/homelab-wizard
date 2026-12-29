package backupcmd

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/export"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// immichPaths are where Immich's upload location sits inside its
// container: /data since 1.133, /usr/src/app/upload before.
var immichPaths = []string{"/data/", "/usr/src/app/upload/"}

// ExportCmd writes the apps' data in open formats into one folder:
// database tables as CSV, Paperless's documents with their tags, Immich's
// albums (and with --photos the originals), and encrypted vault exports.
func (h *Cmd) ExportCmd(ctx context.Context, args []string) error {
	e, err := h.newExport(ctx, args)
	if err != nil {
		return err
	}
	e.plan()
	if err := h.GoAhead(e.apply, "\nExport?"); err != nil {
		return err
	}
	e.sum = export.Summary{Made: time.Now(), Machine: h.Host.Name}
	e.tables()
	e.documents()
	e.photos()
	e.passwords()
	e.leftWhereTheyAre()
	return e.readme()
}

// exportRun is one export: what was asked, what is running to export from,
// and the summary the README is written from.
type exportRun struct {
	h   *Cmd
	u   *ui.UI
	ctx context.Context

	apply, copyPhotos bool // --photos: the originals too
	out               string
	env               map[string]string
	client            *docker.Client

	dbs                     []exportDB
	paperless, immichDB     docker.Container
	hasPaperless, hasImmich bool
	upload                  string   // Immich's library
	vaults                  []string // the encrypted vault exports

	sum export.Summary
}

// exportDB is a running app's database, and the container it is in.
type exportDB struct {
	app       *catalog.App
	container string
}

// newExport reads the flags and finds what is running to export from.
func (h *Cmd) newExport(ctx context.Context, args []string) (*exportRun, error) {
	fs := cli.NewFlags("export")
	apply := cli.ApplyFlag(fs)
	to := fs.String("to", "", "")
	photos := fs.Bool("photos", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return nil, err
	}
	e := &exportRun{h: h, u: h.UI, ctx: ctx, apply: *apply, copyPhotos: *photos, env: h.EnvMap()}
	e.out = *to
	if e.out == "" {
		e.out = filepath.Join(h.Root, "export-"+time.Now().Format("2006-01-02"))
	}
	e.out, _ = filepath.Abs(e.out)
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, err
	}
	e.client = client
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	report := detect.Analyze(h.Catalog, containers)
	for _, a := range h.Catalog.Apps {
		if a.Meta.Dump == "" || slices.Contains(export.Locks, a.ID) {
			continue
		}
		if ctr, ok := cli.RunningContainer(report, a.ID); ok {
			e.dbs = append(e.dbs, exportDB{a, ctr.Name})
		}
	}
	e.paperless, e.hasPaperless = cli.RunningContainer(report, "paperless")
	e.immichDB, e.hasImmich = cli.RunningContainer(report, "immich-database")
	e.upload = cmp.Or(e.env["IMMICH_UPLOAD_LOCATION"], "/Volumes/Media/photos")
	e.vaults = encryptedVaultExports(h.StagingDir("secrets"))
	return e, nil
}

// plan says what goes into the export.
func (e *exportRun) plan() {
	e.u.Title("Export")
	e.u.Info("into %s", e.out)
	for _, d := range e.dbs {
		e.u.Info("%s: every table as CSV", owner(e.h.Catalog, d.app).Name())
	}
	e.u.Info("%s", e.u.Dim("left out: passwords, sign-in tokens and keys, and the apps that hold only those ("+strings.Join(export.Locks, ", ")+")"))
	if e.hasPaperless {
		e.u.Info("Paperless-ngx: every document with its tags (its own exporter)")
	}
	if e.hasImmich {
		e.u.Info("Immich: the albums as CSV")
		if e.copyPhotos {
			e.u.Info("Immich: copy the original photos and videos from %s (as large as the library)", e.upload)
		} else {
			e.u.Info("%s", e.u.Dim("the original photos stay in "+e.upload+" (--photos copies them too)"))
		}
	}
	if len(e.vaults) > 0 {
		e.u.Info("the encrypted password vault exports (%d)", len(e.vaults))
	} else {
		e.u.Info("%s", e.u.Dim("no encrypted vault export yet: the README says how to make one"))
	}
}

// fail notes a part that could not be exported, and says so.
func (e *exportRun) fail(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	e.sum.Failed = append(e.sum.Failed, msg)
	e.u.Fail("%s", msg)
}

// tables writes every running app's database as CSV, a file per table.
func (e *exportRun) tables() {
	tables, sqliteReady := 0, false
	for _, d := range e.dbs {
		dir := filepath.Join(e.out, "tables", d.app.ID)
		var n int
		var err error
		if path, ok := strings.CutPrefix(d.app.Meta.Dump, "sqlite:"); ok {
			if !sqliteReady {
				if err := e.h.ensureSQLiteImage(e.ctx, e.client); err != nil {
					e.fail("%v", err)
					continue
				}
				sqliteReady = true
			}
			n, err = export.SQLiteTables(e.ctx, e.client, d.container, path, dir)
		} else {
			n, err = export.PostgresTables(e.ctx, e.client, d.container, dir)
		}
		switch {
		case errors.Is(err, export.ErrNoDatabase):
			continue
		case err != nil:
			e.fail("%s: %v", d.app.ID, err)
		default:
			tables += n
			e.u.OK("%s: %d tables", owner(e.h.Catalog, d.app).Name(), n)
		}
	}
	if tables > 0 {
		e.sum.Parts = append(e.sum.Parts, export.Part{Folder: "tables/", Title: "The apps' data as tables",
			What:      fmt.Sprintf("%d CSV files, one per table, in a folder per app and database: budgets and transactions, holdings, recipes, bookmarks, tasks, and the rest. Passwords, sign-in tokens and keys are left out.", tables),
			Elsewhere: "Each opens in Numbers, Excel, or Google Sheets. Most services import CSV with a column mapping."})
	}
}

// documents is Paperless-ngx's own export, with the tags.
func (e *exportRun) documents() {
	if e.hasPaperless {
		var b bytes.Buffer
		err := e.client.ExecTo(e.ctx, &b, e.paperless.Name, "document_exporter", "/usr/src/paperless/export", "--delete", "--no-progress-bar")
		if err != nil {
			e.fail("Paperless-ngx: %v", err)
		} else if n, sz, err := export.CopyTree(filepath.Join(e.h.Root, "appdata", "paperless", "export"), filepath.Join(e.out, "documents")); err != nil {
			e.fail("Paperless-ngx: copying its export: %v", err)
		} else if err := export.ScrubJSON(filepath.Join(e.out, "documents", "manifest.json")); err != nil {
			e.fail("Paperless-ngx: taking the passwords out of its export: %v", err)
		} else {
			e.u.OK("Paperless-ngx: %d files (%s)", n, cli.Size(sz))
			e.sum.Parts = append(e.sum.Parts, export.Part{Folder: "documents/", Title: "Documents (Paperless-ngx)",
				What:      "Every original document, its archived PDF with the recognised text, and manifest.json with each one's title, date, tags, correspondent, and type.",
				Elsewhere: "Another Paperless-ngx takes the folder as it is (document_importer); its people then choose a new password. Anything else takes the PDFs; manifest.json says which tags each had."})
		}
	}
}

// photos is Immich's albums, and with --photos the originals.
func (e *exportRun) photos() {
	if e.hasImmich {
		where := func(p string) string {
			for _, prefix := range immichPaths {
				if rel, ok := strings.CutPrefix(p, prefix); ok {
					if e.copyPhotos {
						return filepath.ToSlash(filepath.Join("photos", rel))
					}
					return filepath.Join(e.upload, rel)
				}
			}
			return p
		}
		if albums, err := export.ImmichAlbums(e.ctx, e.client, e.immichDB.Name); err != nil {
			e.fail("Immich: %v", err)
		} else if err := export.WriteAlbums(filepath.Join(e.out, "photos", "albums.csv"), albums, where); err != nil {
			e.fail("Immich: %v", err)
		} else {
			e.u.OK("Immich: %d photos in albums", len(albums))
		}
		what := "albums.csv: each album, its owner, and the photos in it, with where each original is."
		if e.copyPhotos {
			copied, total, found, failed := 0, int64(0), false, false
			for _, sub := range export.ImmichOriginals {
				src := filepath.Join(e.upload, sub)
				if _, err := os.Stat(src); err != nil {
					continue
				}
				found = true
				n, got, err := export.CopyTree(src, filepath.Join(e.out, "photos", sub))
				copied, total = copied+n, total+got
				if err != nil {
					e.fail("Immich: copying the originals: %v", err)
					failed = true
					break
				}
			}
			switch {
			case !found:
				// Neither folder there: the drive is unplugged, not a library with nothing in it.
				e.fail("Immich: the original photos are not in %s (is its drive plugged in?)", e.upload)
			case !failed:
				e.u.OK("Immich: %d originals copied (%s)", copied, cli.Size(total))
			}
			if copied > 0 {
				what = fmt.Sprintf("The %d original photos and videos as they were taken, in a folder per person, and ", copied) + what
			}
		}
		e.sum.Parts = append(e.sum.Parts, export.Part{Folder: "photos/", Title: "Photos (Immich)", What: what,
			Elsewhere: "Upload the originals to iCloud Photos, Google Photos, or another Immich; their dates and places are in the files themselves. albums.csv says which go together."})
	}
}

// passwords copies the encrypted vault exports.
func (e *exportRun) passwords() {
	copied := 0
	for _, v := range e.vaults {
		if _, err := backup.CopyVerified(v, filepath.Join(e.out, "passwords", filepath.Base(v))); err != nil {
			e.fail("the vault export %s: %v", filepath.Base(v), err)
			continue
		}
		copied++
	}
	if copied > 0 {
		e.u.OK("%d encrypted vault exports", copied)
	}
	e.sum.Parts = append(e.sum.Parts, export.Part{Folder: "passwords/", Title: "Passwords (Vaultwarden)",
		What:      fmt.Sprintf("%d encrypted vault exports from recovery-staging/secrets. Each opens with the password chosen when it was made. Each person exports their own vault: Bitwarden web vault › Tools › Export vault › .json (Encrypted) › Password protected.", copied),
		Elsewhere: "Bitwarden, 1Password, and Proton Pass import Bitwarden's encrypted .json."})
}

// leftWhereTheyAre names what the export does not copy: the media and the
// synced folders, already plain files.
func (e *exportRun) leftWhereTheyAre() {
	for _, l := range []struct{ key, title, what string }{
		{"MEDIA_ROOT", "Films, series, music, and books", "The media drive: plain video, audio, and book files in folders by kind."},
		{"SYNC_ROOT", "Synced folders (Syncthing)", "The folders Syncthing keeps in step, as plain files."},
	} {
		if v := e.env[l.key]; v != "" {
			e.sum.Left = append(e.sum.Left, export.Part{Folder: v, Title: l.title, What: l.what})
		}
	}
}

// readme writes README.html, which says what is in the export.
func (e *exportRun) readme() error {
	var b bytes.Buffer
	if err := export.Readme(&b, e.sum); err != nil {
		return err
	}
	if err := os.MkdirAll(e.out, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(e.out, "README.html"), b.Bytes(), 0o600); err != nil {
		return err
	}
	e.u.OK("the export: %s (README.html says what is in it)", e.out)
	if len(e.sum.Failed) > 0 {
		return fmt.Errorf("%d part(s) were not exported", len(e.sum.Failed))
	}
	return nil
}

// owner is the app a database belongs to (its compose service's main app).
func owner(c *catalog.Catalog, a *catalog.App) *catalog.App {
	if p, ok := c.Get(strings.TrimSuffix(strings.TrimSuffix(a.ID, "-db"), "-database")); ok {
		return p
	}
	return a
}

// encryptedVaultExports are the encrypted Bitwarden exports kept in dir.
func encryptedVaultExports(dir string) []string {
	var out []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		if !e.IsDir() && strings.HasPrefix(name, "bitwarden_") && strings.Contains(name, "encrypted") && strings.HasSuffix(name, ".json") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}
