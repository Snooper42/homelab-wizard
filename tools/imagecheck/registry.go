package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// registry asks a registry what a tag gives, signed in to none: a public
// image needs no account, and this job holds no secret.
type registry struct {
	http   *http.Client
	scheme string // https; a test's own registry is http
}

var web = &http.Client{Timeout: time.Minute}

// errRefused: the registry wouldn't answer, as when it is asked too often.
var errRefused = errors.New("the registry refused")

const manifests = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, " +
	"application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

// builds are the digest img gives now, and its build for each processor.
func (r registry) builds(ctx context.Context, img string) (index string, by map[string]string, err error) {
	repo, ref := split(img)
	host, name, _ := strings.Cut(repo, "/")
	if host == "docker.io" {
		host = "registry-1.docker.io"
	}
	base := r.scheme + "://" + host + "/v2/" + name
	data, token, err := r.get(ctx, base+"/manifests/"+ref, "")
	if err != nil {
		return "", nil, err
	}
	index = fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	if strings.HasPrefix(ref, "sha256:") && ref != index {
		return "", nil, errors.New("the registry gave something else than the digest asked for")
	}
	var m struct {
		Config    struct{ Digest string }
		Manifests []struct {
			Digest   string
			Platform struct{ OS, Architecture string }
		}
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return "", nil, err
	}
	by = map[string]string{}
	add := func(os, arch, d string) {
		if _, ok := by[arch]; !ok && os == "linux" && (arch == "amd64" || arch == "arm64") {
			by[arch] = d
		}
	}
	for _, x := range m.Manifests {
		add(x.Platform.OS, x.Platform.Architecture, x.Digest)
	}
	if len(m.Manifests) == 0 { // one build: its settings say what for
		if data, _, err = r.get(ctx, base+"/blobs/"+m.Config.Digest, token); err != nil {
			return "", nil, err
		}
		var c struct{ OS, Architecture string }
		if err := json.Unmarshal(data, &c); err != nil {
			return "", nil, err
		}
		add(c.OS, c.Architecture, index)
	}
	if len(by) == 0 {
		return "", nil, errors.New("it has no build for amd64 or arm64")
	}
	return index, by, nil
}

var challenge = regexp.MustCompile(`(realm|service|scope)="([^"]*)"`)

// get reads one address, with the token anyone is given when the registry
// asks for one.
func (r registry) get(ctx context.Context, address, token string) ([]byte, string, error) {
	resp, err := r.ask(ctx, address, token)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode == http.StatusUnauthorized && token == "" {
		_ = resp.Body.Close()
		q, realm := url.Values{}, ""
		for _, m := range challenge.FindAllStringSubmatch(resp.Header.Get("Www-Authenticate"), -1) {
			if m[1] == "realm" {
				realm = m[2]
			} else {
				q.Set(m[1], m[2])
			}
		}
		if !strings.HasPrefix(realm, r.scheme+"://") {
			return nil, "", errRefused
		}
		data, _, err := r.get(ctx, realm+"?"+q.Encode(), "-")
		if err != nil {
			return nil, "", err
		}
		var t struct {
			Token       string
			AccessToken string `json:"access_token"`
		}
		if err := json.Unmarshal(data, &t); err != nil {
			return nil, "", err
		}
		if token = t.Token; token == "" {
			token = t.AccessToken
		}
		if resp, err = r.ask(ctx, address, token); err != nil {
			return nil, "", err
		}
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests:
		return nil, "", errRefused
	default:
		return nil, "", fmt.Errorf("the registry answered %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return data, token, err
}

func (r registry) ask(ctx context.Context, address, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", manifests)
	if token != "" && token != "-" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return r.http.Do(req)
}
