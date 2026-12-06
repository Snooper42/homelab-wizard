package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Tag gives an image (by ID or reference) another reference.
func (c *Client) Tag(ctx context.Context, image, ref string) error {
	_, err := c.Runner.Output(ctx, c.Bin, "image", "tag", image, ref)
	return err
}

// ImageID is the ID of the image a reference names on this machine now
// (after a pull, the new one).
func (c *Client) ImageID(ctx context.Context, ref string) (string, error) {
	out, err := c.Runner.Output(ctx, c.Bin, "image", "inspect", "--format", "{{.Id}}", ref)
	return strings.TrimSpace(string(out)), err
}

// RepoDigests are the registry digests an image is known by on this
// machine (repo@sha256:…): none for an image built here.
func (c *Client) RepoDigests(ctx context.Context, image string) ([]string, error) {
	out, err := c.Runner.Output(ctx, c.Bin, "image", "inspect", "--format", "{{json .RepoDigests}}", image)
	if err != nil {
		return nil, err
	}
	var digests []string
	err = json.Unmarshal(bytes.TrimSpace(out), &digests)
	return digests, err
}

// RegistryDigest is the digest ref's registry gives now, read without
// pulling: through the engine's API, else buildx's imagetools. It is the
// digest a pull by tag would record among the image's RepoDigests.
func (c *Client) RegistryDigest(ctx context.Context, ref string) (string, error) {
	if c.API != nil {
		if d, err := c.API.Distribution(ctx, ref); err == nil {
			return d, nil
		}
	}
	out, err := c.Runner.Output(ctx, c.Bin, "buildx", "imagetools", "inspect", "--format", "{{json .Manifest}}", ref)
	if err != nil {
		return "", fmt.Errorf("reading %s's newest digest: %w", ref, err)
	}
	var m struct {
		Digest string `json:"digest"`
	}
	if json.Unmarshal(bytes.TrimSpace(out), &m) != nil || !strings.HasPrefix(m.Digest, "sha256:") {
		return "", fmt.Errorf("reading %s's newest digest: no digest in the answer", ref)
	}
	return m.Digest, nil
}

// RemoveImage removes an image reference; the image goes with its last one.
func (c *Client) RemoveImage(ctx context.Context, ref string) error {
	_, err := c.Runner.Output(ctx, c.Bin, "image", "rm", ref)
	return err
}

// Image is one image reference on this machine, as docker image ls lists
// it: an image with two tags is listed twice, under the same ID.
type Image struct {
	Repository string `json:"Repository"` // lscr.io/linuxserver/mealie, postgres; "<none>" for one no tag points to
	Tag        string `json:"Tag"`
	ID         string `json:"ID"`   // sha256:…, as a container's ImageID
	Size       string `json:"Size"` // "435MB"
}

// Ref is how docker image rm names it: repository:tag.
func (i Image) Ref() string { return i.Repository + ":" + i.Tag }

// Images lists the images on this machine (docker image ls).
func (c *Client) Images(ctx context.Context) ([]Image, error) {
	out, err := c.Runner.Output(ctx, c.Bin, "image", "ls", "--no-trunc", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	var list []Image
	for _, line := range strings.Split(string(out), "\n") {
		var im Image
		if line = strings.TrimSpace(line); line == "" || json.Unmarshal([]byte(line), &im) != nil {
			continue
		}
		list = append(list, im)
	}
	return list, nil
}

// PruneDangling removes images no reference points at any more.
func (c *Client) PruneDangling(ctx context.Context) error {
	_, err := c.Runner.Output(ctx, c.Bin, "image", "prune", "--force")
	return err
}

// Pull downloads an image, waiting out a registry that is spacing out
// downloads (ErrRegistryBusy) as Compose does.
func (c *Client) Pull(ctx context.Context, image string) error {
	return whileBusy(ctx, func() error {
		_, err := c.Runner.Output(ctx, c.Bin, "pull", "--quiet", image)
		return err
	})
}

// EnsureImage pulls an image a command is about to run when it is not
// here yet: docker run pulls it itself, once, and gives up on a busy
// registry.
func (c *Client) EnsureImage(ctx context.Context, image string) error {
	if _, err := c.ImageID(ctx, image); err == nil {
		return nil
	}
	return c.Pull(ctx, image)
}
