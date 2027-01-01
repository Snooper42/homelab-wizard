// Package wiring connects apps to each other once they run, through their
// own APIs: Prowlarr syncs indexers to Sonarr, Radarr, and Lidarr and uses
// FlareSolverr, and those apps use qBittorrent as their download client;
// each keeps its library on the media drive, Bazarr fetches subtitles for
// Sonarr and Radarr, and Seerr sends requests to them. What needs a person
// (Seerr's Jellyfin sign-in) comes back as a next step. Running it again
// only adds what is missing, and corrects an address or key that changed.
package wiring

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/calibre"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/ports"
)

// Link is one connection between apps.
type Link struct {
	Text   string `json:"text"`
	State  string `json:"state"` // planned, done, already, manual, or failed
	Detail string `json:"detail,omitempty"`
	// Fix names a one-click fix the screen or the terminal can offer for a
	// manual link (FixInboxArrive); "" when there is none.
	Fix string `json:"fix,omitempty"`
	// App is the app the link is made in (its ID), and Label the link in a
	// few words ("Library: /tv"), for a screen that groups the links by app.
	App   string `json:"app,omitempty"`
	Label string `json:"label,omitempty"`
	// Blocked: it failed only because an earlier link of the same app did
	// (its sign-in, or the app not answering): that link holds the cause.
	Blocked bool `json:"blocked,omitempty"`
	// Settings are the settings (.env keys) a failed or manual link needs
	// put right, for a screen to open them; never their values.
	Settings []string `json:"settings,omitempty"`
	// Open is the app's own page, for a manual link done there by hand.
	Open string `json:"open,omitempty"`
}

// App is a running app as wiring sees it.
type App struct {
	ID, Name  string
	URL       string // from this machine, e.g. http://localhost:8989
	Internal  string // from other containers, e.g. http://sonarr:8989
	ConfigDir string // the folder mounted at /config
	// Stale, when set, says why other apps can't reach it: it lives in the
	// network of a Gluetun that has since been made again (followContainers).
	Stale string
	// Tunnel: it lives in Gluetun's network (followContainers), so it reaches the internet as the VPN does.
	Tunnel bool
	// Household is where the household's players reach it, for Decypharr's
	// link files (decypharrconf.Address); "" for the other apps.
	Household string
	container string // its container's name
}

// Wirer connects the running apps.
type Wirer struct {
	Apps map[string]App
	Env  map[string]string
	HTTP *http.Client
	Wait time.Duration // how long to wait for an app's API to answer

	// JellyfinAdmin, when given, makes Seerr's first sign-in (seerrsetup.go);
	// the run forgets it.
	JellyfinAdmin *JellyfinAdmin

	// Links, when given, reads a grab's link folder, so a film is filed by
	// its length (decypharr_film.go); without it Radarr scans the folder.
	Links LinkFolder
	// CopyLink copies a link beside itself under another name, for Sonarr
	// to file; without it a link whose name has the wrong number stays.
	CopyLink func(ctx context.Context, from, to string) error
	// Disk and MakeFolder are Free up space's (space.go): a look at the drive
	// where Sonarr sees it, and a folder made there. None: it isn't offered.
	Disk       func(ctx context.Context, bin string) (DiskLook, error)
	MakeFolder func(ctx context.Context, dir string) error
	// Place is where an app's own path is on this computer, and whether the
	// app is here at all, running or not.
	Place func(ctx context.Context, id, p string) (string, bool)
	// Swaps, when given, is what the releases homelab links best sent are
	// for, by infohash (best.go).
	Swaps map[string]Swap
	// Filed is the record of filing, for whether what was sent ever came;
	// nil takes it that it did.
	Filed *Filed
	// Moved are the grabs FileLinks asked to be filed, or found filed, for Jellyfin to look at.
	Moved []SentLink
	// Gone is the library's links TorBox no longer has, at the last check
	// (GoneAt), for homelab links best to renew.
	Gone   []string
	GoneAt time.Time

	// Docker, when given, stops an app for a step that writes its files.
	Docker *docker.Client
	// Stopped, when given, is the record it notes that app in meanwhile, so one
	// this never comes back to is started again (stopped.ForAJob).
	Stopped string

	// Log, when given, is the end of a container's log, for the cause of a
	// fault its app doesn't say (comicrequests.go). Never shown as it is.
	Log func(ctx context.Context, container string) string

	// One Apply waits for each app once: its key, or why it never answered.
	keys    map[string]string
	notUp   map[string]error
	retryIn time.Duration     // pause between attempts to save; 5s unless a test sets it
	fixes   map[string]string // a step's one-click fix, by its text (Link.Fix)
	// comicBack is until when Kapowarr may be away: a changed proxy restarts it (comicrequests.go).
	comicBack time.Time
	// needleToken is DroppedNeedle's sign-in for the run (droppedneedle.go).
	needleToken string
	// bookToken is ReadMeABook's (readmeabook.go).
	bookToken string
}

// Wireable are the apps wiring connects to each other (or explains how to
// connect). Calibre-Web isn't one: its step takes a mail account, no other app.
var Wireable = []string{"prowlarr", "sonarr", "radarr", "lidarr", "bazarr", "seerr", "qbittorrent", "sabnzbd", "flaresolverr", "decypharr", "droppedneedle", "readmeabook", "seerrng", "chaptarrng", "romarrng", "kapowarr"}

// New is a Wirer for the catalog apps running among containers.
func New(c *catalog.Catalog, containers []docker.Container, env map[string]string, home string) *Wirer {
	report := detect.Analyze(c, containers)
	running := func(id string) bool { st, _ := report.State(id); return st == detect.Running }
	apps := AppsFrom(c, running, env, home)
	followContainers(apps, report)
	for id, a := range apps {
		if _, m := report.State(id); m != nil {
			a.container = m.Container.Name
			apps[id] = a
		}
	}
	return &Wirer{Apps: apps, Env: env, Wait: 3 * time.Minute}
}

// followContainers corrects where Prowlarr is reached from where its
// container runs, when the engine says (HostConfig.NetworkMode). The
// setting (catalog.SearchThroughVPN) says where it should be, but a
// Prowlarr made before searching went through the VPN keeps its own
// network until it is made again: the other apps reach it at prowlarr, and
// its searches still leave from home. One left in the network of a Gluetun
// made again since has no network at all (Stale).
func followContainers(apps map[string]App, report *detect.Report) {
	if s, ok := apps[catalog.SolverApp]; ok {
		if _, m := report.State(catalog.SolverApp); m != nil && m.Container.NetworkMode != "" {
			s.Tunnel = strings.HasPrefix(m.Container.NetworkMode, "container:")
			apps[catalog.SolverApp] = s
		}
	}
	p, ok := apps[catalog.SearchApp]
	if !ok {
		return
	}
	_, m := report.State(catalog.SearchApp)
	if m == nil || m.Container.NetworkMode == "" {
		return
	}
	if p.Internal == "" {
		return
	}
	port := p.Internal[strings.LastIndex(p.Internal, ":")+1:]
	mode := m.Container.NetworkMode
	if !strings.HasPrefix(mode, "container:") {
		p.Internal, p.Tunnel = "http://"+catalog.SearchApp+":"+port, false
		apps[catalog.SearchApp] = p
		return
	}
	p.Internal, p.Tunnel = "http://"+catalog.VPNApp+":"+port, true
	if _, g := report.State(catalog.VPNApp); g != nil && g.Container.ID != "" && !strings.HasPrefix(g.Container.ID, strings.TrimPrefix(mode, "container:")) {
		p.Stale = "Prowlarr is still on the network of a VPN container that has since been replaced, so nothing can reach it. Start media automation again (homelab up, or Fix it on Home), then Connect apps."
	}
	apps[catalog.SearchApp] = p
}

// apiVersion is the API path of each *arr app.
var apiVersion = map[string]string{"sonarr": "v3", "radarr": "v3", "lidarr": "v1", "prowlarr": "v1", "chaptarrng": "v1"}

// clients are the apps Prowlarr and qBittorrent serve, with the Prowlarr
// application type for each.
var clients = []struct{ id, impl string }{{"sonarr", "Sonarr"}, {"radarr", "Radarr"}, {"lidarr", "Lidarr"}}

// AppsFrom describes the catalog apps for which running reports true.
func AppsFrom(c *catalog.Catalog, running func(id string) bool, env map[string]string, home string) map[string]App {
	lookup := compose.MapLookup(env)
	out := map[string]App{}
	for _, a := range c.Apps {
		if !running(a.ID) {
			continue
		}
		app := App{ID: a.ID, Name: a.Name(), URL: ports.AppWebURL(c, a, lookup)}
		host := a.ID
		if strings.HasPrefix(a.NetworkMode, "service:") {
			host = strings.TrimPrefix(a.NetworkMode, "service:")
		}
		if (a.ID == catalog.SearchApp || a.ID == catalog.SolverApp) && catalog.SearchThroughVPN(lookup) {
			host, app.Tunnel = catalog.VPNApp, true // compose/overlays/search-through-vpn.yaml
		}
		if p := a.WebContainerPort(lookup); p > 0 {
			app.Internal = "http://" + host + ":" + strconv.Itoa(p)
		}
		for _, v := range a.Volumes {
			// Seerr keeps its settings in /app/config, the *arr apps and Bazarr
			// in /config, Gluetun (its forwarded port) in /gluetun, Decypharr
			// in /app.
			// Decypharr keeps its own (its sign-in, auth.json) in /app.
			if r, err := v.Resolve(lookup, a.File.Dir, home); err == nil && r.Bind && (v.Target == "/config" || v.Target == "/app/config" || v.Target == "/gluetun" || (a.ID == "decypharr" && v.Target == "/app")) {
				app.ConfigDir = r.Source
			}
		}
		if a.ID == "decypharr" {
			app.Household = decypharrconf.Address(a, lookup)
		}
		out[a.ID] = app
	}
	return out
}

func (w *Wirer) has(ids ...string) bool {
	for _, id := range ids {
		if _, ok := w.Apps[id]; !ok {
			return false
		}
	}
	return true
}

func (w *Wirer) name(id string) string { return w.Apps[id].Name }

// step is one link and the work that makes it.
type step struct {
	text string
	do   func(context.Context) (state, detail string, err error)
}

func (w *Wirer) steps() []step {
	var out []step
	// With no ARR_PASSWORD (cleared by hand), each app keeps the login made in it.
	if w.Env["ARR_PASSWORD"] != "" {
		for _, id := range arrLoginApps {
			id := id
			if w.has(id) {
				out = append(out, step{w.name(id) + " signs in with the login in Sign-in details", func(ctx context.Context) (string, string, error) {
					return w.arrLogin(ctx, id)
				}})
			}
		}
	}
	for _, c := range clients {
		c := c
		if w.has("prowlarr", c.id) {
			out = append(out, step{"Prowlarr sends indexers to " + w.name(c.id), func(ctx context.Context) (string, string, error) {
				return w.prowlarrApp(ctx, c.id, c.impl)
			}})
		}
	}
	if w.has("prowlarr", "flaresolverr") {
		out = append(out, step{"FlareSolverr is set up in Prowlarr", w.flareSolverr})
	}
	if w.has("qbittorrent") {
		out = append(out, step{"qBittorrent stops sharing once a download is finished", w.qbitSharing})
		out = append(out, step{"qBittorrent takes the VPN's forwarded port by itself", w.qbitVPNPort})
	}
	for _, c := range clients {
		c := c
		if w.has("qbittorrent", c.id) {
			out = append(out, step{"qBittorrent is the download client for " + w.name(c.id), func(ctx context.Context) (string, string, error) {
				return w.downloadClient(ctx, c.id)
			}})
		}
	}
	out = append(out, w.decypharrSteps()...)
	if w.has("sabnzbd") {
		if w.Env["ARR_PASSWORD"] != "" {
			out = append(out, step{"SABnzbd signs in with the login in Sign-in details", w.sabLogin})
		}
		out = append(out, step{"SABnzbd keeps downloads in /downloads, by app", w.sabSetUp})
		out = append(out, step{"SABnzbd downloads from your Usenet server", w.sabServer})
	}
	for _, c := range clients {
		c := c
		if w.has("sabnzbd", c.id) {
			out = append(out, step{"SABnzbd is the download client for " + w.name(c.id), func(ctx context.Context) (string, string, error) {
				return w.sabClient(ctx, c.id)
			}})
		}
	}
	if d := w.torrentDelay(); d > 0 {
		for _, id := range delayApps {
			id := id
			if !w.has("sabnzbd", id) {
				continue
			}
			// No Usenet server yet: waiting for Usenet only delays every grab
			// (the owner, Dec 17), so the wait comes once one is set.
			if !w.usenetServer() {
				out = append(out, step{w.name(id) + " takes a torrent at once until there's a Usenet server", func(ctx context.Context) (string, string, error) {
					return w.noUsenetWait(ctx, id)
				}})
				continue
			}
			out = append(out, step{fmt.Sprintf("%s waits %d minutes for Usenet before taking a torrent", w.name(id), d), func(ctx context.Context) (string, string, error) {
				return w.usenetFirst(ctx, id)
			}})
		}
	}
	for _, l := range libraries {
		l := l
		if w.has(l.id) {
			out = append(out, step{w.name(l.id) + " keeps its library in " + l.path, func(ctx context.Context) (string, string, error) {
				return w.rootFolder(ctx, l.id, l.path, l.name)
			}})
		}
	}
	// Downloads stop before the drive fills: each refuses an import that
	// would leave less than the minimum free (0 leaves the apps' own).
	if gb := ImportMinimumGB(w.Env); gb > 0 {
		for _, c := range clients {
			id := c.id
			if w.has(id) {
				out = append(out, step{fmt.Sprintf("%s stops importing with under %d GB free on the drive", w.name(id), gb), func(ctx context.Context) (string, string, error) {
					return w.importMinimum(ctx, id)
				}})
			}
		}
	}
	for _, l := range libraries[:2] { // Sonarr and Radarr: before Seerr, which asks for the profile
		l := l
		if w.has(l.id) {
			out = append(out, step{w.name(l.id) + " downloads " + QualityFor(w.Env).Words, func(ctx context.Context) (string, string, error) {
				return w.quality(ctx, l.id)
			}})
		}
	}
	for _, l := range libraries[:2] { // Sonarr and Radarr, after their profile is made
		l := l
		if w.has(l.id) {
			out = append(out, step{w.name(l.id) + " skips foreign dubs with no English", func(ctx context.Context) (string, string, error) {
				return w.noDubs(ctx, l.id)
			}})
		}
	}
	out = append(out, w.tidyFilingSteps()...)
	for _, l := range libraries[:2] { // Sonarr and Radarr
		l := l
		if w.has("bazarr", l.id) {
			out = append(out, step{"Bazarr fetches subtitles for " + w.name(l.id), func(ctx context.Context) (string, string, error) {
				return w.bazarr(ctx, l.id)
			}})
		}
	}
	if w.has("bazarr") {
		out = append(out, step{"Bazarr doesn't report to its maker", w.bazarrQuiet})
	}
	if w.has("seerr") {
		out = append(out, step{w.name("seerr") + " signs in to Jellyfin", w.seerrSetup})
	}
	out = append(out, w.needleSteps()...)
	out = append(out, w.bookSteps()...)
	out = append(out, w.bookRequestSteps()...)
	out = append(out, w.gameSteps()...)
	out = append(out, w.comicSteps()...)
	if _, set, _ := calibre.MailFrom(w.Env); set && w.has(calibre.Service) {
		out = append(out, step{w.name(calibre.Service) + " sends to Kindle from your mail account", w.kindleMail})
	}
	for _, l := range libraries[:2] {
		l := l
		if w.has("seerr", l.id) {
			out = append(out, step{"Seerr sends requests to " + w.name(l.id), func(ctx context.Context) (string, string, error) {
				return w.seerr(ctx, l.id, l.path)
			}})
		}
	}
	return out
}

// Plan lists the links for the running apps without changing anything.
func (w *Wirer) Plan() []Link {
	links := []Link{}
	for _, s := range w.steps() {
		l := Link{Text: s.text, State: "planned"}
		w.describe(&l)
		links = append(links, l)
	}
	return links
}

// Apply makes each link, reporting each one as it finishes.
func (w *Wirer) Apply(ctx context.Context, progress func(Link)) []Link {
	w.keys, w.notUp, w.needleToken, w.bookToken = map[string]string{}, map[string]error{}, "", ""
	w.comicBack = time.Time{}
	defer func() { w.JellyfinAdmin = nil }() // used by every sign-in of this run, then forgotten
	links := []Link{}
	failedWith := map[string]string{} // each app's first failure, by app
	for _, s := range w.steps() {
		state, detail, err := s.do(ctx)
		l := Link{Text: s.text, State: state, Detail: detail}
		w.describe(&l)
		var refused *qbitRefused
		switch {
		case errors.As(err, &refused):
			l.State, l.Detail, l.Fix = "failed", refused.why, refused.fix
		case err != nil:
			l.State, l.Detail = "failed", err.Error()
		case state == "manual":
			l.Fix = w.fixes[s.text]
		}
		if l.State == "failed" {
			// The same cause as an earlier link of its app, or the sign-in that link failed: blocked by it.
			if first, ok := failedWith[l.App]; errors.Is(err, errNeedleNoSession) || errors.Is(err, errBookNoSession) || ok && l.App != "" && first == l.Detail {
				l.Blocked = true
			} else if l.App != "" {
				failedWith[l.App] = l.Detail
			}
		}
		if l.State == "failed" || l.State == "manual" {
			l.Settings = signInSettings(l)
			if l.State == "manual" && l.Fix == "" {
				l.Open = w.Apps[l.App].URL
			}
		}
		if progress != nil {
			progress(l)
		}
		links = append(links, l)
	}
	return links
}

var apiKeyRe = regexp.MustCompile(`<ApiKey>([^<]+)</ApiKey>`)

// apiKey reads an *arr app's key from its config.xml: "" while it has none
// yet, and an error only for one that is a link out of the app's folder.
func (w *Wirer) apiKey(id string) (string, error) {
	data, err := lockedfile.ReadIn(w.Apps[id].ConfigDir, "config.xml")
	if m := apiKeyRe.FindSubmatch(data); m != nil {
		return string(m[1]), nil
	}
	return "", w.elsewhere(id, err)
}

// elsewhere is err, in id's name, when it says that a file of the app's is a
// link out of its folder: waiting for the app wouldn't help. Else nil.
func (w *Wirer) elsewhere(id string, err error) error {
	if !lockedfile.LeadsOut(err) {
		return nil
	}
	return fmt.Errorf("%s's key can't be used: %w", w.name(id), err)
}

// ready waits until an *arr app has written its key and its API answers.
// The answer is kept for the rest of the run, so an app that is down costs
// one wait, not one per link.
func (w *Wirer) ready(ctx context.Context, id string) (string, error) {
	if key, ok := w.keys[id]; ok {
		return key, nil
	}
	if err, ok := w.notUp[id]; ok {
		return "", err
	}
	if why := w.Apps[id].Stale; why != "" {
		return "", errors.New(why) // waiting wouldn't help
	}
	deadline := time.Now().Add(w.Wait)
	last := fmt.Errorf("no API key in %s yet", filepath.Join(w.Apps[id].ConfigDir, "config.xml"))
	for {
		key, err := w.apiKey(id)
		if err != nil {
			return "", err
		}
		if key != "" {
			err := w.call(ctx, id, key, http.MethodGet, "system/status", nil, nil)
			if err == nil {
				if w.keys != nil {
					w.keys[id] = key
				}
				return key, nil
			}
			last = err
		}
		left := time.Until(deadline)
		if left <= 0 {
			err := fmt.Errorf("%s did not answer within %s (%v)", w.name(id), w.Wait, last)
			if w.notUp != nil {
				w.notUp[id] = err
			}
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(min(left, 2*time.Second)):
		}
	}
}

// call sends one API request to an *arr app and decodes the reply into out.
func (w *Wirer) call(ctx context.Context, id, key, method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		r = bytes.NewReader(data)
	}
	url := strings.TrimRight(w.Apps[id].URL, "/") + "/api/" + apiVersion[id] + "/" + path
	req, err := http.NewRequestWithContext(ctx, method, url, r)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", key)
	req.Header.Set("Content-Type", "application/json")
	client := w.HTTP
	if client == nil {
		// Saving a FlareSolverr proxy makes Prowlarr test it through a
		// headless browser, which takes up to a minute.
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if resp.StatusCode/100 != 2 {
		return &statusError{msg: refusal(w.name(id), resp.Status, data), code: resp.StatusCode}
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

type resource = map[string]any

// fromSchema returns the app's template for an implementation, with the
// given fields set.
func (w *Wirer) fromSchema(ctx context.Context, id, key, kind, impl string, fields map[string]any) (resource, error) {
	var schema []resource
	if err := w.call(ctx, id, key, http.MethodGet, kind+"/schema", nil, &schema); err != nil {
		return nil, err
	}
	for _, r := range schema {
		if r["implementation"] != impl {
			continue
		}
		list, _ := r["fields"].([]any)
		for name, v := range fields {
			found := false
			for _, f := range list {
				if m, ok := f.(map[string]any); ok && m["name"] == name {
					m["value"], found = v, true
				}
			}
			if !found {
				return nil, fmt.Errorf("%s's %s template has no %s field", w.name(id), impl, name)
			}
		}
		return r, nil
	}
	return nil, fmt.Errorf("%s has no %s %s", w.name(id), impl, kind)
}

// existing returns the app's resource of kind with the given
// implementation, if it has one.
func (w *Wirer) existing(ctx context.Context, id, key, kind, impl string) (resource, error) {
	return w.existingWhere(ctx, id, key, kind, implIs(impl))
}

// existingWhere is the app's first resource of kind that match picks.
func (w *Wirer) existingWhere(ctx context.Context, id, key, kind string, match func(resource) bool) (resource, error) {
	var list []resource
	if err := w.call(ctx, id, key, http.MethodGet, kind, nil, &list); err != nil {
		return nil, err
	}
	for _, r := range list {
		if match(r) {
			return r, nil
		}
	}
	return nil, nil
}

func implIs(impl string) func(resource) bool {
	return func(r resource) bool { return r["implementation"] == impl }
}

// ensure makes sure the app has a resource of kind for impl whose fields
// match want: it creates one from the template (create), or, when one exists
// with other values (an address typed by hand, an earlier setup), corrects
// those fields. Saving makes the app test the connection, which fails while
// the other app is still starting, so a refused save is retried for two
// minutes, checking first that it did not go through.
func (w *Wirer) ensure(ctx context.Context, id, key, kind, impl string, want map[string]any, create func() (resource, error)) (string, string, error) {
	return w.ensureWhere(ctx, id, key, kind, implIs(impl), want, create)
}

// ensureWhere is ensure for the resource match picks: Decypharr and
// qBittorrent are both QBittorrent download clients (decypharr.go).
func (w *Wirer) ensureWhere(ctx context.Context, id, key, kind string, match func(resource) bool, want map[string]any, create func() (resource, error)) (string, string, error) {
	cur, err := w.existingWhere(ctx, id, key, kind, match)
	if err != nil {
		return "", "", err
	}
	var body resource
	method, path, state, detail := http.MethodPost, kind, "done", ""
	if cur != nil {
		var wrong, hidden []string
		for name, v := range want {
			if hiddenValue(fieldValue(cur, name)) {
				hidden = append(hidden, name)
				continue
			}
			if fmt.Sprint(fieldValue(cur, name)) != fmt.Sprint(v) {
				wrong = append(wrong, name)
				setField(cur, name, v)
			}
		}
		// The apps read a saved key back as ********, so it can't be
		// compared: their own connection test (the page's Test button,
		// which uses the saved key) says whether it works.
		if len(wrong) == 0 && len(hidden) > 0 && w.call(ctx, id, key, http.MethodPost, kind+"/test", cur, nil) != nil {
			wrong = append(wrong, hidden...)
		}
		if len(wrong) == 0 {
			return "already", "", nil
		}
		for _, name := range hidden {
			setField(cur, name, want[name])
		}
		sort.Strings(wrong)
		body, method, path = cur, http.MethodPut, fmt.Sprintf("%s/%v", kind, cur["id"])
		detail = "corrected " + strings.Join(wrong, ", ")
	} else if body, err = create(); err != nil {
		return "", "", err
	}
	retry := w.retryIn
	if retry == 0 {
		retry = 5 * time.Second
	}
	deadline := time.Now().Add(2 * time.Minute)
	for {
		err = w.call(ctx, id, key, method, path, body, nil)
		if err == nil {
			return state, detail, nil
		}
		if method == http.MethodPost {
			if r, _ := w.existingWhere(ctx, id, key, kind, match); r != nil {
				return state, detail, nil // saved after all (the reply timed out)
			}
		}
		if time.Now().After(deadline) {
			return "", "", err
		}
		select {
		case <-ctx.Done():
			return "", "", ctx.Err()
		case <-time.After(retry):
		}
	}
}

// hiddenValue is a secret as the *arr apps read it back: asterisks.
func hiddenValue(v any) bool {
	s, ok := v.(string)
	return ok && s != "" && strings.Trim(s, "*") == ""
}

func fieldValue(r resource, name string) any {
	list, _ := r["fields"].([]any)
	for _, f := range list {
		if m, ok := f.(map[string]any); ok && m["name"] == name {
			return m["value"]
		}
	}
	return nil
}

func setField(r resource, name string, v any) {
	list, _ := r["fields"].([]any)
	for _, f := range list {
		if m, ok := f.(map[string]any); ok && m["name"] == name {
			m["value"] = v
		}
	}
}

func (w *Wirer) prowlarrApp(ctx context.Context, client, impl string) (string, string, error) {
	pkey, err := w.ready(ctx, "prowlarr")
	if err != nil {
		return "", "", err
	}
	ckey, err := w.ready(ctx, client)
	if err != nil {
		return "", "", err
	}
	addresses := map[string]any{"prowlarrUrl": w.Apps["prowlarr"].Internal, "baseUrl": w.Apps[client].Internal}
	return w.ensure(ctx, "prowlarr", pkey, "applications", impl, addresses, func() (resource, error) {
		r, err := w.fromSchema(ctx, "prowlarr", pkey, "applications", impl, map[string]any{
			"prowlarrUrl": addresses["prowlarrUrl"], "baseUrl": addresses["baseUrl"], "apiKey": ckey,
		})
		if err == nil {
			r["name"], r["syncLevel"] = w.name(client), "fullSync"
		}
		return r, err
	})
}

// solverFor is where app reaches FlareSolverr: beside it when both live in Gluetun's network.
func (w *Wirer) solverFor(app string) string {
	host := catalog.SolverApp
	if w.Apps[catalog.SolverApp].Tunnel {
		if host = catalog.VPNApp; w.Apps[app].Tunnel {
			host = "localhost"
		}
	}
	return "http://" + host + ":8191"
}

func (w *Wirer) flareSolverr(ctx context.Context) (string, string, error) {
	key, err := w.ready(ctx, "prowlarr")
	if err != nil {
		return "", "", err
	}
	const tip = "add the flaresolverr tag to indexers behind Cloudflare"
	host := map[string]any{"host": w.solverFor("prowlarr") + "/"}
	state, detail, err := w.ensure(ctx, "prowlarr", key, "indexerProxy", "FlareSolverr", host, func() (resource, error) {
		var tag struct {
			ID int `json:"id"`
		}
		if err := w.call(ctx, "prowlarr", key, http.MethodPost, "tag", map[string]any{"label": "flaresolverr"}, &tag); err != nil {
			return nil, err
		}
		r, err := w.fromSchema(ctx, "prowlarr", key, "indexerProxy", "FlareSolverr", host)
		if err == nil {
			r["name"], r["tags"] = "FlareSolverr", []int{tag.ID}
		}
		return r, err
	})
	if detail == "" {
		detail = tip
	}
	return state, detail, err
}

func (w *Wirer) downloadClient(ctx context.Context, client string) (string, string, error) {
	key, err := w.ready(ctx, client)
	if err != nil {
		return "", "", err
	}
	host, port := "qbittorrent", 8082
	if u := w.Apps["qbittorrent"].Internal; u != "" {
		hp := strings.TrimPrefix(u, "http://")
		if i := strings.LastIndex(hp, ":"); i > 0 {
			host = hp[:i]
			port, _ = strconv.Atoi(hp[i+1:])
		}
	}
	address := map[string]any{"host": host, "port": port}
	if cur, err := w.existingWhere(ctx, client, key, "downloadclient", isQbit); err != nil || cur != nil {
		if err != nil {
			return "", "", err
		}
		return w.ensureWhere(ctx, client, key, "downloadclient", isQbit, address, nil)
	}
	password := w.Env["QBITTORRENT_PASSWORD"]
	if password == "" {
		return "manual", qbitSignInHelp, nil
	}
	user := w.Env["QBITTORRENT_USER"]
	if user == "" {
		user = "admin"
	}
	return w.ensureWhere(ctx, client, key, "downloadclient", isQbit, address, func() (resource, error) {
		r, err := w.fromSchema(ctx, client, key, "downloadclient", "QBittorrent", map[string]any{
			"host": host, "port": port, "username": user, "password": password,
		})
		if err == nil {
			r["name"], r["enable"] = "qBittorrent", true
			// Each app's downloads in their own folder, /downloads/<category>.
			if f, ok := categoryField[client]; ok {
				setField(r, f.name, f.value)
			}
			if client == bookArr { // a field for each kind; both in the one folder it clears itself
				setField(r, "ebookCategory", ChaptarrRaw)
				setField(r, "audiobookCategory", ChaptarrRaw)
			}
		}
		return r, err
	})
}

// categoryField is the qBittorrent category each app files its downloads
// under, by the name of the field in its download-client template.
var categoryField = map[string]struct{ name, value string }{
	"sonarr": {"tvCategory", "tv"},
	"radarr": {"movieCategory", "movies"},
	"lidarr": {"musicCategory", "music"},
}
