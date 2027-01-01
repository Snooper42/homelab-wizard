package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// The list of security holes in the catalog's images, made each day by
// image-check.yml and published on a release of its own.
const (
	imageCheckTag   = "image-check"
	imageCheckAsset = "image-check.json"
	imageCheckMax   = 4 << 20
)

// ImageCheck downloads repo's newest image check, and gives it only when
// GitHub's attestation says that workflow, on main, made that very file.
// Nothing about this homelab is sent: everyone asks for the same file.
func ImageCheck(ctx context.Context, repo string) ([]byte, error) {
	if repo == "" {
		return nil, errors.New("no repository to read the image check from")
	}
	var rel release
	if err := get(ctx, "/repos/"+repo+"/releases/tags/"+imageCheckTag, "", &rel); err != nil {
		return nil, fmt.Errorf("the image check could not be read: %w", err)
	}
	address := ""
	for _, a := range rel.Assets {
		if a.Name == imageCheckAsset {
			address = a.URL
		}
	}
	if address == "" {
		return nil, errors.New("no image check has been published")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the image check could not be downloaded: GitHub answered %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, imageCheckMax+1))
	if err != nil {
		return nil, err
	}
	if len(data) > imageCheckMax {
		return nil, errors.New("the image check is too large to be one")
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	var answer struct {
		Attestations []struct {
			Bundle json.RawMessage `json:"bundle"`
		} `json:"attestations"`
	}
	if err := get(ctx, "/repos/"+repo+"/attestations/sha256:"+strings.ToLower(sha), "", &answer); err != nil {
		return nil, fmt.Errorf("the image check's signature could not be read: %w", err)
	}
	last := errors.New("GitHub has no signature for it")
	for _, a := range answer.Attestations {
		if _, last = verifySigned(a.Bundle, repo, imageCheckWorkflow, imageCheckAsset, sha); last == nil {
			return data, nil
		}
	}
	return nil, fmt.Errorf("the image check was not taken: %w", last)
}
