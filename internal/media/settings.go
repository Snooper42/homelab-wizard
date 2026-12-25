package media

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Inputs are what the engines' settings are made from.
type Inputs struct {
	Root string
	Env  map[string]string // .env over .env.example
	Home string
	// Installed reports whether a catalog app has a container (running or
	// stopped): its address goes in the settings only then.
	Installed func(id string) bool
	// NativeJellyfin: Jellyfin runs as its own program here, seeing this
	// machine's paths as they are.
	NativeJellyfin bool
	// GPU: Tdarr's node can transcode on a graphics card.
	GPU bool
	// Record: what earlier runs set up (Tdarr's library IDs).
	Record Record
	// Python: Python can make a venv here, so beets runs on this machine
	// (faster) rather than in the beets container.
	LocalEngine bool
	// CalibreDir: where Calibre's tools are, when not on PATH (CalibreDir).
	CalibreDir string
	// Room is when Library makes room on the media drive by emptying its own
	// .tidy-trash, oldest day first: the watchdog's getting-full percent, and
	// whether its runway says the drive is full within two weeks.
	Room Room
}

// Room is the watchdog's levels for the media drive, as Library's engines
// read them (trash.room_percent, trash.filling).
type Room struct {
	Percent int  // free under this percent: getting full (DISK_WARN_PERCENT)
	Filling bool // its runway: full within diskspace.RunwayWarnDays
}

// Library is the folder for kind: TIDY_<KIND>_LIBRARY, else its folder on
// the media drive, as the apps' compose files mount it.
func Library(env map[string]string, home, kind string) string {
	if v := strings.TrimSpace(env["TIDY_"+strings.ToUpper(kind)+"_LIBRARY"]); v != "" {
		return expand(v, home)
	}
	root := expand(or(env["MEDIA_ROOT"], "/Volumes/Media"), home)
	sub := map[string]string{"music": "music", "books": "Books", "movies": "movies", "tv": "tv", "audiobooks": "audiobooks", "comics": "comics"}[kind]
	return filepath.Join(root, sub)
}

// InboxFolders are the folders the inbox watches: TIDY_INBOX_FOLDERS
// (separated by ;), else ~/Downloads and the download client's folder.
func InboxFolders(env map[string]string, home string) []string {
	var out []string
	add := func(p string) {
		p = expand(strings.TrimSpace(p), home)
		if p == "" {
			return
		}
		for _, o := range out {
			if strings.EqualFold(filepath.Clean(o), filepath.Clean(p)) {
				return
			}
		}
		out = append(out, p)
	}
	if v := env["TIDY_INBOX_FOLDERS"]; strings.TrimSpace(v) != "" {
		for _, p := range strings.Split(v, ";") {
			add(p)
		}
		return out
	}
	add(filepath.Join(home, "Downloads"))
	add(env["DOWNLOADS_ROOT"])
	return out
}

// appFolders are the folders in DOWNLOADS_ROOT that belong to an app: slskd's,
// DroppedNeedle's and its Usenet one, ReadMeABook's two, ChaptarrNG's three, ROMarrNG's two, Kapowarr's, qBittorrent's and SABnzbd's for each
// *arr app's category, and Decypharr's (its music is in qBittorrent's) (internal/wiring names them).
var appFolders = []string{"soulseek", "droppedneedle", "droppedneedle-usenet", "readmeabook-audiobooks", "readmeabook-downloads", "chaptarrng-books", "chaptarrng-audiobooks", "chaptarrng-downloads", "romarrng", "romarrng-downloads", "kapowarr", "tv", "movies", "music", "sonarr", "radarr"}

// gameFolders are ROMarrNG's in its own folder, one for each console
// (internal/wiring GameConsoles). Library knows a game's console by them.
var gameFolders = []string{"nes", "fds", "snes", "gb", "gbc", "gba", "nds", "3ds", "n64", "ngc", "wii", "sms", "genesis-slash-megadrive", "sega32", "gamegear", "segacd", "saturn", "dc", "psx", "ps2", "psp", "turbografx16--1", "atari2600", "atari7800", "lynx", "neo-geo-pocket", "neo-geo-pocket-color"}

// AppFolders are the apps' own folders in downloads. The inbox never takes
// one for a download: what's in it is filed, and the folder stays, as its
// container has it mounted (slskd's sign-in broke when it went).
func AppFolders(env map[string]string, home string) []string {
	root := expand(strings.TrimSpace(env["DOWNLOADS_ROOT"]), home)
	if root == "" {
		return []string{}
	}
	out := make([]string, 0, len(appFolders))
	for _, n := range appFolders {
		out = append(out, filepath.Join(root, n))
	}
	for _, n := range gameFolders {
		out = append(out, filepath.Join(root, "romarrng", n))
	}
	return out
}

// TdarrPaces are TIDY_TDARR_PACE's choices: how many videos Tdarr shrinks
// at once, as Library sets its nodes (gentle one, fast two).
var TdarrPaces = []string{"gentle", "fast"}

// TdarrPace is TIDY_TDARR_PACE as the engines take it: fast, unless gentle
// (two videos at a time, the default).
func TdarrPace(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), "gentle") {
		return "gentle"
	}
	return "fast"
}

// Settings is homelab_media.json, as the engines read it.
func Settings(in Inputs) map[string]any {
	env := in.Env
	installed := in.Installed
	if installed == nil {
		installed = func(string) bool { return false }
	}
	lib := func(kind string) string { return Library(env, in.Home, kind) }
	port := func(key, def string) string { return or(env[key], def) }
	mediaRoot := expand(or(env["MEDIA_ROOT"], "/Volumes/Media"), in.Home)
	engine := "container"
	if in.LocalEngine {
		engine = "local"
	}
	if v := env["TIDY_MUSIC_ENGINE"]; v != "" {
		engine = v
	}
	s := map[string]any{
		"reports_dir": ReportsDir(in.Root),
		"music": map[string]any{
			"library": lib("music"), "engine": engine, "pause_containers": "auto",
			"playlists_folder": "Playlists",
			"shrink_lossless":  !off(env["TIDY_SHRINK_LOSSLESS"]),
			"shrink_bitrate":   or(env["TIDY_SHRINK_BITRATE"], "256k"),
		},
		"books": map[string]any{"library": lib("books"), "pause_containers": "auto", "workers": 4,
			"calibre_bin_dir": or(in.CalibreDir, env["CALIBRE_BIN_DIR"])},
		"movies":     map[string]any{"library": lib("movies")},
		"tv":         map[string]any{"library": lib("tv")},
		"audiobooks": map[string]any{"library": lib("audiobooks"), "bitrate": or(env["TIDY_AUDIOBOOK_BITRATE"], "64k")},
		// Komga and Kavita read ${MEDIA_ROOT}/comics; manga is its Manga folder.
		"comics": map[string]any{"library": lib("comics")},
		// RomM's folders (stacks/romm mounts games/): the inbox files a game in
		// roms/{platform}, and none while the folder isn't there.
		"games": map[string]any{"library": filepath.Join(mediaRoot, "games", "roms")},
		"video": map[string]any{"keep_languages": keepLanguages(env["TIDY_KEEP_LANGUAGES"])},
		"inbox": map[string]any{"folders": InboxFolders(env, in.Home), "app_folders": AppFolders(env, in.Home), "settle_minutes": 5,
			"pdf_min_pages": 50},
		"lyrics": map[string]any{"where": or(env["TIDY_LYRICS"], "embed"), "prefer_synced": true,
			"skip_instrumentals": true, "on_new_music": !off(env["TIDY_LYRICS_NEW_MUSIC"])},
		"scrubber": map[string]any{"roots": []string{}},
		"trash":    map[string]any{"keep_days": TrashKeepDays, "room_percent": cmp.Or(in.Room.Percent, 15), "filling": in.Room.Filling},
		"tools":    map[string]any{},
	}
	// Calibre-Web Automated adds new books itself, from a folder of its own
	// (internal/library/sendbook.go puts them there too).
	if books, base := s["books"].(map[string]any), appdata.Resolve(in.Root, env[appdata.Key]); installed("calibre-web") {
		books["ingest"] = filepath.Join(base, "calibre-web-ingest")
		books["ingest_failed"] = filepath.Join(base, "calibre-web", "processed_books", "failed")
	}
	if installed("tdarr") {
		s["tdarr"] = map[string]any{
			"url":   "http://localhost:" + port("TDARR_PORT", "8265"),
			"codec": strings.ToLower(or(env["TIDY_VIDEO_CODEC"], "hevc")),
			"gpu":   in.GPU,
			// Library's pace (TIDY_TDARR_PACE): gentle shrinks one video at a
			// time, fast two; the engines set Tdarr's nodes to it.
			"pace":      TdarrPace(env["TIDY_TDARR_PACE"]),
			"libraries": in.Record.TdarrLibraries,
			// What Tdarr's container mounts (compose/media-automation.yaml), and
			// nothing else: a films or TV library set elsewhere (TIDY_MOVIES_LIBRARY)
			// isn't in it, and the engines say so rather than hand Tdarr a path it
			// can't open.
			"path_map": [][]string{{filepath.Join(mediaRoot, "movies"), "/media/movies"}, {filepath.Join(mediaRoot, "tv"), "/media/tv"}},
			// Where its container keeps the copies it is making (/temp): a job
			// stopped mid-video leaves its copy there, which Tidy Up clears.
			"cache": filepath.Join(mediaRoot, "tdarr-cache"),
		}
	}
	servers := map[string]any{}
	if installed("navidrome") {
		inside := or(env["NAVIDROME_MUSIC_PATH"], filepath.ToSlash(filepath.Join(mediaRoot, "music")))
		servers["navidrome"] = map[string]any{"url": "http://localhost:" + port("NAVIDROME_PORT", "4533"),
			"kinds": []string{"music"}, "path_map": [][]string{{filepath.Join(mediaRoot, "music"), inside}}}
	}
	if in.NativeJellyfin || installed("jellyfin") {
		servers["jellyfin"] = map[string]any{"url": "http://localhost:" + port("JELLYFIN_PORT", "8096"),
			"kinds": []string{"movies", "tv", "music"}, "path_map": [][]string{}}
	} else if installed("jellyfin-container") {
		servers["jellyfin"] = map[string]any{"url": "http://localhost:" + port("JELLYFIN_PORT", "8096"),
			"kinds":    []string{"movies", "tv"},
			"path_map": [][]string{{filepath.Join(mediaRoot, "movies"), "/media/movies"}, {filepath.Join(mediaRoot, "tv"), "/media/tv"}}}
	}
	if u := strings.TrimSpace(env["PLEX_URL"]); u != "" {
		servers["plex"] = map[string]any{"url": u, "kinds": []string{"movies", "tv", "music"},
			"path_map": pathMap(env["PLEX_PATH_MAP"], in.Home)}
	}
	// Sonarr's and Radarr's addresses, for TV's missing episodes and for
	// checking what a download is before the inbox files it (their keys reach
	// the engine in its environment, SONARR_API_KEY and RADARR_API_KEY, never here).
	arr := map[string]any{}
	if installed("sonarr") {
		arr["sonarr"] = map[string]any{"url": "http://localhost:" + port("SONARR_PORT", "8989")}
	}
	if installed("radarr") {
		arr["radarr"] = map[string]any{"url": "http://localhost:" + port("RADARR_PORT", "7878")}
	}
	if len(arr) > 0 {
		s["arr"] = arr
	}
	if installed("audiobookshelf") {
		servers["audiobookshelf"] = map[string]any{"url": "http://localhost:" + port("AUDIOBOOKSHELF_PORT", "13378"),
			"kinds": []string{"audiobooks"}, "path_map": [][]string{{filepath.Join(mediaRoot, "audiobooks"), "/audiobooks"}}}
	}
	// Komga and Kavita, asked to rescan after comics are filed when their key
	// is in Settings (KOMGA_API_KEY, KAVITA_API_KEY, in the engine's environment).
	if installed("komga") {
		servers["komga"] = map[string]any{"url": "http://localhost:" + port("KOMGA_PORT", "25600"), "kinds": []string{"comics"}}
	}
	if installed("kavita") {
		servers["kavita"] = map[string]any{"url": "http://localhost:" + port("KAVITA_PORT", "5500"), "kinds": []string{"comics"}}
	}
	s["servers"] = servers
	// slskd, for the explicit albums: where it answers, and where its finished
	// songs are (its key is in the engine's environment, SLSKD_API_KEY).
	if installed("slskd") {
		downloads := expand(or(env["DOWNLOADS_ROOT"], "/Volumes/Media/downloads"), in.Home)
		s["soulseek"] = map[string]any{"url": "http://localhost:" + port("SLSKD_PORT", "5030"), "downloads": filepath.Join(downloads, "soulseek")}
	}
	return s
}

// Write saves the settings where the engines read them (--config).
func Write(root string, s map[string]any) (string, error) {
	path := SettingsPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.MkdirAll(ReportsDir(root), 0o755); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return "", err
	}
	return path, lockedfile.Write(path, append(data, '\n'), 0o644)
}

// SecretKeys are the .env keys the engines read from their environment
// (never from a command line or the settings file).
var SecretKeys = []string{"JELLYFIN_API_KEY", "NAVIDROME_ADMIN_USER", "NAVIDROME_ADMIN_PASSWORD", "PLEX_TOKEN",
	"AUDIOBOOKSHELF_API_KEY", "TDARR_API_KEY", "TDARR_USER", "TDARR_PASSWORD", "SONARR_API_KEY", "RADARR_API_KEY",
	"COMICVINE_API_KEY", "KOMGA_API_KEY", "KAVITA_API_KEY", "SLSKD_API_KEY", "HARDCOVER_API_KEY"}

// aComicVineKey is what every Comic Vine key looks like.
var aComicVineKey = regexp.MustCompile(`(?i)\b[0-9a-f]{40}\b`)

// KeyIn is the key itself in what was pasted for it: Comic Vine's own page
// shows it in a sentence, and a copy often takes a space or a word along.
func KeyIn(name, pasted string) string {
	if name == "COMICVINE_API_KEY" {
		if k := aComicVineKey.FindString(pasted); k != "" {
			return k
		}
		return strings.TrimSpace(pasted)
	}
	return pasted
}

// Environ is the engines' environment: this one, with their keys from .env.
func Environ(env map[string]string) []string {
	out := os.Environ()
	for _, k := range SecretKeys {
		if v := KeyIn(k, env[k]); v != "" && !strings.HasPrefix(v, "__") {
			out = append(out, k+"="+v)
		}
	}
	return append(out, "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
}

// pathMap reads "host=inside;host2=inside2".
func pathMap(s, home string) [][]string {
	out := [][]string{}
	for _, part := range strings.Split(s, ";") {
		host, inside, ok := strings.Cut(part, "=")
		if ok && strings.TrimSpace(host) != "" {
			out = append(out, []string{expand(strings.TrimSpace(host), home), strings.TrimSpace(inside)})
		}
	}
	return out
}

func list(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		out = append(out, strings.ToLower(p))
	}
	return out
}

func off(v string) bool {
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	return err == nil && !b
}

func or(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return strings.TrimSpace(v)
}

func expand(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(home, p[2:])
	}
	return p
}

// Expand is a folder setting with ~ for the home folder resolved.
func Expand(p, home string) string { return expand(p, home) }
