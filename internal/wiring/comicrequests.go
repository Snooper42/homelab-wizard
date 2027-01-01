package wiring

// Kapowarr follows comic series and downloads their issues. What it finishes
// goes in a folder of its own in downloads, which Library files into Comics
// like any download: it can't write there itself. An issue that has moved on
// counts as had, so it isn't downloaded again.
//
// Its API (1.3.2): the key in ?api_key=, handed out by /api/auth for its
// sign-in (to anyone, while it has none). It repeats a value it refuses in its
// answer, so its answers are never shown: the Comic Vine key would be.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
)

const (
	comicArr = "kapowarr"

	// KapowarrInbox is where Kapowarr puts its comics, for Library to file.
	KapowarrInbox = "kapowarr"

	readingIt = "reading its settings"
)

var errComicAway = errors.New("Kapowarr didn't answer")

func (w *Wirer) comicSteps() []step {
	if !w.has(comicArr) {
		return nil
	}
	out := []step{
		{"Kapowarr leaves finished comics for Library", w.kapowarrFolder},
		{"Kapowarr finds comics with your Comic Vine key", w.kapowarrVine},
	}
	if w.has(catalog.VPNApp) {
		out = append(out, step{"Kapowarr searches the way Prowlarr does, through the VPN or not", w.kapowarrTunnel})
	}
	if w.has("flaresolverr") {
		out = append(out, step{"Kapowarr gets past browser checks with FlareSolverr", w.kapowarrSolver})
	}
	return out
}

// kapowarrSend is one request, its answer's result into out. The key is in
// the address and a refused value in the answer, so an error has neither: it
// says what was being done instead (doing), in our own words.
func (w *Wirer) kapowarrSend(ctx context.Context, doing, method, path, key string, body, out any) error {
	data := []byte(nil)
	if body != nil {
		data, _ = json.Marshal(body)
	}
	if key != "" {
		path += "?api_key=" + url.QueryEscape(key)
	}
	got := struct {
		Result any `json:"result"`
	}{out}
	err := w.send(ctx, comicArr, method, "/api"+path, map[string]string{"Content-Type": "application/json"}, data, &got)
	var se *statusError
	var ue *url.Error
	switch {
	case errors.As(err, &se):
		return &statusError{"Kapowarr refused it while " + doing + " (" + http.StatusText(se.code) + ")", se.code}
	case errors.As(err, &ue):
		return fmt.Errorf("%w: %s", errComicAway, ue.Err)
	}
	return err
}

// kapowarr is one call to its API; the first of a run signs in, once it answers.
func (w *Wirer) kapowarr(ctx context.Context, doing, method, path string, body, out any) error {
	if err, ok := w.notUp[comicArr]; ok {
		return err
	}
	if w.keys[comicArr] == "" {
		key, err := w.kapowarrKey(ctx)
		if err != nil {
			if w.notUp != nil {
				w.notUp[comicArr] = err
			}
			return err
		}
		if w.keys == nil {
			w.keys = map[string]string{}
		}
		w.keys[comicArr] = key
	}
	for {
		err := w.kapowarrSend(ctx, doing, method, path, w.keys[comicArr], body, out)
		// Only a read is sent again: a change it didn't answer may have been made all the same.
		if method != http.MethodGet || !errors.Is(err, errComicAway) || time.Now().After(w.comicBack) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func (w *Wirer) kapowarrKey(ctx context.Context) (string, error) {
	user, pass := strings.TrimSpace(w.Env["KAPOWARR_USER"]), strings.TrimSpace(w.Env["KAPOWARR_PASSWORD"])
	if user == "" || pass == "" {
		return "", errors.New("no sign-in for Kapowarr in Settings (KAPOWARR_USER, KAPOWARR_PASSWORD): install it again to make one")
	}
	deadline := time.Now().Add(w.Wait)
	for {
		var got struct {
			Key string `json:"api_key"`
		}
		err := w.kapowarrSend(ctx, "signing in", http.MethodPost, "/auth", "", map[string]string{"username": user, "password": pass}, &got)
		var se *statusError
		switch {
		case err == nil && got.Key != "":
			return got.Key, nil
		case err == nil:
			return "", errors.New("Kapowarr gave no key: open it once, then connect again")
		case errors.As(err, &se) && se.code == http.StatusUnauthorized:
			return "", errors.New("Kapowarr's sign-in isn't the one in Settings (KAPOWARR_USER, KAPOWARR_PASSWORD) any more")
		case errors.As(err, &se) || time.Now().After(deadline):
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// kapowarrFolder gives it its sign-in, its one folder, and no second download
// of a comic Library has filed: gone with its series' folder it counts as had,
// and gone from a folder that stays it is no longer followed.
func (w *Wirer) kapowarrFolder(ctx context.Context) (string, string, error) {
	if err := w.needleFolder(KapowarrInbox); err != nil {
		return "", "", err
	}
	var cfg map[string]any
	if err := w.kapowarr(ctx, readingIt, http.MethodGet, "/settings", nil, &cfg); err != nil {
		return "", "", err
	}
	state := "already"
	// The sign-in on its own: refused together, nothing said which of them it was.
	if u, _ := cfg["auth_username"].(string); u == "" { // masked once it has one
		signIn := map[string]any{"auth_username": strings.TrimSpace(w.Env["KAPOWARR_USER"]), "auth_password": strings.TrimSpace(w.Env["KAPOWARR_PASSWORD"])}
		if err := w.kapowarr(ctx, "saving its sign-in", http.MethodPut, "/settings", signIn, nil); err != nil {
			return "", "", err
		}
		state = "done"
	}
	want := map[string]any{"unmonitor_deleted_issues": true, "create_empty_volume_folders": false}
	for k, v := range want {
		if cfg[k] != v {
			if err := w.kapowarr(ctx, "saving what it does with filed comics", http.MethodPut, "/settings", want, nil); err != nil {
				return "", "", err
			}
			state = "done"
			break
		}
	}
	const path = "/downloads/" + KapowarrInbox
	var have []struct {
		Folder string `json:"folder"`
	}
	if err := w.kapowarr(ctx, "reading its folders", http.MethodGet, "/rootfolder", nil, &have); err != nil {
		return "", "", err
	}
	for _, f := range have {
		if strings.TrimRight(f.Folder, "/") == path {
			return state, "", nil
		}
	}
	return "done", "", w.kapowarr(ctx, "adding its downloads folder", http.MethodPost, "/rootfolder", map[string]string{"folder": path}, nil)
}

// kapowarrSet changes one setting that Kapowarr tries out before it keeps it.
func (w *Wirer) kapowarrSet(ctx context.Context, doing, name, value, refused string) (string, string, error) {
	var cfg map[string]any
	if err := w.kapowarr(ctx, readingIt, http.MethodGet, "/settings", nil, &cfg); err != nil {
		return "", "", err
	}
	if cur, _ := cfg[name].(string); cur == value {
		return "already", "", nil
	}
	err := w.kapowarr(ctx, doing, http.MethodPut, "/settings", map[string]string{name: value}, nil)
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusBadRequest {
		return "", "", errors.New(refused)
	}
	return "done", "", err
}

// kapowarrTunnel has Kapowarr leave through Gluetun's proxy while searching goes through the VPN, and no more once it
// doesn't. It hands FlareSolverr the same proxy, so both have one address, as a site's browser check needs. A proxy
// someone gave it stays. Kapowarr tries it on the internet before it keeps it, so the VPN must be up.
func (w *Wirer) kapowarrTunnel(ctx context.Context) (string, string, error) {
	var cfg map[string]any
	if err := w.kapowarr(ctx, readingIt, http.MethodGet, "/settings", nil, &cfg); err != nil {
		return "", "", err
	}
	kind, _ := cfg["proxy_type"].(string)
	host, _ := cfg["proxy_host"].(string)
	ours := host == catalog.VPNApp
	var want map[string]any
	switch {
	case kind != "" && !ours:
		return "already", "through the proxy it was given", nil
	case w.searchMeant() && kind == "":
		want = map[string]any{"proxy_type": "http", "proxy_host": catalog.VPNApp, "proxy_port": 8888,
			"proxy_ignored_addresses": []string{"localhost", "127.0.0.1", catalog.VPNApp, catalog.SolverApp}}
	case !w.searchMeant() && kind != "":
		want = map[string]any{"proxy_type": nil, "proxy_host": ""}
	default:
		return "already", "", nil
	}
	err := w.kapowarr(ctx, "saving its way through the VPN", http.MethodPut, "/settings", want, nil)
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusBadRequest {
		return "", "", errors.New("Kapowarr couldn't reach the internet through the VPN, so it still searches from your home connection: check Gluetun is up, then connect again")
	}
	if err == nil {
		w.comicBack = time.Now().Add(w.Wait) // it restarts: what comes next waits for it
	}
	return "done", "", err
}

func (w *Wirer) kapowarrVine(ctx context.Context) (string, string, error) {
	key := strings.TrimSpace(w.Env["COMICVINE_API_KEY"])
	if key == "" {
		return "manual", "add your free Comic Vine key on Library's Comics page, then connect again", nil
	}
	return w.kapowarrSet(ctx, "saving the Comic Vine key", "comicvine_api_key", key, "Comic Vine didn't take the key, or is busy: check it on Library's Comics page, or connect again later")
}

func (w *Wirer) kapowarrSolver(ctx context.Context) (string, string, error) {
	return w.kapowarrSet(ctx, "saving FlareSolverr's address", "flaresolverr_base_url", w.solverFor(comicArr),
		"FlareSolverr didn't answer Kapowarr: start it, then connect again")
}
