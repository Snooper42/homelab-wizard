package adopt

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"gopkg.in/yaml.v3"
)

// What stops an app from moving in whole. A container of someone's own can
// keep its data anywhere: when some of it wouldn't come along, the app would
// start looking empty, so it isn't moved and the reason is said.

var databases = map[string]*regexp.Regexp{
	"postgres": regexp.MustCompile(`postgres|postgis|pgvecto|timescale`),
	"mysql":    regexp.MustCompile(`mariadb|mysql|percona`),
	"mongo":    regexp.MustCompile(`mongo`),
	"redis":    regexp.MustCompile(`redis|valkey|dragonfly|keydb`),
}

// kind is the database an image is ("postgres"), or "".
func kind(image string) string {
	name := strings.ToLower(image)
	name, _, _ = strings.Cut(name, "@")
	name = name[strings.LastIndex(name, "/")+1:]
	name, _, _ = strings.Cut(name, ":")
	for k, re := range databases {
		if re.MatchString(name) && !strings.Contains(name, "exporter") && !strings.Contains(name, "backup") {
			return k
		}
	}
	return ""
}

// Database is whether an app's image keeps other apps' data: moved without
// it, they would start empty. A cache (Redis) doesn't count.
func Database(a *catalog.App) bool {
	k := kind(a.Image)
	return k != "" && k != "redis"
}

// Helper finds the old container of a helper app (Immich's database): by its
// name, or the only one of its kind in the Compose project main came from.
// Someone's own stack rarely names it as the homelab does.
func Helper(a *catalog.App, main docker.Container, containers []docker.Container, ours func(project string) bool) (docker.Container, bool) {
	k := kind(a.Image)
	var same []docker.Container
	for _, c := range containers {
		if ours(c.Project()) {
			continue
		}
		if c.Name == a.ID {
			return c, true
		}
		if k != "" && main.Project() != "" && c.Project() == main.Project() && kind(c.Image) == k {
			same = append(same, c)
		}
	}
	if len(same) == 1 {
		return same[0], true
	}
	return docker.Container{}, false
}

// plumbing are paths containers are given that hold nothing of the app's.
var plumbing = regexp.MustCompile(`^(/etc/(localtime|timezone)|(/var)?/run/docker\.sock|/dev(/.*)?|/tmp(/.*)?|/lib/modules|/proc|/sys(/.*)?)$`)

// anonymous is a volume Docker made because the image asked for one: nobody chose to keep it.
var anonymous = regexp.MustCompile(`^[0-9a-f]{64}$`)

// outsideDB are settings that say an app's data is in a database elsewhere.
var outsideDB = regexp.MustCompile(`^(DATABASE_URL|(.+_)?(DB|DATABASE|POSTGRES|PG|MYSQL|MARIADB|MONGO)_?(HOST|HOSTNAME|URL|URI|SERVER)|.+_DATABASE_URL)$`)

// Left is why s would leave some of the app's data behind, or nil. env is
// .env's values, home expands ~.
func (s Step) Left(env map[string]string, home string) []string {
	var why []string
	lookup := compose.MapLookup(env)
	has := map[string]string{} // path inside the container -> the homelab's folder, "" when it's a volume
	for _, v := range s.App.Volumes {
		src := ""
		if r, err := v.Resolve(lookup, s.App.File.Dir, home); err == nil && r.Bind {
			src = r.Source
		}
		has[strings.TrimRight(v.Target, "/")] = src
	}
	copied := map[string]bool{}
	for _, c := range s.Copies {
		copied[strings.TrimRight(c.Target, "/")] = true
	}
	for _, m := range s.Old.Mounts {
		to := strings.TrimRight(m.Destination, "/")
		if plumbing.MatchString(to) || (m.Type == "volume" && anonymous.MatchString(m.Name) && !copied[to]) {
			continue
		}
		src, known := has[to]
		switch {
		case !known:
			why = append(why, "it keeps files in "+to+", which this app doesn't have here")
		case !copied[to] && src != "" && real(m.Source) != real(src):
			why = append(why, "its "+to+" is "+m.Source+", but Settings says "+src)
		}
	}
	mine, err := literals(s.App.Source, s.App.ID)
	if err != nil {
		return append(why, "its settings couldn't be read")
	}
	keys := make([]string, 0, len(s.Old.Env))
	for k := range s.Old.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := s.Old.Env[k]
		if v == "" {
			continue
		}
		have, set := mine[k]
		if k == "PGDATA" && kind(s.App.Image) == "postgres" {
			if want := pgdata(have, s.Old.Image); v != want {
				why = append(why, "its database keeps its files in "+v)
			}
			continue
		}
		if !set && outsideDB.MatchString(k) && kind(s.App.Image) == "" {
			why = append(why, "its data is in a database of its own ("+k+")")
			break
		}
		if set && have != "" && kind(s.App.Image) != "" && have != v && slices.Contains([]string{"POSTGRES_USER", "POSTGRES_DB", "MYSQL_USER", "MYSQL_DATABASE", "MARIADB_USER", "MARIADB_DATABASE"}, k) {
			why = append(why, "its database is named differently ("+k+")")
		}
	}
	return why
}

// pgdata is where the homelab's PostgreSQL will look: what its service says,
// or the image's own place, which moved in 18.
func pgdata(set, image string) string {
	if set != "" {
		return set
	}
	if v := postgresRe.FindStringSubmatch(image); v != nil {
		if n, err := strconv.Atoi(v[1]); err == nil && n >= 18 {
			return "/var/lib/postgresql/" + v[1] + "/docker"
		}
	}
	return "/var/lib/postgresql/data"
}

func real(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// literals are a service's environment keys, with the value of those that
// are plain text; "" for one filled in from .env.
func literals(path, service string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f struct {
		Services map[string]struct {
			Environment any `yaml:"environment"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	out := map[string]string{}
	add := func(k, v string) {
		if strings.Contains(v, "${") {
			v = ""
		}
		out[k] = v
	}
	switch e := f.Services[service].Environment.(type) {
	case map[string]any:
		for k, v := range e {
			s, _ := v.(string)
			add(k, s)
		}
	case []any:
		for _, i := range e {
			s, _ := i.(string)
			k, v, _ := strings.Cut(s, "=")
			add(k, v)
		}
	}
	return out, nil
}
