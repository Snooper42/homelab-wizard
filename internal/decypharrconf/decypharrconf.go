// Package decypharrconf writes Decypharr's first settings file, so it makes
// TorBox link files (.strm) from its very first start instead of trying to
// mount or copy downloads.
//
// The file holds no secret: the TorBox key and the sign-in token reach
// Decypharr through its environment (compose/media-automation.yaml), which
// it lays over this file at every start.
package decypharrconf

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

// Path is where the file sits inside Decypharr's /app folder.
const Path = "config.json"

// Port is Decypharr's port inside its container, where Sonarr and Radarr
// reach it (its qBittorrent API) and wiring reaches its own API.
const Port = 8282

// StrmDir is where Decypharr writes link files, inside its /downloads.
const StrmDir = "/downloads/strm"

type strm struct {
	Enabled bool   `json:"enabled"`
	Path    string `json:"path"`
}

type debrid struct {
	Name             string `json:"name"`
	Provider         string `json:"provider"`
	DownloadUncached bool   `json:"download_uncached"`
}

// file is the subset of Decypharr's config.json (v2.7, internal/config) the
// homelab sets; Decypharr's own defaults fill in the rest.
type file struct {
	URLBase string   `json:"url_base"`
	Port    string   `json:"port"`
	AppURL  string   `json:"app_url"`
	UseAuth bool     `json:"use_auth"`
	Debrids []debrid `json:"debrids"`
	Folder  string   `json:"download_folder"`
	Cats    []string `json:"categories"`
	Action  string   `json:"default_download_action"`
	Naming  string   `json:"folder_naming"`
	Strm    strm     `json:"strm"`
}

// FolderNaming names each link folder after its release without the
// file's extension: the folder Decypharr tells Sonarr and Radarr a finished
// grab is in (/downloads/<category>/<name>), so with a remote path mapping
// (/downloads/<category>/ → /downloads/strm/) they file the links
// themselves.
const FolderNaming = "filename_no_ext"

// First is the settings file for a Decypharr that has never started.
// appURL is the address the household's players open, which goes into
// every link file: Decypharr's address on the domain or the tailnet.
//
//   - default_download_action none: no mount, no copy, only link files.
//   - folder_naming filename_no_ext: each link folder where the apps look.
//   - download_uncached: TorBox fetches a release it doesn't have ready,
//     instead of Decypharr turning the grab down.
func First(appURL string) ([]byte, error) {
	u, err := url.Parse(appURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil, errors.New("decypharr needs a web address (http or https) for its links")
	}
	f := file{
		URLBase: "/",
		Port:    "8282",
		AppURL:  appURL,
		UseAuth: true,
		Debrids: []debrid{{Name: "torbox", Provider: "torbox", DownloadUncached: true}},
		Folder:  "/downloads",
		Cats:    []string{"sonarr", "radarr", "music"},
		Action:  "none",
		Naming:  FolderNaming,
		Strm:    strm{Enabled: true, Path: StrmDir},
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Address is where the household's players reach Decypharr, which every
// link file it writes points at: its name on the domain, else its tailnet
// address (Home mode), else this machine, where Jellyfin runs. Install puts
// it in the first file; wiring keeps Decypharr's in step with it.
func Address(a *catalog.App, lookup compose.Lookup) string {
	if dom, _ := lookup("HOMELAB_DOMAIN"); dom != "" && !a.TailnetOnly() {
		return "https://" + a.Subdomain() + "." + dom
	}
	routes := tailnet.Routes([]*catalog.App{a}, lookup)
	if host, _ := lookup("TAILSCALE_HOST"); host != "" && len(routes) > 0 {
		return "https://" + tailnet.Address(host, routes[0].Port)
	}
	port := "8283"
	if p, _ := lookup("DECYPHARR_PORT"); p != "" {
		port = p
	}
	return "http://localhost:" + port
}

// AuthFile is where Decypharr keeps its sign-in, inside its /app folder.
const AuthFile = "auth.json"

// Token is the token Decypharr's API takes: the api_token in its own
// auth.json, which it makes on its first start with sign-in on. Decypharr
// v2.7 sets DECYPHARR_API_TOKEN on a copy of its sign-in and drops it
// (config.applyEnvOverrides, GetAuth), so .env's value works only when it
// is that same token; it is the fallback while there is no auth.json yet.
func Token(appDir, fromEnv string) string {
	if appDir != "" {
		if data, err := os.ReadFile(filepath.Join(appDir, AuthFile)); err == nil {
			var a struct {
				APIToken string `json:"api_token"`
			}
			if json.Unmarshal(data, &a) == nil && a.APIToken != "" {
				return a.APIToken
			}
		}
	}
	return fromEnv
}

// FirstAuth is the sign-in for a Decypharr that has never started: the
// token in Sign-in details, and nothing else (no username or password, so
// no one can register on its page). Written 0600 into its own /app, where
// it would keep a token it made itself.
func FirstAuth(token string) []byte {
	// #nosec G117 -- this is Decypharr's own sign-in file, written 0600 into its /app, as Decypharr writes the token it makes itself
	b, _ := json.MarshalIndent(struct {
		APIToken  string `json:"api_token"`
		TokenOnly bool   `json:"token_only"`
	}{token, true}, "", "  ")
	return append(b, '\n')
}
