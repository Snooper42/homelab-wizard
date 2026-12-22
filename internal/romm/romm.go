// Package romm asks the household's own RomM to look at its folders again
// once Library has filed games there. It pairs as any app does with RomM
// (its device sign-in, 5.x): RomM shows a page, the household says yes on
// it, and RomM gives a token that can start a scan and nothing else. No
// password is asked for. The token stays in .env (0600), and is in no
// error, log or page.
package romm

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// EnvName is the setting in .env that keeps it.
	EnvName = "ROMM_SCAN_TOKEN"
	// scope is all the token may do: start a scan and follow it.
	scope = "tasks.run"
)

var (
	// ErrPairAgain is a token RomM no longer takes: removed there, or its person was.
	ErrPairAgain = errors.New("RomM needs connecting again")
	// ErrBusy is a scan under way, which may have passed the folders already.
	ErrBusy = errors.New("RomM is scanning already")
	// ErrAway is RomM stopped, starting, or with nothing to scan for it yet.
	ErrAway    = errors.New("RomM isn't answering")
	ErrDenied  = errors.New("RomM was told no")
	ErrExpired = errors.New("nobody approved it in RomM in time")
	ErrOld     = errors.New("this RomM can't be connected yet: update it first")

	errWaiting = errors.New("not approved yet")
)

// Client asks RomM; it never follows a redirect, which would carry the token elsewhere.
var Client = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Base is RomM on this machine.
func Base(env map[string]string) string {
	return "http://127.0.0.1:" + cmp.Or(strings.TrimSpace(env["ROMM_PORT"]), "7676")
}

// Installed is whether RomM has run in this homelab: its folder is there.
func Installed(root string) bool {
	fi, err := os.Stat(filepath.Join(root, "appdata", "romm"))
	return err == nil && fi.IsDir()
}

// Token is the one .env keeps; "" before RomM is connected.
func Token(env map[string]string) string { return strings.TrimSpace(env[EnvName]) }

// call is one request. It gives the status, and the answer in into; an
// error never carries what was sent.
func call(ctx context.Context, base, path, token string, body, into any) (int, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return 0, ErrAway
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(data))
	if err != nil {
		return 0, ErrAway
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := Client.Do(req)
	if err != nil {
		return 0, ErrAway
	}
	defer resp.Body.Close()
	// An answer that isn't JSON (a page while it starts) leaves into empty.
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(into)
	return resp.StatusCode, nil
}

// Scan has RomM look at its folders again (its quick scan: what's new or
// moved). It answers once RomM has it queued, not once it's done.
func Scan(ctx context.Context, base, token string) error {
	code, err := call(ctx, base, "/api/tasks/scan", token, map[string]string{"type": "quick"}, &struct{}{})
	switch {
	case err != nil:
		return err
	case code == http.StatusOK || code == http.StatusAccepted:
		return nil
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return ErrPairAgain
	case code == http.StatusConflict:
		return ErrBusy
	}
	return ErrAway
}

// Connect pairs with RomM: open shows its page, where the household says
// yes, and the token RomM then gives is the answer. It waits as long as
// RomM keeps the page's code (10 minutes), or until ctx ends.
func Connect(ctx context.Context, base string, open func(page string)) (string, error) {
	var code struct {
		Device   string `json:"device_code"`
		User     string `json:"user_code"`
		Path     string `json:"verification_path"`
		For      int    `json:"expires_in"`
		Interval int    `json:"interval"`
	}
	host, _ := os.Hostname()
	status, err := call(ctx, base, "/api/auth/device/init", "", map[string]any{
		"client_device_identifier": "homelab-wizard:" + host, "name": "Homelab Wizard", "client": "homelab-wizard", "requested_scopes": []string{scope}}, &code)
	switch {
	case err != nil:
		return "", err
	case status == http.StatusNotFound || status == http.StatusMethodNotAllowed || status == http.StatusUnprocessableEntity:
		return "", ErrOld
	case status == http.StatusTooManyRequests:
		return "", errors.New("RomM was asked too often: try again in a few minutes")
	case status/100 != 2 || code.Device == "" || code.User == "" || !strings.HasPrefix(code.Path, "/") || strings.HasPrefix(code.Path, "//"):
		return "", ErrAway
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(max(code.For, 60))*time.Second)
	defer cancel()
	// localhost, not 127.0.0.1: where the household is signed in already.
	open(strings.Replace(base, "127.0.0.1", "localhost", 1) + code.Path + "?user_code=" + url.QueryEscape(code.User))
	every := time.Duration(max(code.Interval, 1)) * time.Second
	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "", ErrExpired
			}
			return "", ctx.Err()
		case <-time.After(every):
		}
		token, err := take(ctx, base, code.Device)
		if errors.Is(err, errWaiting) || errors.Is(err, ErrAway) {
			continue
		}
		return token, err
	}
}

// take asks for the token once: errWaiting until the household has answered.
func take(ctx context.Context, base, device string) (string, error) {
	var got struct {
		Token  string `json:"access_token"`
		Detail string `json:"detail"`
	}
	status, err := call(ctx, base, "/api/auth/device/token", "", map[string]string{"device_code": device}, &got)
	switch {
	case err != nil:
		return "", err
	case status/100 == 2 && got.Token != "" && !strings.ContainsAny(got.Token, " \t\r\n"):
		return got.Token, nil
	case got.Detail == "access_denied":
		return "", ErrDenied
	case got.Detail == "expired_token":
		return "", ErrExpired
	}
	return "", errWaiting
}
