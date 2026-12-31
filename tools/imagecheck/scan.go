package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	atOnce = 3
	// olderEvery: an older build is looked at again this often, well inside
	// the three weeks after which the app no longer believes a result.
	olderEvery = 10 * 24 * time.Hour
)

// Why a build has no result: fixed words, as the list is public and a
// tool's own error can carry a signed address.
const (
	whyRefused = "the registry refused"
	whySlow    = "it took too long"
	whyFailed  = "the scan failed"
	whyNothing = "nothing in it the scanner can read"
)

var errNothing = errors.New(whyNothing)

type holes struct{ withFix, withoutFix []string }

// scanner finds the critical holes of one build, repo@digest.
type scanner func(ctx context.Context, build, arch string) (holes, error)

type run struct {
	builds func(ctx context.Context, img string) (string, map[string]string, error)
	scan   scanner
	now    func() time.Time
	log    io.Writer
}

type job struct {
	image, arch string
	b           *Build
}

// list looks at every image, building on old, the last list (nil for the
// first). What can't be looked at keeps its last result, with the date of
// that result; with none, it is marked. No scan starts after ctx ends.
func (r run) list(ctx context.Context, imgs []string, old *List) []Image {
	before := map[string]Image{}
	if old != nil {
		for _, im := range old.Images {
			before[im.Image] = im
		}
	}
	var one sync.Mutex
	say := func(format string, a ...any) {
		one.Lock()
		defer one.Unlock()
		fmt.Fprintf(r.log, format, a...)
	}
	out := make([]Image, len(imgs))
	each(imgs, func(i int, img string) {
		im := Image{Image: img, Platforms: before[img].Platforms}
		index, by, err := r.builds(ctx, img)
		if err != nil {
			say("%s: %s\n", img, clean(err))
			if len(im.Platforms) == 0 {
				im.NotScanned, im.Why = true, why(err)
			}
			out[i] = im
			return
		}
		ps := map[string]*Platform{}
		for arch, d := range by {
			p := &Platform{Newest: d}
			if last := im.Platforms[arch]; last != nil {
				for _, b := range last.Builds {
					same := *b // old stays as it was read
					p.Builds = append(p.Builds, &same)
				}
			}
			at := slices.IndexFunc(p.Builds, func(b *Build) bool { return b.Digest == d })
			if at < 0 {
				p.Builds, at = append(p.Builds, &Build{Digest: d, NotScanned: true, Why: whySlow}), len(p.Builds)
			}
			p.Builds[at].Index, p.Builds[at].Seen = index, r.now()
			ps[arch] = p
		}
		im.Platforms = ps
		out[i] = im
	})

	var jobs []job
	for _, im := range out {
		for arch, p := range im.Platforms {
			for _, b := range p.Builds {
				if b.Digest == p.Newest || r.now().Sub(b.CheckedAt) > olderEvery && r.now().Sub(b.Seen) <= keepSeen {
					jobs = append(jobs, job{im.Image, arch, b})
				}
			}
		}
	}
	// The one looked at longest ago first, so a registry that stops
	// answering partway stops at others the next day.
	slices.SortStableFunc(jobs, func(a, b job) int { return a.b.CheckedAt.Compare(b.b.CheckedAt) })
	each(jobs, func(_ int, j job) {
		if ctx.Err() != nil {
			return // its last result, or the mark it already has
		}
		repo, _ := split(j.image)
		h, err := r.scan(ctx, repo+"@"+j.b.Digest, j.arch)
		if err != nil {
			say("%s %s %s: %s\n", j.image, j.arch, j.b.Digest, clean(err))
			if j.b.CheckedAt.IsZero() {
				j.b.NotScanned, j.b.Why = true, why(err)
			}
			return
		}
		j.b.NotScanned, j.b.Why, j.b.CheckedAt = false, "", r.now()
		j.b.WithFix, j.b.WithoutFix = h.withFix, h.withoutFix
		j.b.Critical = len(h.withFix) + len(h.withoutFix)
	})
	for _, im := range out {
		for _, p := range im.Platforms {
			p.compare(r.now())
		}
	}
	return out
}

func each[T any](list []T, do func(int, T)) {
	var wg sync.WaitGroup
	free := make(chan struct{}, atOnce)
	for i, x := range list {
		free <- struct{}{}
		wg.Go(func() {
			defer func() { <-free }()
			do(i, x)
		})
	}
	wg.Wait()
}

func why(err error) string {
	switch {
	case errors.Is(err, errRefused):
		return whyRefused
	case errors.Is(err, errNothing):
		return whyNothing
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return whySlow
	}
	return whyFailed
}

var query = regexp.MustCompile(`\?[^\s"]*`)

// clean is an error for the job's log, without what follows an address's ?,
// where a registry puts what lets a file be fetched.
func clean(err error) string {
	s := query.ReplaceAllString(strings.TrimSpace(err.Error()), "?…")
	if len(s) > 600 {
		s = "…" + strings.ToValidUTF8(s[len(s)-600:], "")
	}
	return s
}

// trivy is the scanner, at bin, with its lists already fetched to cache.
type trivy struct{ bin, cache string }

func (t trivy) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, t.bin, args...)
	// Nothing of the job's own reaches it: a GitHub token here is one it
	// would send to ghcr.io, which then refuses others' public images.
	for _, k := range []string{"PATH", "HOME", "TMPDIR", "HTTPS_PROXY", "NO_PROXY", "SSL_CERT_FILE"} {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.Env = append(cmd.Env, "TRIVY_CACHE_DIR="+t.cache, "TRIVY_DISABLE_TELEMETRY=true", "TRIVY_SKIP_VERSION_CHECK=true")
	return cmd
}

func (t trivy) output(ctx context.Context, args ...string) ([]byte, error) {
	cmd := t.command(ctx, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		for _, s := range []string{"TOOMANYREQUESTS", "UNAUTHORIZED", "DENIED", "403 Forbidden", "429 Too Many"} {
			if strings.Contains(stderr.String(), s) {
				return nil, fmt.Errorf("%w: %s", errRefused, &stderr)
			}
		}
		return nil, fmt.Errorf("%w: %s", err, &stderr)
	}
	return out, nil
}

// fetch gets the scanner's lists of holes once, before the scans.
func (t trivy) fetch(ctx context.Context) (Scanner, error) {
	for _, l := range []string{"--download-db-only", "--download-java-db-only"} {
		if _, err := t.output(ctx, "image", l); err != nil {
			return Scanner{}, err
		}
	}
	out, err := t.output(ctx, "version", "--format", "json")
	if err != nil {
		return Scanner{}, err
	}
	var v struct {
		Version         string
		VulnerabilityDB struct{ UpdatedAt time.Time }
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return Scanner{}, err
	}
	return Scanner{Name: "trivy", Version: v.Version, ListFrom: v.VulnerabilityDB.UpdatedAt.Truncate(time.Second)}, nil
}

func (t trivy) scan(ctx context.Context, build, arch string) (holes, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	out, err := t.output(ctx, "image", "--quiet", "--scanners", "vuln", "--severity", "CRITICAL", "--list-all-pkgs",
		"--skip-db-update", "--skip-java-db-update", "--offline-scan", "--image-src", "remote", "--cache-backend", "memory",
		"--platform", "linux/"+arch, "--format", "json", build)
	if err != nil {
		return holes{}, err
	}
	return parse(out)
}

// parse reads trivy's answer: a hole with a fixed package in one place and
// none in another counts as having one.
func parse(out []byte) (holes, error) {
	var a struct {
		Results []struct {
			Packages        []json.RawMessage
			Vulnerabilities []struct{ VulnerabilityID, Severity, FixedVersion string }
		}
	}
	if err := json.Unmarshal(out, &a); err != nil {
		return holes{}, err
	}
	fix, packages := map[string]bool{}, 0
	for _, r := range a.Results {
		packages += len(r.Packages)
		for _, v := range r.Vulnerabilities {
			if v.Severity == "CRITICAL" {
				fix[v.VulnerabilityID] = fix[v.VulnerabilityID] || v.FixedVersion != ""
			}
		}
	}
	if packages == 0 {
		return holes{}, errNothing
	}
	var h holes
	for id, ok := range fix {
		if ok {
			h.withFix = append(h.withFix, id)
		} else {
			h.withoutFix = append(h.withoutFix, id)
		}
	}
	slices.Sort(h.withFix)
	slices.Sort(h.withoutFix)
	return h, nil
}
