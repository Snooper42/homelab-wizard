package main

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
)

// older are the majors before the catalog's own that its settings let
// someone stay on (NEXTCLOUD_VERSION, the *_DB_VERSION ones), until their
// makers stop fixing them: nextcloud.com's release schedule and
// postgresql.org/support/versioning, read Dec 31, 2026. Add a major here
// when the catalog moves on from it.
var older = []struct{ image, until string }{
	{"docker.io/library/nextcloud:33-apache", "2027-02-17"},
	{"docker.io/library/nextcloud:34-apache", "2027-06-09"},
	{"docker.io/library/postgres:15", "2027-11-11"},
	{"docker.io/library/postgres:16", "2028-11-09"},
	{"docker.io/library/postgres:17", "2029-11-08"},
}

// images are the tags to look at: every image of the catalog at root with
// its settings as .env.example has them, but for those built on the
// computer itself, and the older majors still looked after.
func images(root string, now time.Time) ([]string, error) {
	c, err := catalog.Load(root)
	if err != nil {
		return nil, err
	}
	env, err := envfile.Load(filepath.Join(root, ".env.example"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, a := range c.Apps {
		if a.Image == "" || a.BuildContext != "" {
			continue
		}
		img, err := compose.Interpolate(a.Image, compose.MapLookup(env.Map()))
		if err != nil {
			return nil, err
		}
		out = append(out, full(img))
	}
	for _, o := range older {
		if now.Format(time.DateOnly) < o.until {
			out = append(out, o.image)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// full is an image's name with its registry and tag written out, as Docker
// reads a short one: postgres:16 is docker.io/library/postgres:16.
func full(img string) string {
	host, _, ok := strings.Cut(img, "/")
	switch {
	case !ok:
		img = "docker.io/library/" + img
	case !strings.ContainsAny(host, ".:") && host != "localhost":
		img = "docker.io/" + img
	}
	if repo, ref := split(img); ref == "" {
		return repo + ":latest"
	}
	return img
}

// split is an image's repository and what to ask its registry for: the
// digest when it is pinned to one, else the tag.
func split(img string) (repo, ref string) {
	repo, ref, pinned := strings.Cut(img, "@")
	if i := strings.LastIndex(repo, ":"); i > strings.LastIndex(repo, "/") {
		if !pinned {
			ref = repo[i+1:]
		}
		repo = repo[:i]
	}
	return repo, ref
}
