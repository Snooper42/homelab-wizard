package linkscmd

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// ArrivalCheckName is the watchdog's check that what is requested arrives; TorBoxKeyCheck is the key it needs, named as
// the other saved keys are.
const (
	ArrivalCheckName = "requests arriving"
	TorBoxKeyCheck   = "saved key (TorBox key)"
)

const (
	// restartAgain is how often Decypharr is restarted by itself for this.
	restartAgain = 24 * time.Hour
	// afterRestart is how long what was asked for has to arrive once Decypharr was restarted: it is sent again within
	// half an hour, then filed.
	afterRestart = 90 * time.Minute
)

// arrivals is kept in data/links-stuck.json while nothing arrives.
type arrivals struct {
	Restarted time.Time `json:"restarted"`
	Refused   bool      `json:"refused,omitempty"` // TorBox turned the key down, and that was said
}

func arrivalsPath(root string) string { return filepath.Join(root, "data", "links-stuck.json") }

func loadArrivals(root string) (a arrivals) {
	if b, err := lockedfile.Read(arrivalsPath(root)); err == nil {
		_ = json.Unmarshal(b, &a)
	}
	return a
}

func (a arrivals) save(root string) error {
	data, _ := json.Marshal(a)
	return lockedfile.Write(arrivalsPath(root), append(data, '\n'), 0o600)
}

// ArrivalCheck fails when films and shows are asked for, sent to Decypharr again and again, and nothing at all comes
// (the owner, Dec 26: sixteen requests sat at Processing for days, and nothing said so). With repair, Decypharr is
// restarted first, once a day, and has a while to catch up; only then is it said. A key TorBox refuses is said at once.
// With no search site to ask, nothing is found to send: the same line, and the same Fix, which tests them.
func (h *Cmd) ArrivalCheck(ctx context.Context, report *detect.Report, env map[string]string, repair bool, now time.Time) []health.Result {
	out := h.sentCheck(ctx, report, env, repair, now)
	said, known := h.sitesCheck(ctx, report, repair, now)
	if !known {
		return out
	}
	if len(out) == 0 {
		out = []health.Result{{Name: ArrivalCheckName, Status: 200}}
	}
	if said != "" && out[0].Err == nil {
		out[0].Err = errors.New(said)
	}
	return out
}

// sentCheck is ArrivalCheck for what was found and sent.
func (h *Cmd) sentCheck(ctx context.Context, report *detect.Report, env map[string]string, repair bool, now time.Time) []health.Result {
	b := wiring.LoadBest(wiring.BestPath(h.Root))
	if _, ok := cli.RunningContainer(report, "decypharr"); !ok || !b.On || env["TORBOX_API_KEY"] == "" {
		return nil
	}
	ok, key := health.Result{Name: ArrivalCheckName, Status: 200}, health.Result{Name: TorBoxKeyCheck, Status: 200}
	kept := loadArrivals(h.Root)
	both := func() []health.Result {
		if kept.Refused { // it was failing, so it is told either way
			return []health.Result{ok, key}
		}
		return []health.Result{ok}
	}
	n := b.NotArriving(wiring.LoadFiled(wiring.FiledPath(h.Root)), now)
	if n == 0 {
		_ = os.Remove(arrivalsPath(h.Root))
		return both()
	}
	if err := h.torboxAnswers(ctx, env); errors.Is(err, links.ErrKey) {
		kept.Refused, key.Err = true, err
		if err := kept.save(h.Root); err != nil {
			h.UI.Warn("could not keep what TorBox said: %v", err)
		}
		return both()
	} else if err != nil {
		return nil // TorBox is away: nothing here to put right
	}
	if repair && now.Sub(kept.Restarted) >= restartAgain {
		playing, known := h.playing(ctx, env)
		if playing || h.JobRunning() {
			return both() // a restart would stop the film: the next look, once it ends
		}
		if !known {
			h.UI.Info("Decypharr is not restarted by itself: Jellyfin doesn't say whether something plays")
		} else if err := h.restartDecypharr(ctx, now); err != nil {
			h.UI.Warn("could not restart Decypharr: %v", err)
		} else {
			kept.Restarted = now
		}
	}
	if now.Sub(kept.Restarted) >= afterRestart {
		ok.Err = fmt.Errorf("%d asked for, and nothing arrives from Decypharr", n)
	}
	return both()
}

// playing is whether somebody watches or listens now, as Jellyfin says (Infuse plays through it too); known is false
// when it can't be asked.
func (h *Cmd) playing(ctx context.Context, env map[string]string) (yes, known bool) {
	key := strings.TrimSpace(env["JELLYFIN_API_KEY"])
	if key == "" {
		return false, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost:"+cmp.Or(env["JELLYFIN_PORT"], "8096")+"/Sessions", nil)
	if err != nil {
		return false, false
	}
	req.Header.Set("Authorization", `MediaBrowser Token="`+key+`"`)
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req) // #nosec G704 -- this computer's own Jellyfin
	if err != nil {
		return false, false
	}
	defer resp.Body.Close()
	var sessions []struct {
		NowPlayingItem *struct{} `json:"NowPlayingItem"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&sessions) != nil {
		return false, false
	}
	for _, s := range sessions {
		yes = yes || s.NowPlayingItem != nil
	}
	return yes, true
}

// Playing is whether something plays now, as far as Jellyfin says, for another part that would restart what plays it.
func (h *Cmd) Playing(ctx context.Context, env map[string]string) bool {
	yes, _ := h.playing(ctx, env)
	return yes
}

// torboxAnswers asks TorBox one small question with the saved key.
func (h *Cmd) torboxAnswers(ctx context.Context, env map[string]string) error {
	_, err := links.Checker{TorBox: TorBoxAPI, TorBoxKey: env["TORBOX_API_KEY"]}.Cached(ctx, []string{strings.Repeat("0", 40)})
	return err
}

func (h *Cmd) restartDecypharr(ctx context.Context, now time.Time) error {
	a, ok := h.Catalog.Get("decypharr")
	if !ok {
		return errors.New("no Decypharr in the catalog")
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	for _, pa := range h.ByProject([]*catalog.App{a}) {
		if err := client.Compose(ctx, h.Project(pa.File), pa.Profiles, append([]string{"restart"}, pa.IDs...)...); err != nil {
			return err
		}
	}
	return arrivals{Restarted: now}.save(h.Root)
}

// unstick is homelab links unstick: what ArrivalCheck does by itself, now, for Home's Fix and a terminal.
func (h *Cmd) unstick(ctx context.Context, args []string) error {
	fs := cli.NewFlags("links unstick")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	w, err := h.wirer(ctx)
	if err != nil {
		return err
	}
	s := w.Sites(ctx)
	if s.Out {
		client, err := h.Docker(ctx)
		if err != nil {
			return err
		}
		if cs, err := client.Containers(ctx); err != nil {
			return err
		} else if h.vpnDown(detect.Analyze(h.Catalog, cs)) {
			return errors.New("the VPN is down, and the search sites are asked through it: start Gluetun first")
		}
	}
	if s.Read && s.None {
		return errors.New("no search site is on: turn one on in Prowlarr")
	} else if s.Out {
		if !*apply {
			h.UI.Info("No search site answers. --apply tests them all: one that answers is used again at once.")
			return nil
		}
		h.UI.Info("Testing the search sites…")
		w.TestSites(ctx)
		if w.Sites(ctx).Out {
			return errors.New("no search site answers yet. They are tried again by themselves")
		}
		_ = os.Remove(sitesPath(h.Root))
		h.UI.OK("The search sites answer again.")
		b := wiring.LoadBest(wiring.BestPath(h.Root))
		if b.NotArriving(wiring.LoadFiled(wiring.FiledPath(h.Root)), time.Now()) == 0 {
			return nil
		}
	}
	if _, ok := w.Apps["decypharr"]; !ok {
		return errors.New("Decypharr isn't running in the homelab")
	}
	env := h.EnvMap()
	if env["TORBOX_API_KEY"] == "" {
		return errors.New("no TorBox key in Sign-in details")
	}
	if err := h.torboxAnswers(ctx, env); err != nil {
		return err
	}
	if yes, _ := h.playing(ctx, env); yes {
		return errors.New("something is playing, and this would stop it. Try again once it ends")
	}
	if !*apply {
		h.UI.Info("TorBox answers. --apply restarts Decypharr, and what was asked for is sent again.")
		return nil
	}
	if err := h.restartDecypharr(ctx, time.Now()); err != nil {
		return err
	}
	h.UI.OK("Decypharr restarted. What was asked for is sent again within half an hour.")
	return nil
}
