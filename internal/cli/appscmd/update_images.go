package appscmd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// imagesWait is how long Update apps waits for the registries before it goes
// on without those that haven't answered.
var imagesWait = 20 * time.Second

// digestTTL is how long a registry's answer is kept while the image here is
// the one it named: opening Update apps twice doesn't ask again (Docker Hub
// counts the questions). An image that differs is always asked anew.
const digestTTL = time.Hour

// registriesAtOnce bounds the questions asked at the same time.
const registriesAtOnce = 8

type keptDigest struct {
	Digest string    `json:"digest"`
	At     time.Time `json:"at"`
}

func digestsPath(root string) string { return filepath.Join(root, "data", "digests.json") }

// imageStates says of each app whether a pull would bring it another image
// (api.ImageReady) or the one it runs (api.ImageCurrent): its image's digest
// against the one its tag has in its registry, read without pulling. It
// works for images that name no version (a :latest with no label), which
// releases can't place. An app is left out when that can't be told: its
// registry doesn't answer, or its image was built here from a moving tag.
func (h *Cmd) imageStates(ctx context.Context, ids []string) map[string]string {
	return h.imageStatesNow(ctx, ids, false)
}

// imageStatesNow is imageStates; fresh asks every registry anew, for someone who checks one app.
func (h *Cmd) imageStatesNow(ctx context.Context, ids []string, fresh bool) map[string]string {
	states := map[string]string{}
	client, err := h.Docker(ctx)
	if err != nil {
		return states
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return states
	}
	report := detect.Analyze(h.Catalog, containers)
	ctx, cancel := context.WithTimeout(ctx, imagesWait)
	defer cancel()
	kept := map[string]keptDigest{}
	if data, err := os.ReadFile(digestsPath(h.Root)); err == nil && !fresh {
		_ = json.Unmarshal(data, &kept)
	}
	lookup := compose.MapLookup(h.EnvMap())
	asked := map[string]keptDigest{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	turn := make(chan struct{}, registriesAtOnce)
	for _, id := range ids {
		a, ok := h.Catalog.Get(id)
		if !ok {
			continue
		}
		ctr, running := cli.RunningContainer(report, id)
		if !running {
			continue
		}
		ref, err := compose.Interpolate(a.Image, lookup)
		if err != nil || ref == "" {
			ref = ctr.Image
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			turn <- struct{}{}
			defer func() { <-turn }()
			state, digest := imageState(ctx, client, a, ctr, ref, kept[ref])
			mu.Lock()
			defer mu.Unlock()
			if state != "" {
				states[id] = state
			}
			if digest != "" {
				asked[ref] = keptDigest{digest, time.Now()}
			}
		}()
	}
	wg.Wait()
	if len(asked) > 0 {
		_ = lockedfile.Update(digestsPath(h.Root), 0o644, func(old []byte) ([]byte, bool) {
			all := map[string]keptDigest{}
			_ = json.Unmarshal(old, &all)
			for ref, d := range all {
				if time.Since(d.At) > digestTTL {
					delete(all, ref)
				}
			}
			for ref, d := range asked {
				all[ref] = d
			}
			data, _ := json.MarshalIndent(all, "", "  ")
			return append(data, '\n'), true
		})
	}
	return states
}

// wholeVersion is a tag that names one release (2.16.0, v0.5.0), which no
// pull or rebuild takes past.
var wholeVersion = regexp.MustCompile(`:v?\d+\.\d+\.\d+[\w.-]*$`)

// imageState is one app's state, and the digest its registry just gave ("" when it wasn't asked).
func imageState(ctx context.Context, client *docker.Client, a *catalog.App, ctr docker.Container, ref string, kept keptDigest) (state, digest string) {
	if a.BuildContext != "" {
		switch {
		case !wholeVersion.MatchString(ref):
			return "", ""
		case ctr.Image != ref: // its version was set since it started
			return api.ImageReady, ""
		}
		return api.ImageCurrent, ""
	}
	here, err := client.RepoDigests(ctx, ctr.ImageID)
	if err != nil || len(here) == 0 {
		return "", ""
	}
	if kept.Digest != "" && time.Since(kept.At) < digestTTL && hasDigest(here, kept.Digest) {
		return api.ImageCurrent, ""
	}
	now, err := client.RegistryDigest(ctx, ref)
	if err != nil {
		return "", ""
	}
	if hasDigest(here, now) {
		return api.ImageCurrent, now
	}
	return api.ImageReady, now
}

// hasDigest: one of an image's repo@sha256:… is digest.
func hasDigest(here []string, digest string) bool {
	for _, d := range here {
		if strings.HasSuffix(d, "@"+digest) {
			return true
		}
	}
	return false
}
