package api

import (
	"context"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/install"
)

// Hasher is what Changed asks for each project's configuration hashes
// (*docker.Client).
type Hasher interface {
	ConfigHashes(ctx context.Context, p docker.Project) (map[string]string, error)
}

// hashCache keeps each project's hashes while its compose file, its .env
// and its running containers are unchanged: asking Compose takes a tenth of
// a second a project. Kept by both paths: the same compose file read with
// another .env (another homelab folder, a test's) has other hashes. The
// containers count because a service in another's network is hashed with
// that container's ID (sharedNetworkHashes): once Gluetun was made again,
// a kept hash still had the old ID, and the app said qBittorrent's settings
// had changed while `homelab fix`, asking afresh, found nothing (the
// owner's Mac, Dec 19).
var hashCache = struct {
	sync.Mutex
	seen map[string]hashes
}{seen: map[string]hashes{}}

type hashes struct {
	file, env time.Time
	made      string // the project's running containers' IDs, sorted
	bySvc     map[string]string
}

func modTime(path string) time.Time {
	if fi, err := os.Stat(path); err == nil {
		return fi.ModTime()
	}
	return time.Time{}
}

// Changed is the running apps whose container was made from other
// settings than their compose file and .env give now (an edit to .env, or
// a homelab upgrade: `up` leaves a running app as it is), by app id. Apps whose
// project Compose cannot read are left out.
func Changed(ctx context.Context, c *catalog.Catalog, h Hasher, envFile string, containers []docker.Container) map[string]bool {
	report := detect.Analyze(c, containers)
	type running struct {
		app  *catalog.App
		made string // the hash its container was made with
	}
	var apps []running
	projects := map[string]docker.Project{}
	names := map[string]string{} // each project's name, by its compose file
	for _, a := range c.Apps {
		if a.Native() != nil || a.File == nil {
			continue
		}
		st, m := report.State(a.ID)
		if st != detect.Running || m == nil || m.Container.Project() != a.Project() {
			continue // not made by the homelab's own project
		}
		if made := m.Container.Labels[docker.ConfigHashLabel]; made != "" {
			apps = append(apps, running{a, made})
			projects[a.File.Path] = install.ProjectFor(a.File, envFile)
			names[a.File.Path] = a.Project()
		}
	}
	// Each project's running containers, whichever service they are (a
	// helper such as Gluetun among them): one made again asks Compose afresh.
	made := map[string][]string{}
	for _, ct := range containers {
		if ct.Running {
			made[ct.Project()] = append(made[ct.Project()], ct.ID)
		}
	}
	// Each project's hashes at once: Compose takes a moment for each.
	byProject := map[string]map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for path, p := range projects {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ids := made[names[path]]
			sort.Strings(ids)
			now := projectHashes(ctx, h, p, strings.Join(ids, ","))
			mu.Lock()
			byProject[path] = now
			mu.Unlock()
		}()
	}
	wg.Wait()
	changed := map[string]bool{}
	for _, r := range apps {
		if want, ok := byProject[r.app.File.Path][r.app.ID]; ok && want != r.made {
			changed[r.app.ID] = true
		}
	}
	return changed
}

func projectHashes(ctx context.Context, h Hasher, p docker.Project, made string) map[string]string {
	file, env := modTime(p.ComposeFile), modTime(p.EnvFile)
	hashCache.Lock()
	key := p.ComposeFile + "\x00" + p.EnvFile
	kept, ok := hashCache.seen[key]
	hashCache.Unlock()
	if ok && kept.file.Equal(file) && kept.env.Equal(env) && kept.made == made {
		return kept.bySvc
	}
	bySvc, err := h.ConfigHashes(ctx, p)
	if err != nil {
		return nil
	}
	hashCache.Lock()
	hashCache.seen[key] = hashes{file: file, env: env, made: made, bySvc: bySvc}
	hashCache.Unlock()
	return bySvc
}

// MarkChanged sets SettingsChanged on the apps in changed.
func (st *Status) MarkChanged(changed map[string]bool) {
	for i := range st.Apps {
		st.Apps[i].SettingsChanged = changed[st.Apps[i].ID]
	}
}
