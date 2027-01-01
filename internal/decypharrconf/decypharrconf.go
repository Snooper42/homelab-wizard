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
	"strconv"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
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
	Signed  bool     `json:"enable_webdav_auth"` // a link is checked before it plays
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
		Signed:  true,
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
// it in the first file; wiring keeps Decypharr's in step with it. Of the
// homelab's own player (catalog.Helper) it is the same, on its own name.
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
	if n := a.Native(); n != nil {
		port = strconv.Itoa(n.Port)
	}
	return "http://localhost:" + port
}

// Links is what Decypharr's own settings say of its links: the secret their
// signatures are made from, and whether they are checked before they play.
type Links struct {
	Secret  string
	Checked bool
}

// ReadLinks reads them from Decypharr's /app folder. The secret stays in the
// caller's memory.
func ReadLinks(appDir string) (Links, error) {
	var f struct {
		Signed bool `json:"enable_webdav_auth"`
		Strm   struct {
			Secret string `json:"secret"`
		} `json:"strm"`
	}
	data, err := lockedfile.ReadIn(appDir, Path)
	if err != nil || json.Unmarshal(data, &f) != nil {
		return Links{}, errors.New("Decypharr's settings can't be read")
	}
	return Links{f.Strm.Secret, f.Signed}, nil
}

// CheckLinks turns that check on or off, and leaves every other setting as it
// is. Decypharr must be stopped: it writes the file whole.
func CheckLinks(appDir string, on bool) error {
	var f map[string]json.RawMessage
	data, err := lockedfile.ReadIn(appDir, Path)
	if err != nil || json.Unmarshal(data, &f) != nil || f == nil {
		return errors.New("Decypharr's settings can't be read")
	}
	f["enable_webdav_auth"] = json.RawMessage(strconv.FormatBool(on))
	if data, err = json.MarshalIndent(f, "", "  "); err != nil {
		return err
	}
	if err := lockedfile.WriteIn(appDir, Path, append(data, '\n'), 0o600); err != nil {
		return errors.New("Decypharr's settings can't be written")
	}
	return nil
}

// AuthFile is where Decypharr keeps its sign-in, inside its /app folder.
const AuthFile = "auth.json"

// Token is the token Decypharr's API takes: the api_token in its own
// auth.json, which it makes on its first start with sign-in on. Decypharr
// v2.7 sets DECYPHARR_API_TOKEN on a copy of its sign-in and drops it
// (config.applyEnvOverrides, GetAuth), so .env's value works only when it
// is that same token; it is the fallback while there is no auth.json yet.
// "" when auth.json is a link out of the folder: OwnToken says so.
func Token(appDir, fromEnv string) string {
	token, _ := OwnToken(appDir, fromEnv)
	return token
}

// OwnToken is Token, with an error for an auth.json that is a link out of
// Decypharr's folder: .env's token may not be the one it takes.
func OwnToken(appDir, fromEnv string) (string, error) {
	if appDir != "" {
		data, err := lockedfile.ReadIn(appDir, AuthFile)
		if lockedfile.LeadsOut(err) {
			return "", err
		}
		if err == nil {
			var a struct {
				APIToken string `json:"api_token"`
			}
			if json.Unmarshal(data, &a) == nil && a.APIToken != "" {
				return a.APIToken, nil
			}
		}
	}
	return fromEnv, nil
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
