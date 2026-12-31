// Package imagecheck reads the daily list of critical security holes in the
// catalog's images (image-check.yml makes it, selfupdate.ImageCheck proves
// it ours), and says of an app only what an update would do something about.
package imagecheck

import (
	"encoding/json"
	"errors"
	"maps"
	"runtime"
	"slices"
	"strings"
	"time"
)

// fresh is how long a build's result counts. Older, or from the future, it isn't known.
const fresh = 21 * 24 * time.Hour

// List is the file, as published.
type List struct {
	Version int       `json:"version"`
	MadeAt  time.Time `json:"madeAt"`
	Images  []struct {
		Image      string              `json:"image"` // docker.io/library/postgres:18
		NotScanned bool                `json:"notScanned"`
		Platforms  map[string]platform `json:"platforms"` // amd64, arm64
	} `json:"images"`
}

type platform struct {
	Newest string  `json:"newest"`
	Builds []build `json:"builds"`
}

type build struct {
	Index         string    `json:"index"`
	Digest        string    `json:"digest"`
	CheckedAt     time.Time `json:"checkedAt"`
	NotScanned    bool      `json:"notScanned"`
	Critical      *int      `json:"critical"`
	FixedByUpdate []string  `json:"fixedByUpdate"`
}

// Parse reads the file; one of a form this app doesn't know is an error, never an empty list.
func Parse(data []byte) (List, error) {
	var l List
	if err := json.Unmarshal(data, &l); err != nil {
		return List{}, err
	}
	if l.Version != 1 || len(l.Images) == 0 {
		return List{}, errors.New("an image check of a form this app doesn't know")
	}
	return l, nil
}

// Answer is what is known of one running image.
type Answer struct {
	Checked bool     // false: not known, which is not the same as safe
	Fixes   []string // critical holes that updating closes; none is also "nothing an update would help with"
}

// Of looks a running image up: ref is the image as its app names it, digests its registry digests (sha256:…, or
// repo@sha256:…). Fixes are named only when the newest build has no more critical holes than the running one.
func (l List) Of(ref string, digests []string, now time.Time) Answer {
	known := func(at time.Time) bool { return !at.After(now.Add(24*time.Hour)) && now.Sub(at) <= fresh }
	if !known(l.MadeAt) {
		return Answer{}
	}
	ref = fullName(ref)
	for _, image := range l.Images {
		if fullName(image.Image) != ref || image.NotScanned { // the list keeps a pinned image's @sha256:…
			continue
		}
		// This computer's own platform first, as an index covers them all; then
		// the rest, as a Mac runs the amd64 build of an app that has no other.
		for _, arch := range order(image.Platforms, runtime.GOARCH) {
			p := image.Platforms[arch]
			i := slices.IndexFunc(p.Builds, func(b build) bool { return b.is(digests) })
			if i < 0 {
				continue
			}
			b := p.Builds[i]
			if b.NotScanned || b.Critical == nil || !known(b.CheckedAt) {
				return Answer{} // not another platform's answer for this one
			}
			if len(b.FixedByUpdate) == 0 {
				return Answer{Checked: true}
			}
			n := slices.IndexFunc(p.Builds, func(b build) bool { return b.is([]string{p.Newest}) })
			if n < 0 || p.Builds[n].NotScanned || p.Builds[n].Critical == nil || !known(p.Builds[n].CheckedAt) || *p.Builds[n].Critical > *b.Critical {
				return Answer{Checked: true}
			}
			return Answer{Checked: true, Fixes: slices.Clone(b.FixedByUpdate)}
		}
	}
	return Answer{}
}

// order is the platforms by name, with own first when it is there.
func order(ps map[string]platform, own string) []string {
	names := slices.Sorted(maps.Keys(ps))
	if i := slices.Index(names, own); i > 0 {
		names = slices.Insert(slices.Delete(names, i, i+1), 0, own)
	}
	return names
}

// is: one of the digests is this build's, its index's or its platform's own.
func (b build) is(digests []string) bool {
	return slices.ContainsFunc(digests, func(d string) bool {
		if _, after, ok := strings.Cut(d, "@"); ok {
			d = after
		}
		return strings.HasPrefix(d, "sha256:") && (d == b.Index || d == b.Digest)
	})
}

// fullName spells an image the way the list does: postgres:16 is docker.io/library/postgres:16.
func fullName(ref string) string {
	ref, _, _ = strings.Cut(ref, "@")
	host, _, slash := strings.Cut(ref, "/")
	switch {
	case !slash:
		ref = "docker.io/library/" + ref
	case !strings.ContainsAny(host, ".:") && host != "localhost":
		ref = "docker.io/" + ref
	}
	if name, ok := strings.CutPrefix(ref, "docker.io/"); ok && !strings.Contains(name, "/") {
		ref = "docker.io/library/" + name
	}
	if !strings.Contains(ref[strings.LastIndex(ref, "/"):], ":") {
		ref += ":latest"
	}
	return ref
}
