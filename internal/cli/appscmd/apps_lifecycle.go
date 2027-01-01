package appscmd

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/asleep"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/releases"
	"github.com/Snooper42/homelab-wizard/internal/selector"
	"github.com/Snooper42/homelab-wizard/internal/started"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// Lifecycle runs compose start/stop/restart/update/remove on selected apps.
func (h *Cmd) Lifecycle(action string) func(context.Context, []string) error {
	return func(ctx context.Context, args []string) error {
		o, tokens, err := lifecycleFlags(action, args)
		if err != nil {
			return err
		}
		var current map[string]bool // with --all: the apps already on their newest image
		if o.all {
			if len(tokens) > 0 {
				return fmt.Errorf("homelab update --all takes no app names")
			}
			if tokens, err = h.updatable(ctx); err != nil {
				return err
			}
			// The page's Update apps sheet: what each brings, as data, before anything is pulled.
			if h.UI.JSON && !o.apply {
				return h.emitUpdatePlan(ctx, tokens, false)
			}
			if len(tokens) == 0 {
				h.UI.Printf("Nothing to update now: no running app takes image updates today.\n")
				return nil
			}
			current = h.onNewest(ctx, tokens, o.nightly)
			left := slices.DeleteFunc(slices.Clone(tokens), func(id string) bool { return current[id] })
			if len(left) > 0 {
				if err := h.sayUpdateAll(ctx, left, o); err != nil {
					return err
				}
			} else if !o.apply {
				h.UI.Printf("No new images: every app already runs its newest.\n")
				return nil
			}
		}
		if len(tokens) == 0 {
			return fmt.Errorf("name the apps to %s", action)
		}
		if o.check {
			return h.checkUpdates(ctx, tokens)
		}
		end, err := stopped.ParseUntil(o.until, time.Now())
		if err != nil {
			return err
		}
		if action == "start" || action == "restart" {
			tokens = asleep.Whole(tokens, stopped.Load(stopped.Path(h.Root)))
		}
		apps, err := h.lifecycleApps(action, tokens, o)
		if err != nil || len(apps) == 0 {
			return err
		}
		if action == "remove" {
			var names []string
			for _, a := range apps {
				names = append(names, a.ID)
			}
			if err := h.GoAhead(o.apply, fmt.Sprintf("Remove the containers for %s? App data on disk is kept.", strings.Join(names, ", "))); err != nil {
				return err
			}
		}
		client, err := h.Docker(ctx)
		if err != nil {
			return err
		}
		if action == "start" || action == "restart" || action == "update" {
			if apps, err = h.Backup().ToStart(ctx, client, apps, o.asItIs); err != nil {
				return err
			}
		}
		asked := apps
		var with []string // the helpers that go, or come back, with them
		switch action {
		case "remove":
			apps = append(slices.Clone(apps), h.helpersLeft(ctx, client, apps, false)...)
		case "stop":
			left := h.helpersLeft(ctx, client, apps, true)
			apps, with = append(slices.Clone(apps), left...), backupcmd.IDs(left)
		case "start", "restart":
			apps = append(slices.Clone(apps), h.Jobs().StoppedWith(apps)...)
		}
		// What each runs now, to say afterwards what changed (SayUpdated).
		var ranBefore map[string]RanImage
		if action == "update" {
			if !o.all {
				var ids []string
				for _, a := range apps {
					ids = append(ids, a.ID)
				}
				h.WhatsNew(ctx, ids)
			}
			if cs, err := client.Containers(ctx); err == nil {
				ranBefore = h.imagesOf(cs)
			}
		}
		// The nightly updates (--all) wait out a new release's first days for
		// the apps marked hold (items 87, 88); one asked for by name goes now.
		if action == "update" && o.all {
			apps = h.Jobs().HoldNew(ctx, client, apps)
			if len(apps) == 0 {
				return nil
			}
			apps = slices.DeleteFunc(apps, func(a *catalog.App) bool { return current[a.ID] })
		}
		// With --all, one project that fails to update leaves the others
		// to go ahead; the failures are listed at the end.
		var updated, done []string
		failed := notMoved{}
		if action == "update" {
			// Every image is fetched first; only the apps it changed are
			// dumped, copied and started again (the owner, Dec 21: Update
			// all dumped all 15 databases and restarted every app when
			// AdGuard alone had a new image).
			var notFetched notMoved
			if apps, notFetched, err = h.fetchUpdates(ctx, client, apps, o.all); err != nil {
				return err
			}
			maps.Copy(failed, notFetched)
			var waiting notMoved
			apps, waiting = h.tunnelUp(ctx, client, apps)
			maps.Copy(failed, waiting)
			if len(apps) == 0 && len(waiting) > 0 {
				h.UI.Printf("Nothing else to update.\n")
			} else if len(apps) == 0 {
				h.UI.Printf("No new images: every app already runs its newest.\n")
			} else if err := h.Backup().BeforeUpdate(ctx, client, apps); err != nil {
				return err
			}
		}
		projects := h.ByProject(apps)
		for i, pa := range projects {
			h.UI.Step(i+1, len(projects), "%s %s", stepVerb[action], strings.Join(pa.IDs, ", "))
			ups, left, err := h.lifecycleProject(ctx, client, action, pa)
			maps.Copy(failed, left)
			updated = append(updated, ups...)
			if err != nil {
				if !o.all {
					h.markStopped(action, done, with, end)
					h.noteLifecycle(action, o.nightly, done, updated, asked)
					return err
				}
				continue // said, each with its own reason
			}
			if action != "update" {
				done = append(done, pa.IDs...)
			}
		}
		h.markStopped(action, append(done, updated...), with, end)
		h.noteLifecycle(action, o.nightly, done, updated, asked)
		// Those that go online through one of these come back with it.
		if through := append(slices.Clone(done), updated...); len(through) > 0 && action != "remove" && action != "stop" {
			for _, line := range h.Rejoin(ctx, client, through) {
				h.UI.Info("%s", line)
			}
		}
		if action == "update" {
			// Keep what they ran before, to go back to (homelab rollback),
			// and say what changed, in words.
			if cs, err := client.Containers(ctx); err == nil {
				h.Backup().TrackUpdates(ctx, client, cs, false)
				h.SayUpdated(ranBefore, h.imagesOf(cs), updated)
			}
		}
		if action == "remove" {
			h.forgetRemoved(apps)
		}
		if action != "update" && action != "restart" {
			h.Media().AfterChange(ctx)
		}
		if o.nightly {
			h.NightlyAlert(ctx, updated, failed)
		}
		if len(failed) > 0 {
			return fmt.Errorf("not updated: %s (the rest were)", strings.Join(slices.Sorted(maps.Keys(failed)), ", "))
		}
		if o.ready {
			return h.waitReady(ctx, apps)
		}
		return nil
	}
}

// lifecycleOpts are the flags of one lifecycle command.
type lifecycleOpts struct {
	apply, all, nightly, check, ready, asItIs bool
	until                                     string
}

// lifecycleFlags reads a lifecycle command's flags: --apply always, --until
// for stop, --all and --nightly for update. It returns the app names left.
func lifecycleFlags(action string, args []string) (lifecycleOpts, []string, error) {
	var o lifecycleOpts
	fs := cli.NewFlags(action)
	apply := cli.ApplyFlag(fs)
	if action == "stop" {
		// --until: stopped for a while, started again then (homelab
		// stop immich --until 21:00); without it, until someone starts it.
		fs.StringVar(&o.until, "until", "", "")
	}
	if action == "start" {
		// --ready: only done once its page answers, for one woken to be opened.
		fs.BoolVar(&o.ready, "ready", false, "")
		// --as-it-is: on data a rollback cut short left half of each day.
		fs.BoolVar(&o.asItIs, "as-it-is", false, "")
	}
	if action == "update" {
		fs.BoolVar(&o.all, "all", false, "")
		// --nightly: the agent's nightly run. No release notes asked
		// of GitHub for every app, and an alert says what changed.
		fs.BoolVar(&o.nightly, "nightly", false, "")
		// --check: whether the apps named have an update, and nothing else.
		fs.BoolVar(&o.check, "check", false, "")
	}
	tokens, err := cli.ParseFlags(fs, args)
	if err != nil {
		return o, nil, err
	}
	o.apply = *apply
	if o.nightly && !o.all {
		return o, nil, fmt.Errorf("--nightly goes with --all")
	}
	return o, tokens, nil
}

// onNewest: the apps update --all leaves alone, as Update apps lists them up
// to date: their registry names the image they run (imageStates). Pulling
// them anyway took an update of 3 apps through every app (the owner, Dec 21).
// One that can't be told is still pulled. The nightly run still rebuilds the
// images built here: their tag stands still while what they're built on is
// patched.
func (h *Cmd) onNewest(ctx context.Context, ids []string, nightly bool) map[string]bool {
	current := map[string]bool{}
	for id, state := range h.imageStates(ctx, ids) {
		a, ok := h.Catalog.Get(id)
		current[id] = ok && state == api.ImageCurrent && !(nightly && a.BuildContext != "")
	}
	return current
}

// sayUpdateAll tells, before update --all goes ahead, in plain words, by the
// apps' names (usability task 4): what has an update, whose data is copied
// first, and what is held; then asks to go ahead.
func (h *Cmd) sayUpdateAll(ctx context.Context, tokens []string, o lifecycleOpts) error {
	names := make([]string, len(tokens))
	for i, id := range tokens {
		names[i] = h.AppName(id)
	}
	if len(names) == 1 {
		h.UI.Printf("This app has an update: %s.\n", names[0])
	} else {
		h.UI.Printf("These %d apps have updates: %s.\n", len(names), strings.Join(names, ", "))
	}
	if !o.apply {
		if copied := h.Backup().CopiedFirst(ctx, tokens); len(copied) > 0 {
			h.UI.Printf("Their data is copied first, so each update can be undone: %s.\n", strings.Join(copied, ", "))
		}
	}
	if held := updates.Held(h.EnvMap()); len(held) > 0 {
		heldNames := make([]string, len(held))
		for i, id := range held {
			heldNames[i] = h.AppName(id)
		}
		h.UI.Printf("Held, so left alone: %s.\n", strings.Join(heldNames, ", "))
	}
	if !o.nightly {
		h.WhatsNew(ctx, tokens)
	}
	return h.GoAhead(o.apply, fmt.Sprintf("Update these %d apps now?", len(tokens)))
}

// checkUpdates says whether each app named has an update (update <app> --check), held ones too: it only reads. As JSON
// it's update --all's plan with these apps alone, for an app's own Update sheet.
func (h *Cmd) checkUpdates(ctx context.Context, tokens []string) error {
	apps, err := h.lifecycleApps("update", tokens, lifecycleOpts{all: true})
	if err != nil {
		return err
	}
	var ids []string
	for _, a := range apps {
		ids = append(ids, a.ID)
	}
	if h.UI.JSON {
		return h.emitUpdatePlan(ctx, ids, true)
	}
	words := map[string]string{api.ImageReady: "an update is ready", api.ImageCurrent: "up to date"}
	states := h.imageStatesNow(ctx, ids, true)
	for _, id := range ids {
		said, ok := words[states[id]]
		if !ok {
			said = "couldn't be checked: homelab updates notes " + id + " shows its releases"
		}
		h.UI.Printf("%s: %s\n", h.AppName(id), said)
	}
	return nil
}

// emitUpdatePlan says, as JSON, what update --all would update and what each update brings (api.UpdatePlan).
func (h *Cmd) emitUpdatePlan(ctx context.Context, ids []string, fresh bool) error {
	plan := api.UpdatePlan{Apps: []api.UpdateApp{}, Held: []api.HeldApp{}}
	known := map[string]releases.Preview{}
	// The registries and the releases asked at once: each has its own wait.
	images := make(chan map[string]string, 1)
	holes := make(chan func(string) []string, 1)
	go func() { images <- h.imageStatesNow(ctx, ids, fresh) }()
	go func() { holes <- h.closedHoles(ctx) }()
	if h.Previews != nil && len(ids) > 0 {
		for _, p := range h.Previews(ctx, ids) {
			known[p.App] = p
		}
	}
	states, closed := <-images, <-holes
	for _, id := range ids {
		u := api.UpdateApp{ID: id, Name: h.AppName(id), Image: states[id]}
		if u.Image == api.ImageReady {
			u.Fixes = closed(id)
		}
		if p, ok := known[id]; ok {
			u.Running, u.Page = p.Running, p.Page
			switch {
			case p.Current():
				u.News = "current"
			case len(p.Releases) == 0:
			case p.Placed:
				u.News, u.Newest, u.Releases = "new", p.Releases[0].Tag, len(p.Releases)
			default:
				u.News, u.Newest = "newer", p.Releases[0].Tag
			}
		}
		plan.Apps = append(plan.Apps, u)
	}
	held := updates.Held(h.EnvMap())
	byUpdate := history.HeldByUpdate(h.Root, held)
	for _, id := range held {
		plan.Held = append(plan.Held, api.HeldApp{ID: id, Name: h.AppName(id), ByUpdate: byUpdate[id]})
	}
	cli.Emit(h.UI, "update-plan", plan)
	return nil
}

// lifecycleApps resolves the names asked for to the container apps to act
// on. Only what was asked for: dependencies keep running. An app that runs as
// its own program is skipped with a warning, and a Library app isn't updated
// by name while Library moves files.
func (h *Cmd) lifecycleApps(action string, tokens []string, o lifecycleOpts) ([]*catalog.App, error) {
	sel, err := selector.Resolve(h.Catalog, tokens, nil)
	if err != nil {
		return nil, err
	}
	if action == "update" && !o.all && media.Held(h.Root) {
		for _, a := range sel.Apps {
			if sel.Requested[a.ID] && media.IsApp(a.ID) {
				return nil, fmt.Errorf("Library is moving files in the folders %s reads: update it once that's done", a.Name())
			}
		}
	}
	var apps []*catalog.App
	for _, a := range sel.Apps {
		if sel.Requested[a.ID] {
			if a.Native() != nil {
				h.UI.Warn("%s runs as its own program, not in a container; manage it in its own app", a.ID)
				continue
			}
			apps = append(apps, a)
		}
	}
	return apps, nil
}

// lifecycleProject runs one action on one compose project's apps. For update
// it returns the apps updated and those left on their old images, with why
// (their data could not be copied first, or the new one did not start), as
// well as any error.
func (h *Cmd) lifecycleProject(ctx context.Context, client *docker.Client, action string, pa cli.ProjectApps) (updated []string, left notMoved, err error) {
	p := h.Project(pa.File)
	run := func(args ...string) error { return client.Compose(ctx, p, pa.Profiles, args...) }
	switch action {
	case "update":
		containers, _ := client.Containers(ctx)
		// Compose's up of an app brings up what it needs too, on its new
		// image: one that needs an app left behind (its copy failed, or it
		// didn't start) isn't started, or it would move that one as well.
		needs := func(id string, left map[string]error) error {
			if via := h.needsOneOf(id, left, containers); via != "" {
				return needsErr(h.AppName(via))
			}
			return nil
		}
		// The new images are here (fetchUpdates): a copy of each app's
		// data before it moves to its new one.
		ids, notCopied, copied := h.Backup().CopyUpdating(ctx, client, h.neededFirst(pa.IDs, containers), needs)
		left = notCopied
		var notUp notMoved
		updated, notUp = eachAlone(ctx, ids, func(ids []string) error { return run(append([]string{"up", "--detach"}, ids...)...) }, needs)
		for _, id := range ids { // what others need, first
			why := notUp[id]
			if why == nil {
				continue
			}
			// Stopped for its copy, and not started on the new image: back
			// on the one it ran, not left stopped. Its nightly updates are
			// held only when the fault is its own.
			if neededDown.MatchString(why.Error()) {
				why = fmt.Errorf("%w: %w", errNeededDown, why)
			}
			own := !errors.As(why, new(needsErr)) && !errors.Is(why, errNotTried) && !errors.Is(why, errNeededDown)
			if ctr, ok := copied[id]; ok {
				h.Backup().BackAfterFailedUp(ctx, client, map[string]docker.Container{id: ctr}, why, own)
			}
			if left[id] = why; own {
				left[id] = fmt.Errorf("%w: %w", errNewNotUp, why)
			}
			h.UI.Warn("%s: %v", id, left[id])
			if err == nil {
				err = why
			}
		}
	case "remove":
		err = run(append([]string{"rm", "--stop", "--force"}, pa.IDs...)...)
	case "start", "restart":
		err = h.StartApps(ctx, client, p, pa.Profiles, action, pa.IDs)
	default:
		err = run(append([]string{action}, pa.IDs...)...)
	}
	return updated, left, err
}

// notMoved are the apps an update left on their old images, each with why.
type notMoved map[string]error

var (
	errNewNotUp = errors.New("its new image did not start")
	errNoTunnel = errors.New("its VPN isn't connected")
	// errNotTried: the lot failed, and there was no time to try it by itself.
	errNotTried   = errors.New("it was not tried by itself")
	errNeededDown = errors.New("an app it needs isn't running well")
)

// neededDown is Compose not starting an app because one it needs isn't well.
var neededDown = regexp.MustCompile(`(?i)dependency failed to start|dependency .* (?:is unhealthy|failed)`)

// needsErr is the name of an app left behind that another needs.
type needsErr string

func (e needsErr) Error() string { return "it needs " + string(e) + ", which wasn't updated" }

// needsOneOf is the app in left that id needs, itself or through another: by
// its compose file, or for the network its container lives in.
func (h *Cmd) needsOneOf(id string, left notMoved, containers []docker.Container) string {
	for _, d := range h.allNeeds(id, containers) {
		if left[d] != nil {
			return d
		}
	}
	return ""
}

// allNeeds are the apps of its project that id needs, directly or not.
func (h *Cmd) allNeeds(id string, containers []docker.Container) []string {
	var all []string
	for next := []string{id}; len(next) > 0; next = next[1:] {
		a, ok := h.Catalog.Get(next[0])
		if !ok {
			continue
		}
		for _, d := range append([]string{sharesWith(a, containers)}, a.DependsOn...) {
			if d != "" && d != id && !slices.Contains(all, d) {
				all, next = append(all, d), append(next, d)
			}
		}
	}
	return all
}

// neededFirst is ids with each after the ones it needs.
func (h *Cmd) neededFirst(ids []string, containers []docker.Container) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		needs := h.allNeeds(id, containers)
		for _, d := range slices.Backward(needs) {
			if slices.Contains(ids, d) && !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// aloneFor is how long one project's apps are tried each by itself: a registry
// that keeps every one waiting doesn't hold the night up for hours.
var aloneFor = 15 * time.Minute

// eachAlone runs do on all of ids at once and, when that fails, on each by
// itself: Compose stops at the first that fails, and one app's image that
// couldn't be fetched, or didn't start, held back every app of its project.
// not, when there is one, says why an app isn't to be tried, given the ones
// that failed before it.
func eachAlone(ctx context.Context, ids []string, do func(ids []string) error, not func(id string, failed map[string]error) error) (done []string, failed notMoved) {
	failed = notMoved{}
	if len(ids) == 0 {
		return nil, failed
	}
	err := do(ids)
	if err == nil {
		return ids, failed
	}
	began := time.Now()
	for _, id := range ids {
		if len(ids) == 1 {
			failed[id] = err
			continue
		}
		var why error
		if not != nil {
			why = not(id, failed)
		}
		switch {
		case why != nil:
		case ctx.Err() != nil || time.Since(began) >= aloneFor:
			why = fmt.Errorf("%w: %w", errNotTried, err)
		default:
			why = do([]string{id})
		}
		if why != nil {
			failed[id] = why
		} else {
			done = append(done, id)
		}
	}
	return done, failed
}

// fetchUpdates fetches the apps' images (and builds the built ones),
// project by project, before anything is stopped or dumped, quietly, so
// the job's rows are only the apps that then move. It returns the apps
// whose image changed, or that have no container yet; one whose image
// can't be read goes ahead, dumped as before. With all, an app whose image
// can't be fetched is left out (notFetched); without, it stops.
func (h *Cmd) fetchUpdates(ctx context.Context, client *docker.Client, apps []*catalog.App, all bool) (moving []*catalog.App, notFetched notMoved, err error) {
	notFetched = notMoved{}
	projects := h.ByProject(apps)
	for i, pa := range projects {
		h.UI.Step(i+1, len(projects), "Checking %s", strings.Join(pa.IDs, ", "))
		p := h.Project(pa.File)
		fetch := func(ids []string) error {
			err := client.Compose(ctx, p, pa.Profiles, append([]string{"pull", "--ignore-buildable", "--quiet"}, ids...)...)
			built := slices.DeleteFunc(slices.Clone(pa.Built), func(id string) bool { return !slices.Contains(ids, id) })
			if err == nil && len(built) > 0 {
				err = client.Compose(ctx, p, pa.Profiles, append([]string{"build", "--pull", "--quiet"}, built...)...)
			}
			return err
		}
		if !all {
			if err := fetch(pa.IDs); err != nil {
				return nil, nil, err
			}
			continue
		}
		_, left := eachAlone(ctx, pa.IDs, fetch, nil)
		for _, id := range slices.Sorted(maps.Keys(left)) {
			h.UI.Warn("%s: %v", id, left[id])
		}
		maps.Copy(notFetched, left)
	}
	containers, cerr := client.Containers(ctx)
	for _, a := range apps {
		if notFetched[a.ID] != nil {
			continue
		}
		if cerr != nil || h.newImage(ctx, client, containers, a) {
			moving = append(moving, a)
		}
	}
	return moving, notFetched, nil
}

// tunnelUp leaves out the apps whose traffic goes through another container
// (network_mode: service:gluetun) while that one is unhealthy: they couldn't
// start again until it is, so they were stopped and copied for nothing, and
// it read as if their own update were bad. One updated along with it goes on.
func (h *Cmd) tunnelUp(ctx context.Context, client *docker.Client, apps []*catalog.App) (going []*catalog.App, waiting notMoved) {
	waiting = notMoved{}
	containers, err := client.Containers(ctx)
	if err != nil {
		return apps, nil
	}
	for _, a := range apps {
		via := sharesWith(a, containers)
		down := via != "" && slices.ContainsFunc(containers, func(c docker.Container) bool {
			return c.Service() == via && c.Project() == a.Project() && c.Health == "unhealthy"
		})
		if down && !slices.ContainsFunc(apps, func(o *catalog.App) bool { return o.ID == via }) {
			h.UI.Warn("%s: %s isn't connected, so it was left as it is", a.ID, h.AppName(via))
			waiting[a.ID] = errNoTunnel
			continue
		}
		going = append(going, a)
	}
	return going, waiting
}

// newImage: the image a's container would now run differs from the one it
// runs, it has no container yet, or that can't be told.
func (h *Cmd) newImage(ctx context.Context, client *docker.Client, containers []docker.Container, a *catalog.App) bool {
	for _, c := range containers {
		if c.Service() == a.ID && c.Project() == a.Project() {
			now, err := client.ImageID(ctx, h.ImageRef(a, c))
			return err != nil || now == "" || now != c.ImageID
		}
	}
	return true
}

// helpersLeft are the removed or stopped apps' own databases and the like that
// nothing else here (or, with up, nothing else running) needs, which go with
// them: left running, they took memory for nothing. Their data stays, as the
// app's does. With the containers unread, none.
func (h *Cmd) helpersLeft(ctx context.Context, client *docker.Client, apps []*catalog.App, up bool) []*catalog.App {
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil
	}
	var ids, here []string
	for _, a := range apps {
		ids = append(ids, a.ID)
	}
	for _, c := range containers {
		if a, ok := h.Catalog.Get(c.Service()); ok && a.Native() == nil && a.Project() == c.Project() && (!up || c.Running) {
			here = append(here, a.ID)
		}
	}
	return h.Catalog.HelpersLeft(ids, here)
}

// forgetRemoved: apps taken out on purpose, which the watchdog no longer
// counts as apps that ran and went missing.
func (h *Cmd) forgetRemoved(apps []*catalog.App) {
	path := health.StatePath(h.Root)
	state := health.LoadState(path)
	for _, a := range apps {
		state.Forget(a.ID)
	}
	if err := state.Save(path); err != nil {
		h.UI.Warn("could not update the watchdog's state: %v", err)
	}
}

// markRemoved keeps which standard apps were taken out on purpose
// (applist.Removed): each is one to add from then on, not one that is
// missing. Started again, it comes off.
func (h *Cmd) markRemoved(action string, ids []string) {
	listed := applist.Removed.Load(h.Root, nil)
	if action != "remove" {
		// Its helpers start with it.
		for _, id := range slices.Clone(ids) {
			ids = append(ids, h.Catalog.Needs(id)...)
		}
	}
	for _, id := range ids {
		a, ok := h.Catalog.Get(id)
		if !ok {
			continue
		}
		var err error
		switch on := slices.Contains(listed, id); {
		case action == "remove" && !on && !a.Optional():
			err = applist.Removed.Set(h.Root, id, true)
		case action != "remove" && action != "stop" && on:
			err = applist.Removed.Set(h.Root, id, false)
		}
		if err != nil {
			h.UI.Warn("could not keep that %s was removed: %v", a.Name(), err)
		}
	}
}

// markStopped keeps which apps were stopped on purpose (data/stopped.json):
// stopped ones go in, until end when it is set, so nothing that starts apps
// by itself starts them; started, restarted, updated, or removed ones come
// out, as they are no longer stopped by anyone. with are the helpers among
// them that went with their app.
func (h *Cmd) markStopped(action string, ids, with []string, end time.Time) {
	if len(ids) == 0 {
		return
	}
	err := stopped.Update(stopped.Path(h.Root), func(r stopped.Record) bool {
		before := len(r)
		for _, id := range ids {
			switch action {
			case "stop":
				s := stopped.Stop{Since: time.Now().Truncate(time.Second), Until: end}
				if slices.Contains(with, id) {
					s.Why = stopped.WithApp
				}
				if r[id].Why == stopped.HalfPutBack { // still so; theirs after
					s = stopped.Stop{Since: r[id].Since, Why: stopped.HalfPutBack, Was: &s}
				}
				r[id] = s
			case "start", "restart", "update", "remove":
				delete(r, id)
			}
		}
		return action == "stop" || len(r) != before
	})
	if err != nil {
		h.UI.Warn("could not keep which apps were stopped on purpose: %v", err)
		return
	}
	if action == "stop" && !end.IsZero() {
		h.UI.Info("starts again by itself at %s", end.Local().Format("Mon 3:04 PM"))
	}
}

// noteLifecycle keeps why the apps a lifecycle command started did: you
// (Start, Restart), or an update, yours or the nightly one's.
// Helpers that went with a removed app aren't lines of their own (asked).
func (h *Cmd) noteLifecycle(action string, nightly bool, done, updated []string, asked []*catalog.App) {
	if action == "update" {
		h.recordLifecycle(action, nightly, updated)
	} else {
		h.recordLifecycle(action, nightly, slices.DeleteFunc(slices.Clone(done), func(id string) bool {
			return !slices.ContainsFunc(asked, func(a *catalog.App) bool { return a.ID == id })
		}))
	}
	h.markRemoved(action, append(slices.Clone(done), updated...))
	switch action {
	case "start", "restart":
		h.Jobs().NoteStarted(started.You, done...)
	case "update":
		why := started.Updated
		if nightly {
			why = started.Nightly
		}
		h.Jobs().NoteStarted(why, updated...)
	}
}

// NightlyAlert tells the phone what the nightly update did, as Watchtower
// did before the agent ran it: the apps on a newer version, and the ones
// that could not be updated, each with why and what to press. A night with
// nothing new sends nothing.
func (h *Cmd) NightlyAlert(ctx context.Context, updated []string, failed map[string]error) {
	if len(updated) == 0 && len(failed) == 0 {
		return
	}
	name := func(ids []string) string {
		var names []string
		for _, id := range ids {
			if a, ok := h.Catalog.Get(id); ok {
				names = append(names, a.Name())
			} else {
				names = append(names, id)
			}
		}
		return strings.Join(names, ", ")
	}
	m := notify.Message{Kind: notify.KindUpdates, Title: "Homelab: apps updated tonight", Tags: []string{"arrow_up"}}
	var lines []string
	if len(updated) > 0 {
		lines = append(lines, "Updated: "+name(updated)+". Each one's data was copied first; homelab rollback <app> goes back for a week.")
	}
	if len(failed) > 0 {
		m.Title, m.Priority, m.Tags = fmt.Sprintf("Homelab: %d apps weren't updated", len(failed)), 4, []string{"warning"}
		if len(failed) == 1 {
			m.Title = "Homelab: 1 app wasn't updated"
		}
		held, again := updates.Held(h.EnvMap()), false
		var whys []string
		by := map[string][]string{} // the apps of each reason
		for _, id := range slices.Sorted(maps.Keys(failed)) {
			why := notMovedWhy(failed[id], slices.Contains(held, id))
			if by[why] == nil {
				whys = append(whys, why)
			}
			by[why] = append(by[why], id)
			again = again || !errors.Is(failed[id], errNewNotUp)
		}
		for _, why := range whys {
			lines = append(lines, name(by[why])+": "+why+".")
		}
		if again {
			lines = append(lines, "To try again: Home › More… › Update apps.")
		}
	}
	m.Body = strings.Join(lines, "\n")
	h.Alert(ctx, "watchtower", m)
}

// stepVerb names each lifecycle action for its progress steps.
var stepVerb = map[string]string{"update": "Updating", "start": "Starting", "stop": "Stopping", "restart": "Restarting", "remove": "Removing"}

// updatable is every running app that takes image updates, the nightly
// ones and those rebuilt from a Dockerfile, without the held ones and those
// whose update days (data/update-days.json) leave out today: homelab update --all.
func (h *Cmd) updatable(ctx context.Context) ([]string, error) {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	report := detect.Analyze(h.Catalog, containers)
	env := h.EnvMap()
	held := updates.Held(env)
	tidying := media.Held(h.Root)
	resting := stopped.Load(stopped.Path(h.Root))
	today, days := time.Now().Weekday(), updates.LoadDays(updates.DaysPath(h.Root))
	var ids, waiting, notToday []string
	for _, a := range h.Catalog.Apps {
		how, _ := a.UpdatePolicy()
		if how != "nightly" && how != "built" || slices.Contains(held, a.ID) {
			continue
		}
		if !updates.DueOn(days, a.ID, today) {
			if _, running := cli.RunningContainer(report, a.ID); running {
				notToday = append(notToday, a.Name()+" ("+updates.DaysText(days[a.ID])+")")
			}
			continue
		}
		// Tidy Up is moving files: the apps that read the libraries wait
		// for the next night, so none restarts in the middle of a swap.
		if tidying && media.IsApp(a.ID) {
			if _, running := cli.RunningContainer(report, a.ID); running {
				waiting = append(waiting, a.ID)
			}
			continue
		}
		// One asleep takes its updates too: it wakes on the new image, and sleeps again.
		if _, running := cli.RunningContainer(report, a.ID); running || resting[a.ID].Why == asleep.Why {
			ids = append(ids, a.ID)
		}
	}
	if len(waiting) > 0 {
		h.UI.Printf("Library is moving files, so these wait for the next update: %s.\n", strings.Join(waiting, ", "))
	}
	if len(notToday) > 0 {
		h.UI.Printf("Updated on their own days, so not today: %s.\n", strings.Join(notToday, ", "))
	}
	return ids, nil
}

// RanImage is the image an app runs and the version it says (its label or
// tag), as releases.Version reads it; "" when it says none.
type RanImage struct{ ImageID, Version string }

// imagesOf is each catalog app's running image, by its id.
func (h *Cmd) imagesOf(containers []docker.Container) map[string]RanImage {
	report := detect.Analyze(h.Catalog, containers)
	out := map[string]RanImage{}
	for _, a := range h.Catalog.Apps {
		if ctr, ok := cli.RunningContainer(report, a.ID); ok {
			out[a.ID] = RanImage{ctr.ImageID, releases.Version(ctr.Image, ctr.Labels)}
		}
	}
	return out
}

// SayUpdated says what an update did (usability task 4, item 12): each app
// now on a new image, from which version to which when its image says (or
// "a newer build"), then those already up to date. ids are the apps it ran.
func (h *Cmd) SayUpdated(before, after map[string]RanImage, ids []string) {
	var changed, same []string
	for _, id := range ids {
		b, was := before[id]
		a, is := after[id]
		if !was || !is {
			continue
		}
		name := h.AppName(id)
		switch {
		case a.ImageID == b.ImageID:
			same = append(same, name)
		case b.Version != "" && a.Version != "" && a.Version != b.Version:
			changed = append(changed, fmt.Sprintf("%s %s → %s", name, b.Version, a.Version))
		default:
			changed = append(changed, name+" (a newer build)")
		}
	}
	if len(changed) > 0 {
		h.UI.Printf("Updated: %s.\n", strings.Join(changed, ", "))
	}
	if len(same) > 0 {
		h.UI.Printf("Already up to date: %s.\n", strings.Join(same, ", "))
	}
}

// StartApps starts (or restarts) ids, all of one project. One that lives
// in another container's network (network_mode: service:gluetun) can't
// start once that container has been made anew, by an update say: Docker
// still looks for the old one ("joining network namespace of container:
// No such container"). Those are made again instead, onto the one there
// now; their data is in folders on disk, so nothing is lost.
func (h *Cmd) StartApps(ctx context.Context, client *docker.Client, p docker.Project, profiles []string, action string, ids []string) error {
	lost := map[string]bool{}
	if cs, err := client.Containers(ctx); err == nil {
		lost = LostNetwork(cs, p.Name)
	}
	// Restart applies settings changed since an app started (an edit to
	// .env, an upgrade): a plain restart keeps the container as it was made,
	// so "its settings changed" outlived it (the owner's AdGuard Home, Dec 1).
	changed := map[string]bool{}
	if action == "restart" {
		changed = h.changedIn(ctx, client, p, ids)
	}
	var plain, remake, apply []string
	for _, id := range ids {
		switch {
		case lost[id]:
			remake = append(remake, id)
		case changed[id]:
			apply = append(apply, id)
		default:
			plain = append(plain, id)
		}
	}
	if len(apply) > 0 {
		h.UI.Info("%s: its settings changed since it started, so it is made again with them", strings.Join(apply, ", "))
		if err := client.Compose(ctx, p, profiles, append([]string{"up", "--detach", "--no-deps"}, apply...)...); err != nil {
			return err
		}
	}
	if len(remake) > 0 {
		h.UI.Info("%s shared a network with a container that has since been replaced; making it again", strings.Join(remake, ", "))
		if err := client.Compose(ctx, p, profiles, append([]string{"up", "--detach", "--force-recreate"}, remake...)...); err != nil {
			return err
		}
	}
	if len(plain) > 0 {
		return client.Compose(ctx, p, profiles, append([]string{action}, plain...)...)
	}
	return nil
}

// sharesWith is the app whose network a's container lives in, "" with one of
// its own. Prowlarr's compose file doesn't say so: an overlay puts it in
// Gluetun's (install.SearchOverlay), and only its container tells.
func sharesWith(a *catalog.App, cs []docker.Container) string {
	if via, ok := strings.CutPrefix(a.NetworkMode, "service:"); ok {
		return via
	}
	for _, c := range cs {
		if c.Service() != a.ID || c.Project() != a.Project() {
			continue
		}
		switch shares, with := c.SharesWith(cs); {
		case !shares:
			return ""
		case with != nil:
			return with.Service()
		}
		return catalog.VPNApp // the one it shared is gone: only the VPN's is shared
	}
	return ""
}

// Rejoin brings back the apps cut off from the network they share
// (docker.CutOff): Gluetun updated on its own left Prowlarr, qBittorrent and
// slskd running in the old one's network, where nothing reached them, until
// each was restarted by hand (the owner's Mac, Dec 27). With through, only
// those that share one of these apps'. Apps stopped on purpose stay so. It
// returns a line per app brought back.
func (h *Cmd) Rejoin(ctx context.Context, client *docker.Client, through []string) []string {
	ctx = context.WithoutCancel(ctx) // an interrupted update too: they are cut off
	containers, err := client.Containers(ctx)
	if err != nil {
		h.UI.Warn("could not see which apps share a network that was replaced: %v", err)
		return nil
	}
	held := stopped.Load(stopped.Path(h.Root))
	var apps []*catalog.App
	vias := map[string]string{}
	for _, c := range docker.CutOff(containers) {
		a, ok := h.Catalog.Get(c.Service())
		if !ok || a.Project() != c.Project() || held.Has(a.ID) {
			continue
		}
		via := sharesWith(a, containers)
		if via == "" || through != nil && !slices.Contains(through, via) {
			continue
		}
		// Nothing to join while that one is stopped or its VPN is down: Compose
		// would take these down and not start them again. The watchdog looks again.
		if !slices.ContainsFunc(containers, func(o docker.Container) bool {
			return o.Service() == via && o.Project() == a.Project() && o.Running && o.Health != "unhealthy"
		}) {
			continue
		}
		apps, vias[a.ID] = append(apps, a), via
	}
	var lines []string
	for _, pa := range h.ByProject(apps) {
		if err := h.StartApps(ctx, client, h.Project(pa.File), pa.Profiles, "restart", pa.IDs); err != nil {
			h.UI.Warn("%s: not back on the network they share yet: %v", strings.Join(pa.IDs, ", "), err)
			continue
		}
		for _, id := range pa.IDs {
			a, _ := h.Catalog.Get(id)
			lines = append(lines, fmt.Sprintf("%s: back online through %s", a.Name(), h.AppName(vias[id])))
		}
	}
	return lines
}

// changedIn is which of ids, in project p, run a container made from other
// settings than p's compose file and .env give now: only p is asked, so a
// restart doesn't read every project's settings (api.Changed does, for
// Status).
func (h *Cmd) changedIn(ctx context.Context, client *docker.Client, p docker.Project, ids []string) map[string]bool {
	changed := map[string]bool{}
	cs, err := client.Containers(ctx)
	if err != nil {
		return changed
	}
	want, err := client.ConfigHashes(ctx, p)
	if err != nil {
		return changed
	}
	for _, c := range cs {
		if c.Project() != p.Name {
			continue
		}
		svc := c.Service()
		made := c.Labels[docker.ConfigHashLabel]
		if made != "" && want[svc] != "" && want[svc] != made && slices.Contains(ids, svc) {
			changed[svc] = true
		}
	}
	return changed
}

// LostNetwork is the services of project whose container joined another
// container's network ("container:<id>") that is no longer there.
func LostNetwork(cs []docker.Container, project string) map[string]bool {
	lost := map[string]bool{}
	for _, c := range cs {
		if c.Project() != project {
			continue
		}
		if shares, with := c.SharesWith(cs); shares && with == nil {
			lost[c.Service()] = true
		}
	}
	return lost
}
