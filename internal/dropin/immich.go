package dropin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Doer sends a request; tests answer for it.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

func (s Sender) do(req *http.Request) (int, []byte, error) {
	req.Header.Set("X-Api-Key", s.ImmichKey)
	req.Header.Set("Accept", "application/json")
	client := s.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, errors.New("Immich isn't answering")
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, data, nil
}

// immichTime is the one shape of a date its API takes.
const immichTime = "2006-01-02T15:04:05.000Z"

// immich uploads path (POST /api/assets), streamed, and says whether Immich
// had it already: it knows a file by its contents.
func (s Sender) immich(ctx context.Context, path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, errGone
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	when := info.ModTime().UTC().Format(immichTime)
	pr, pw := io.Pipe()
	form := multipart.NewWriter(pw)
	go func() {
		// deviceAssetId and deviceId: what versions before 3 want; later ones pass over them.
		for _, kv := range [][2]string{{"deviceAssetId", filepath.Base(path) + "-" + strconv.FormatInt(info.Size(), 10)}, {"deviceId", "homelab"},
			{"fileCreatedAt", when}, {"fileModifiedAt", when}, {"filename", filepath.Base(path)}} {
			if err := form.WriteField(kv[0], kv[1]); err != nil {
				return
			}
		}
		part, err := form.CreateFormFile("assetData", filepath.Base(path))
		if err == nil {
			_, err = io.Copy(part, f)
		}
		if err == nil {
			err = form.Close()
		}
		pw.CloseWithError(err)
	}()
	defer pr.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.ImmichURL, "/")+"/api/assets", pr)
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	code, data, err := s.do(req)
	if err != nil {
		return false, err
	}
	var got struct {
		Status string `json:"status"`
	}
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, ErrKey
	case code/100 != 2:
		return false, fmt.Errorf("Immich refused it: %s", immichWhy(code, data))
	case json.Unmarshal(data, &got) != nil || got.Status == "":
		return false, errors.New("Immich didn't say it has it")
	}
	return got.Status == "duplicate", nil
}

// ErrKey: Immich doesn't take the key kept for it.
var ErrKey = errors.New("Immich didn't take its key: paste a new one")

func immichWhy(code int, data []byte) string {
	var e struct {
		Message any `json:"message"`
	}
	if json.Unmarshal(data, &e) == nil {
		switch m := e.Message.(type) {
		case string:
			return m
		case []any:
			if len(m) > 0 {
				return fmt.Sprint(m[0])
			}
		}
	}
	return http.StatusText(code)
}

var immichKey = regexp.MustCompile(`^[A-Za-z0-9_-]{30,100}$`)

// CheckKey finds Immich's key in what was pasted, and has Immich say that it
// may add photos.
func (s Sender) CheckKey(ctx context.Context, pasted string) (string, error) {
	key := strings.TrimSpace(pasted)
	if !immichKey.MatchString(key) {
		return "", errors.New("that isn't an Immich key: copy it whole, then paste again")
	}
	s.ImmichKey = key
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.ImmichURL, "/")+"/api/api-keys/me", nil)
	if err != nil {
		return "", err
	}
	code, data, err := s.do(req)
	if err != nil {
		return "", err
	}
	if code/100 != 2 {
		return "", errors.New("Immich doesn't know that key: copy a new one from its Account settings")
	}
	var me struct {
		Permissions []string `json:"permissions"`
	}
	if err := json.Unmarshal(data, &me); err != nil {
		return "", errors.New("Immich answered something else: update it first")
	}
	if !slices.Contains(me.Permissions, "all") && !slices.Contains(me.Permissions, "asset.upload") {
		return "", errors.New("that key may not add photos: make one with asset.upload")
	}
	return key, nil
}
