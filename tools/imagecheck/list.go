package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"time"
)

const (
	// keepSeen is how long a build the tag no longer gives stays in the
	// list, for a homelab that hasn't updated since.
	keepSeen = 183 * 24 * time.Hour
	// mostMissing: with more than one build in this many not scanned,
	// nothing is published and the last good list stays.
	mostMissing = 10
)

// List is image-check.json, which the app reads: only critical holes, for
// now. A field may be added; one that goes or changes its meaning is a new
// Version.
type List struct {
	Version int       `json:"version"`
	MadeAt  time.Time `json:"madeAt"`
	Scanner Scanner   `json:"scanner"`
	Images  []Image   `json:"images"`
}

// Scanner is what looked, and the date of its own list of holes.
type Scanner struct {
	Name     string    `json:"name"`
	Version  string    `json:"version"`
	ListFrom time.Time `json:"listFrom"`
}

// Image is one tag the catalog uses, by its full name.
type Image struct {
	Image string `json:"image"`
	// NotScanned: the registry never said what the tag gives.
	NotScanned bool                 `json:"notScanned,omitempty"`
	Why        string               `json:"why,omitempty"`
	Platforms  map[string]*Platform `json:"platforms,omitempty"`
}

// Platform is a tag's builds for one processor (amd64, arm64).
type Platform struct {
	Newest string   `json:"newest"` // the digest of the build the tag gives now
	Builds []*Build `json:"builds"` // the newest first
}

// Build is one build. An engine knows it by Index or by Digest, depending
// on how it keeps its images.
type Build struct {
	Index  string    `json:"index"`
	Digest string    `json:"digest"`
	Seen   time.Time `json:"seen"` // when the tag last gave it
	// NotScanned: nothing is known about its holes, which is never none.
	NotScanned bool      `json:"notScanned,omitempty"`
	Why        string    `json:"why,omitempty"`
	CheckedAt  time.Time `json:"checkedAt,omitzero"`
	Critical   int       `json:"critical"`
	// FixedByUpdate are the holes the newest build no longer has, of those
	// a fixed package is known for.
	FixedByUpdate []string `json:"fixedByUpdate"`
	// WithFix and WithoutFix are all its holes, so FixedByUpdate can be
	// worked out again when a newer build comes.
	WithFix    []string `json:"withFix,omitempty"`
	WithoutFix []string `json:"withoutFix,omitempty"`
}

// MarshalJSON leaves the count out of a build nobody scanned: a 0 there
// would read as clean.
func (b Build) MarshalJSON() ([]byte, error) {
	type plain Build
	if !b.NotScanned {
		if b.FixedByUpdate == nil {
			b.FixedByUpdate = []string{}
		}
		return json.Marshal(plain(b))
	}
	return json.Marshal(struct {
		Index      string    `json:"index"`
		Digest     string    `json:"digest"`
		Seen       time.Time `json:"seen"`
		NotScanned bool      `json:"notScanned"`
		Why        string    `json:"why"`
	}{b.Index, b.Digest, b.Seen, true, b.Why})
}

// compare works out what an update fixes in each of p's builds, and drops
// those the tag last gave too long ago.
func (p *Platform) compare(now time.Time) {
	var newest *Build
	for _, b := range p.Builds {
		if b.Digest == p.Newest {
			newest = b
		}
	}
	p.Builds = slices.DeleteFunc(p.Builds, func(b *Build) bool { return b != newest && now.Sub(b.Seen) > keepSeen })
	for _, b := range p.Builds {
		b.FixedByUpdate = []string{}
		if b == newest || b.NotScanned || newest == nil || newest.NotScanned {
			continue
		}
		for _, id := range b.WithFix {
			if !slices.Contains(newest.WithFix, id) && !slices.Contains(newest.WithoutFix, id) {
				b.FixedByUpdate = append(b.FixedByUpdate, id)
			}
		}
	}
	slices.SortStableFunc(p.Builds, func(a, b *Build) int {
		if a == newest || b == newest {
			if a == b {
				return 0
			} else if a == newest {
				return -1
			}
			return 1
		}
		return b.Seen.Compare(a.Seen)
	})
}

func read(data []byte) (*List, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var l List
	if err := d.Decode(&l); err != nil {
		return nil, err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("something follows the list")
	}
	if l.Version != 1 {
		return nil, fmt.Errorf("version %d, not 1", l.Version)
	}
	return &l, nil
}

var (
	digest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	holeID = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*-[A-Za-z0-9-]+$`)
)

// check says why l can't be published over old (nil for the first): want
// are the images it must have.
func check(l, old *List, want []string, now time.Time) error {
	if l.MadeAt.After(now.Add(5*time.Minute)) || now.Sub(l.MadeAt) > 24*time.Hour {
		return fmt.Errorf("made %s, not today", l.MadeAt)
	}
	if old != nil && !l.MadeAt.After(old.MadeAt) {
		return fmt.Errorf("made %s, no later than the published one (%s)", l.MadeAt, old.MadeAt)
	}
	if l.Scanner.Name == "" || l.Scanner.Version == "" || now.Sub(l.Scanner.ListFrom) > 7*24*time.Hour {
		return errors.New("the scanner's own list of holes is over a week old, or undated")
	}
	var have []string
	newest, missing := 0, 0
	for _, im := range l.Images {
		have = append(have, im.Image)
		if im.NotScanned {
			if im.Why == "" || len(im.Platforms) > 0 {
				return fmt.Errorf("%s: not scanned, with no reason or with builds", im.Image)
			}
			newest, missing = newest+1, missing+1
			continue
		}
		if len(im.Platforms) == 0 {
			return fmt.Errorf("%s: no build, and not marked as not scanned", im.Image)
		}
		for arch, p := range im.Platforms {
			if len(p.Builds) == 0 || p.Builds[0].Digest != p.Newest {
				return fmt.Errorf("%s, %s: the newest build isn't first", im.Image, arch)
			}
			newest++
			if p.Builds[0].NotScanned {
				missing++
			}
			for _, b := range p.Builds {
				if err := b.check(p.Builds[0]); err != nil {
					return fmt.Errorf("%s, %s, %s: %w", im.Image, arch, b.Digest, err)
				}
			}
		}
	}
	slices.Sort(have)
	if want = slices.Sorted(slices.Values(want)); len(want) == 0 || !slices.Equal(have, want) {
		return fmt.Errorf("its %d images aren't the catalog's %d", len(have), len(want))
	}
	if missing*mostMissing > newest {
		return fmt.Errorf("%d of %d builds not scanned", missing, newest)
	}
	return nil
}

func (b *Build) check(newest *Build) error {
	if !digest.MatchString(b.Index) || !digest.MatchString(b.Digest) || b.Seen.IsZero() {
		return errors.New("a digest or date is missing")
	}
	if b.NotScanned {
		if b.Why == "" || !b.CheckedAt.IsZero() || b.Critical != 0 || len(b.FixedByUpdate)+len(b.WithFix)+len(b.WithoutFix) > 0 {
			return errors.New("not scanned, with no reason or with a result")
		}
		return nil
	}
	if b.CheckedAt.IsZero() {
		return errors.New("neither scanned nor marked as not scanned")
	}
	if b.Critical != len(b.WithFix)+len(b.WithoutFix) {
		return errors.New("its count isn't its holes")
	}
	for _, id := range slices.Concat(b.WithFix, b.WithoutFix) {
		if !holeID.MatchString(id) {
			return errors.New("a hole's name isn't one")
		}
	}
	for _, id := range b.FixedByUpdate {
		if newest.NotScanned || !slices.Contains(b.WithFix, id) || slices.Contains(newest.WithFix, id) || slices.Contains(newest.WithoutFix, id) {
			return fmt.Errorf("%s isn't fixed by the newest build", id)
		}
	}
	return nil
}
