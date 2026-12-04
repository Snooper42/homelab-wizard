package custom

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Read turns a pasted compose file into your own apps, one Spec per service,
// each in category. Nothing is copied as written: a service gets only what
// homelab custom add gives any app (its image, its web port, folders kept
// under data/appdata, its settings with passwords in .env), and what it asked
// beyond that is left out and said in left, one line each ("Portainer:
// the Docker socket left out"): privileged, added capabilities, devices,
// the host's network, process or IPC space, other security options, other
// published ports, a folder from the host, settings that name a variable.
// A service named as an app already is (taken) gets the next free name, said.
func Read(text, category string, taken func(id string) bool) (specs []Spec, left []string, err error) {
	var doc struct {
		Services yaml.Node `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, nil, fmt.Errorf("not a compose file: %w", err)
	}
	if doc.Services.Kind != yaml.MappingNode || len(doc.Services.Content) == 0 {
		return nil, nil, errors.New("no services: in it")
	}
	for i := 0; i+1 < len(doc.Services.Content); i += 2 {
		name := doc.Services.Content[i].Value
		var svc service
		if err := doc.Services.Content[i+1].Decode(&svc); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		spec, notes := svc.spec(name, category)
		left = append(left, notes...)
		if spec == nil {
			continue
		}
		used := func(id string) bool {
			return taken != nil && taken(id) || slices.ContainsFunc(specs, func(o Spec) bool { return o.ID == id })
		}
		if used(spec.ID) || !idRe.MatchString(spec.ID) {
			base := spec.ID
			if !idRe.MatchString(base) {
				base = strings.Trim(("app-" + base)[:min(len(base)+4, 27)], "-") // an ID starts with a letter
			}
			for n := 2; used(spec.ID) || !idRe.MatchString(spec.ID); n++ {
				spec.ID = fmt.Sprintf("%s-%d", base[:min(len(base), 27)], n)
			}
			left = append(left, fmt.Sprintf("%s: named %s (%s is taken)", spec.Name, spec.ID, name))
		}
		specs = append(specs, *spec)
	}
	if len(specs) == 0 {
		return nil, left, errors.New("no service with an image to add")
	}
	return specs, left, nil
}

// service is what Read looks at in a compose service; anything else is
// ignored, as it would be by homelab custom add.
type service struct {
	Image       string    `yaml:"image"`
	Build       yaml.Node `yaml:"build"`
	Ports       []any     `yaml:"ports"`
	Volumes     []any     `yaml:"volumes"`
	Environment yaml.Node `yaml:"environment"`
	Privileged  bool      `yaml:"privileged"`
	CapAdd      []string  `yaml:"cap_add"`
	Devices     []any     `yaml:"devices"`
	NetworkMode string    `yaml:"network_mode"`
	Pid         string    `yaml:"pid"`
	Ipc         string    `yaml:"ipc"`
	SecurityOpt []string  `yaml:"security_opt"`
	UsernsMode  string    `yaml:"userns_mode"`
	VolumesFrom []string  `yaml:"volumes_from"`
	Sysctls     yaml.Node `yaml:"sysctls"`
}

// title is a service's name as an app's: "paperless-ngx" -> "Paperless ngx".
func title(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == '.' })
	if len(words) == 0 {
		return name
	}
	words[0] = strings.ToUpper(words[0][:1]) + words[0][1:]
	return strings.Join(words, " ")
}

func (s service) spec(name, category string) (*Spec, []string) {
	app := title(name)
	var left []string
	say := func(what string) { left = append(left, app+": "+what+" left out") }
	if s.Image == "" {
		if s.Build.Kind != 0 {
			return nil, []string{app + ": built from source, not added"}
		}
		return nil, []string{app + ": no image, not added"}
	}
	if s.Privileged {
		say("privileged")
	}
	if len(s.CapAdd) > 0 {
		say("added capabilities (" + strings.Join(s.CapAdd, ", ") + ")")
	}
	if len(s.Devices) > 0 {
		say("devices")
	}
	switch {
	case s.NetworkMode == "host":
		say("the host's network")
	case s.NetworkMode != "":
		say("network_mode " + s.NetworkMode)
	}
	if s.Pid != "" {
		say("pid " + s.Pid)
	}
	if s.Ipc != "" {
		say("ipc " + s.Ipc)
	}
	if s.UsernsMode != "" {
		say("userns_mode " + s.UsernsMode)
	}
	if len(s.SecurityOpt) > 0 {
		say("security_opt")
	}
	if len(s.VolumesFrom) > 0 {
		say("volumes_from")
	}
	if s.Sysctls.Kind != 0 {
		say("sysctls")
	}
	spec := &Spec{ID: Slug(name), Name: app, Image: s.Image, Category: category, Env: map[string]string{}}
	// The first published port is its web page; the rest stay closed.
	for i, p := range s.Ports {
		port, ok := containerPort(p)
		if i == 0 && ok {
			spec.Port = port
			continue
		}
		say("port " + fmt.Sprint(p))
	}
	for _, v := range s.Volumes {
		source, target := mount(v)
		switch {
		case strings.Contains(source, "docker.sock") || strings.Contains(target, "docker.sock"):
			say("the Docker socket")
		case target == "" || !strings.HasPrefix(target, "/") || target == "/":
			say("the folder " + fmt.Sprint(v))
		case strings.HasPrefix(source, "/") || strings.HasPrefix(source, "~") || strings.HasPrefix(source, "."):
			// A folder from the host: its data is kept in the homelab's own
			// folder instead, where backups find it.
			spec.Volumes = append(spec.Volumes, target)
			say("the host folder " + source)
		default:
			spec.Volumes = append(spec.Volumes, target)
		}
	}
	for k, v := range environment(s.Environment) {
		if strings.Contains(v, "${") || strings.HasPrefix(v, "$") {
			say("the setting " + k + " (it names a variable)")
			continue
		}
		spec.Env[k] = v
	}
	sort.Strings(left)
	return spec, left
}

// containerPort is the port inside the container of a ports entry: 80,
// "8080:80", "127.0.0.1:8080:80/tcp", or {target: 80}.
func containerPort(p any) (int, bool) {
	switch v := p.(type) {
	case int:
		return v, v > 0 && v < 65536
	case string:
		v = strings.TrimSuffix(strings.TrimSuffix(v, "/tcp"), "/udp")
		if i := strings.LastIndex(v, ":"); i >= 0 {
			v = v[i+1:]
		}
		n, err := strconv.Atoi(v)
		return n, err == nil && n > 0 && n < 65536
	case map[string]any:
		return containerPort(v["target"])
	}
	return 0, false
}

// mount is a volumes entry's source and its path inside the container:
// "./data:/data:ro", "/data", or {source: …, target: …}.
func mount(v any) (source, target string) {
	switch m := v.(type) {
	case string:
		parts := strings.Split(m, ":")
		switch len(parts) {
		case 1:
			return "", parts[0]
		default:
			return parts[0], parts[1]
		}
	case map[string]any:
		s, _ := m["source"].(string)
		t, _ := m["target"].(string)
		return s, t
	}
	return "", ""
}

// environment reads a service's settings, a map or a list of KEY=value.
func environment(n yaml.Node) map[string]string {
	out := map[string]string{}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			out[n.Content[i].Value] = n.Content[i+1].Value
		}
	case yaml.SequenceNode:
		for _, item := range n.Content {
			if k, v, ok := strings.Cut(item.Value, "="); ok {
				out[k] = v
			}
		}
	}
	return out
}
