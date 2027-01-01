// Package linkscmd is homelab links (cmd/homelab): how Decypharr's link
// files stand (internal/links). It only reads.
package linkscmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Cmd runs homelab links on a homelab.
type Cmd struct {
	*cli.Homelab
	// Jobs puts the background jobs the settings ask for there, and takes away those they don't (jobscmd's Optional);
	// Addresses gives what runs its address on the domain or the tailnet, and takes those turned off away.
	Jobs      func() error
	Addresses func(ctx context.Context) error
}

// Data is homelab links --json's data: whether the homelab runs Decypharr,
// and its links when it does (a versioned contract: add fields only).
type Data struct {
	Installed bool          `json:"installed"`
	Links     *links.Status `json:"links,omitempty"`
	Player    *links.Player `json:"player,omitempty"`
}

// Links is homelab links [--json], and homelab links check [--apply]. Only
// the homelab's own Decypharr is asked: one started elsewhere isn't the
// homelab's to read.
func (h *Cmd) Links(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "check" {
		return h.check(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == "file" {
		return h.file(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == "best" {
		return h.best(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == "space" {
		return h.space(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == "play" {
		return h.play(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == "stream" {
		return h.streamSwitch(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == "serve" {
		return h.serve(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == "unstick" {
		return h.unstick(ctx, args[1:])
	}
	fs := cli.NewFlags("links")
	asJSON := fs.Bool("json", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	d, err := h.gather(ctx)
	if err != nil {
		return err
	}
	if *asJSON || h.UI.JSON {
		cli.Emit(h.UI, "links", d)
		return nil
	}
	if !d.Installed {
		h.UI.Println("Decypharr isn't running in the homelab.")
		return nil
	}
	st := d.Links
	if !st.Reached {
		h.UI.Warn("%s", st.Problem)
		return nil
	}
	rows := [][]string{
		{"Playing", strconv.Itoa(st.Playing)},
		{"Broken", strconv.Itoa(st.Broken)},
		{"Fetching again", strconv.Itoa(st.Refetching)},
		{"On their way", strconv.Itoa(st.Fetching)},
		{"Failed", strconv.Itoa(st.Failed)},
	}
	h.UI.Table([]string{"Links", st.Words}, rows)
	switch {
	case !st.CheckOn:
		h.UI.Warn("The weekly check needs the TorBox key and Decypharr's sign-in token in Sign-in details.")
	case st.Held != "":
		h.UI.Warn("The last check fetched none again: %s.", st.Held)
	case st.CheckedAt != nil:
		h.UI.Info("Last checked %s.", st.CheckedAt.Local().Format("Mon Jan 2, 15:04"))
	}
	return nil
}

// wirer reaches the homelab's running apps.
func (h *Cmd) wirer(ctx context.Context) (*wiring.Wirer, error) {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	w := wiring.New(h.Catalog, containers, h.EnvMap(), home)
	w.Wait = 30 * time.Second
	w.Place = h.place(containers)
	return w, nil
}

// decypharr is the homelab's own Decypharr, if it runs.
func (h *Cmd) decypharr(ctx context.Context) (wiring.App, bool, error) {
	w, err := h.wirer(ctx)
	if err != nil {
		return wiring.App{}, false, err
	}
	a, ok := w.Apps["decypharr"]
	return a, ok, nil
}

// libraryImage reads the library's link files; it is adopt's copy image.
const libraryImage = "alpine:3.20"

// libraryFolder is where each app keeps its library, as the catalog mounts
// it (and RefetchLinks knows it).
var libraryFolder = map[string]string{"sonarr": "/tv", "radarr": "/movies"}

// library is every link file in Sonarr's and Radarr's library folders.
// They are read in a throwaway container with the folders mounted
// read-only where the apps see them, so the paths are the apps' own, and
// so a scheduled job needn't be allowed to read the drive (macOS keeps
// launchd jobs out of external drives; Docker is already allowed).
func (h *Cmd) library(ctx context.Context) ([]links.LinkFile, error) {
	out, err := h.readLibrary(ctx)
	return links.ParseLibrary(out), err
}

// readLibrary is ReadLibraryScript's output for those folders.
func (h *Cmd) readLibrary(ctx context.Context) ([]byte, error) {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	report := detect.Analyze(h.Catalog, containers)
	args := []string{"run", "--rm", "--network", "none"}
	var dirs []string
	for _, id := range []string{"sonarr", "radarr"} {
		st, m := report.State(id)
		// One that rests (TIDY_ARR_REST) says its folders too: the check runs
		// at 05:00, when they mostly do.
		if (st != detect.Running && st != detect.Stopped) || m == nil {
			continue
		}
		for _, mt := range m.Container.Mounts {
			if mt.Type == "bind" && mt.Target == libraryFolder[id] {
				args = append(args, "--mount", "type=bind,src="+mt.Source+",dst="+mt.Target+",readonly")
				dirs = append(dirs, mt.Target)
			}
		}
	}
	if len(dirs) == 0 {
		return nil, nil
	}
	args = append(append(args, libraryImage, "sh", "-c", links.ReadLibraryScript, "sh"), dirs...)
	out, err := client.Runner.Output(ctx, client.Bin, args...)
	if err != nil {
		return nil, fmt.Errorf("couldn't read the library's link files: %w", err)
	}
	return out, nil
}

// folder is a grab's links by their path, read as the library's are, in a
// throwaway container with the downloads mounted read-only where Radarr
// (or Sonarr) sees them.
func (h *Cmd) folder(ctx context.Context, folder string) (map[string]string, error) {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	report := detect.Analyze(h.Catalog, containers)
	var mounts []docker.Mount
	for _, id := range []string{"radarr", "sonarr"} {
		if st, m := report.State(id); st == detect.Running && m != nil {
			mounts = append(mounts, m.Container.Mounts...)
		}
	}
	for _, mt := range mounts {
		if mt.Type != "bind" || !strings.HasPrefix(folder, mt.Target+"/") {
			continue
		}
		out, err := client.Runner.Output(ctx, client.Bin, "run", "--rm", "--network", "none",
			"--mount", "type=bind,src="+mt.Source+",dst="+mt.Target+",readonly", libraryImage, "sh", "-c", `[ -d "$1" ] || exit 0; `+links.ReadLibraryScript, "sh", folder)
		if err != nil {
			return nil, fmt.Errorf("couldn't read a download's link files: %w", err)
		}
		return links.ParseFolder(out, folder), nil
	}
	return nil, errors.New("Radarr and Sonarr don't see Decypharr's link folder")
}

// copyLink copies a link beside itself, inside Sonarr's container, never
// over another file.
func (h *Cmd) copyLink(ctx context.Context, from, to string) error {
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	st, m := detect.Analyze(h.Catalog, containers).State("sonarr")
	if st != detect.Running || m == nil {
		return errors.New("Sonarr isn't running")
	}
	if _, err := client.Exec(ctx, m.Container.Name, "sh", "-c", `[ -e "$2" ] || cp -p "$1" "$2"`, "sh", from, to); err != nil {
		return fmt.Errorf("couldn't name a link by its episode: %w", err)
	}
	return nil
}

func (h *Cmd) gather(ctx context.Context) (Data, error) {
	a, ok, err := h.decypharr(ctx)
	if err != nil || !ok {
		return Data{Installed: false}, err
	}
	env := h.EnvMap()
	rctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	token := decypharrconf.Token(a.ConfigDir, env["DECYPHARR_API_TOKEN"])
	checkOn := token != "" && env["TORBOX_API_KEY"] != ""
	st := links.Read(rctx, nil, a.URL, token, links.LoadReport(links.CheckPath(h.Root)), checkOn, links.NextCheck(time.Now(), wiring.LoadBest(wiring.BestPath(h.Root)).On))
	if set, err := decypharrconf.ReadLinks(a.ConfigDir); err == nil && !set.Checked {
		st.Unprotected = loadSigned(h.Root).keptOff()
	}
	d := Data{Installed: true, Links: &st}
	// Unread (the drive is away), the rest is still said.
	if p, err := h.streamData(ctx); err == nil {
		d.Player = &p
	}
	return d, nil
}

// TorBoxAPI is where the check asks TorBox; a test points it elsewhere.
var TorBoxAPI = links.TorBoxAPI

// check is homelab links check [--apply]: compare the library's link files
// with TorBox's list; with --apply, keep the result and have Sonarr and
// Radarr fetch again a few releases TorBox dropped, holding back when
// TorBox looks in trouble.
func (h *Cmd) check(ctx context.Context, args []string) error {
	fs := cli.NewFlags("links check")
	apply := cli.ApplyFlag(fs)
	most := fs.Int("max", links.Max, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	if *most < 1 {
		return fmt.Errorf("--max is how many to fetch again in this run, 1 or more, not %d", *most)
	}
	w, err := h.wirer(ctx)
	if err != nil {
		return err
	}
	if _, ok := w.Apps["decypharr"]; !ok {
		h.UI.Println("Decypharr isn't running in the homelab: nothing to check.")
		return nil
	}
	env := h.EnvMap()
	if env["TORBOX_API_KEY"] == "" {
		return errors.New("no TorBox key in Sign-in details")
	}
	library, err := h.library(ctx)
	if err != nil {
		if *apply {
			h.Alert(ctx, cli.DigestTopic, notify.Message{Kind: notify.KindLibrary, Title: "Homelab: links not checked", Body: err.Error(), Priority: 3, Tags: []string{"link"}})
		}
		return err
	}
	refetch := func(ctx context.Context, files []links.LinkFile) (int, error) {
		// Resting, neither app could: they are up again for this.
		(&mediacmd.Cmd{Homelab: h.Homelab}).UseArr(ctx, func(s string) { h.UI.Info("%s", s) })
		w, err := h.wirer(ctx)
		if err != nil {
			return 0, err
		}
		w.Wait = 2 * time.Minute
		return w.RefetchLinks(ctx, files)
	}
	// --max raises how many one run fetches again; the guard holds whatever it is.
	c := links.Checker{Library: library, TorBox: TorBoxAPI, TorBoxKey: env["TORBOX_API_KEY"], Max: *most, Refetch: refetch, Renew: wiring.LoadBest(wiring.BestPath(h.Root)).On}
	r, err := c.Check(ctx, *apply)
	if err != nil {
		if *apply {
			h.Alert(ctx, cli.DigestTopic, notify.Message{Kind: notify.KindLibrary, Title: "Homelab: links not checked", Body: err.Error(), Priority: 3, Tags: []string{"link"}})
		}
		return err
	}
	if h.UI.JSON {
		cli.Emit(h.UI, "links-check", r)
	} else {
		h.UI.Table([]string{"Links", strconv.Itoa(r.Links)}, [][]string{
			{"Playing", strconv.Itoa(r.Playing)}, {"Broken", strconv.Itoa(r.Broken)}, {"Fetched again", strconv.Itoa(r.Refetched)},
		})
		if r.Held != "" {
			h.UI.Warn("None fetched again: %s.", r.Held)
		}
	}
	if !*apply {
		if r.Broken > 0 && r.Held == "" {
			h.UI.Info("Preview only: --apply has Sonarr and Radarr fetch again up to %d.", links.Max)
		}
		return nil
	}
	if err := links.SaveReport(links.CheckPath(h.Root), r); err != nil {
		return err
	}
	signAgain(h.Root)
	switch {
	case r.Held != "":
		h.Alert(ctx, cli.DigestTopic, notify.Message{Kind: notify.KindLibrary, Title: "Homelab: link check held back", Body: fmt.Sprintf("%d links look gone from TorBox; none fetched again (%s).", r.Broken, r.Held), Priority: 4, Tags: []string{"link"}})
	case len(r.Gone) > 0: // links best renews them, a few an hour
	case r.Broken > r.Refetched:
		h.Alert(ctx, cli.DigestTopic, notify.Message{Kind: notify.KindLibrary, Title: "Homelab: links broken", Body: fmt.Sprintf("%d no longer in TorBox; %d being fetched again, the rest next week.", r.Broken, r.Refetched), Priority: 3, Tags: []string{"link"}})
	}
	return nil
}

// file is homelab links file: Sonarr and Radarr file each of Decypharr's
// finished grabs not yet filed (wiring.FileLinks). The agent runs it every
// few minutes; quiet when there's nothing to do.
func (h *Cmd) file(ctx context.Context, args []string) error {
	fs := cli.NewFlags("links file")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	w := wiring.New(h.Catalog, containers, h.EnvMap(), home)
	w.Wait = 20 * time.Second
	w.Links, w.CopyLink, w.Disk = h.folder, h.copyLink, h.disk
	if err := h.signLinks(ctx, w, time.Now()); err != nil {
		h.warn("%v", err) // what's asked for is still filed
	}
	b := wiring.LoadBest(wiring.BestPath(h.Root))
	w.Swaps = b.Swaps
	if !b.On { // turned off while Seerr couldn't be told
		if err := h.steerSeerr(ctx, w, &b, false); err != nil {
			h.UI.Warn("Seerr: %v", err)
		}
	}
	path := wiring.FiledPath(h.Root)
	f := wiring.LoadFiled(path)
	r, err := w.FileLinks(ctx, &f, time.Now())
	if serr := wiring.SaveFiled(path, f); serr != nil && err == nil {
		err = serr
	}
	if len(w.Moved) > 0 && ctx.Err() == nil {
		if terr := h.tellJellyfin(ctx, w, w.Moved); terr != nil {
			h.warn("%v", terr)
		}
	}
	if err != nil {
		return err
	}
	switch {
	case h.UI.JSON:
		cli.Emit(h.UI, "links-file", r)
	case r.Asked+r.Filed+r.GaveUp > 0:
		h.UI.Info("Links: %d filed, %d asked to be filed, %d left to Sonarr's or Radarr's Activity.", r.Filed, r.Asked, r.GaveUp)
	}
	return nil
}
