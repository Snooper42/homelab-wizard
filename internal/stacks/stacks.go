// Package stacks keeps the stacks you make yourself: a name and the apps
// that go together (a "Cloud" of Nextcloud, Immich and Vaultwarden). They
// live in stacks/custom/stacks.yaml, which, like your own apps beside it, is
// yours alone: ignored by git, never in the catalog's tracked files. The
// catalog reads them in beside its own sets (x-homelab-bundles), so a stack
// you made shows and installs as Household or Media automation does
// (homelab install @<id>). A stack is only a list: removing one never
// removes its apps or their data.
package stacks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// File is where your stacks are kept, relative to the homelab folder.
var File = filepath.Join("stacks", "custom", "stacks.yaml")

// Stack is one stack you made.
type Stack struct {
	ID          string   `json:"id" yaml:"-"`
	Name        string   `json:"name" yaml:"name"`
	Description string   `json:"description,omitempty" yaml:"description,omitempty"`
	Apps        []string `json:"apps" yaml:"apps"`
}

const header = "# Your own stacks, made in the app (All apps › New stack): a name and its apps.\n# Removing a stack never removes its apps. \"homelab install @<id>\" installs one.\n"

var idRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)

// ErrNotFound means there is no stack you made by that ID.
var ErrNotFound = errors.New("not one of your stacks")

// Load reads your stacks, in the order they were made; none when the file
// isn't there.
func Load(root string) ([]Stack, error) {
	data, err := os.ReadFile(filepath.Join(root, File))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parse(data)
}

func parse(data []byte) ([]Stack, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: want stacks: and its list", File)
	}
	var out []Stack
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value != "stacks" {
			continue
		}
		m := top.Content[i+1]
		if m.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s: stacks: want one entry per stack", File)
		}
		for j := 0; j+1 < len(m.Content); j += 2 {
			s := Stack{ID: m.Content[j].Value}
			if err := m.Content[j+1].Decode(&s); err != nil {
				return nil, fmt.Errorf("%s: stack %s: %w", File, s.ID, err)
			}
			out = append(out, s)
		}
	}
	return out, nil
}

func encode(all []Stack) ([]byte, error) {
	m := &yaml.Node{Kind: yaml.MappingNode}
	for _, s := range all {
		var v yaml.Node
		if err := v.Encode(s); err != nil {
			return nil, err
		}
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: s.ID}, &v)
	}
	top := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Kind: yaml.ScalarNode, Value: "stacks"}, m}}
	var b strings.Builder
	b.WriteString(header)
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(top); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return []byte(b.String()), nil
}

// Slug turns a name into a stack's ID: "My Cloud!" -> "my-cloud".
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	id := strings.Trim(b.String(), "-")
	if id != "" && (id[0] < 'a' || id[0] > 'z') {
		id = "stack-" + id // an ID starts with a letter
	}
	return id
}

// Names is what Save checks a stack against: whether an ID is already an
// app or one of the catalog's own sets, and whether an app is one there is.
type Names struct {
	Taken func(id string) bool
	App   func(id string) bool
}

// Check reports what is wrong with s, if anything.
func (s Stack) Check(n Names) error {
	switch {
	case strings.TrimSpace(s.Name) == "":
		return errors.New("give the stack a name")
	case len(s.Name) > 60:
		return errors.New("the name is too long")
	case !idRe.MatchString(s.ID):
		return fmt.Errorf("the name %q needs a letter or two", s.Name)
	case n.Taken != nil && n.Taken(s.ID):
		return fmt.Errorf("%s is already an app or a set: pick another name", s.Name)
	case len(s.Apps) == 0:
		return errors.New("tick an app or two")
	}
	seen := map[string]bool{}
	for _, id := range s.Apps {
		if seen[id] {
			return fmt.Errorf("%s is ticked twice", id)
		}
		seen[id] = true
		if n.App != nil && !n.App(id) {
			return fmt.Errorf("%s is not an app", id)
		}
	}
	return nil
}

// Save adds s, or puts it in place of the stack with the ID was (a stack
// renamed takes the new name's ID, where it was in the list). was is empty
// for a new stack. The ID comes from the name when s has none.
func Save(root string, s Stack, was string, n Names) (Stack, error) {
	s.Name = strings.TrimSpace(s.Name)
	s.Description = strings.TrimSpace(s.Description)
	if s.ID == "" {
		s.ID = Slug(s.Name)
	}
	if err := s.Check(n); err != nil {
		return s, err
	}
	var serr error
	err := lockedfile.Update(filepath.Join(root, File), 0o644, func(old []byte) ([]byte, bool) {
		all, err := parse(old)
		if err != nil {
			serr = err
			return nil, false
		}
		at := -1
		for i, o := range all {
			if o.ID == s.ID && o.ID != was {
				serr = fmt.Errorf("you already have a stack named %s", o.Name)
				return nil, false
			}
			if was != "" && o.ID == was {
				at = i
			}
		}
		switch {
		case was != "" && at < 0:
			serr = fmt.Errorf("%s: %w", was, ErrNotFound)
			return nil, false
		case at >= 0:
			all[at] = s
		default:
			all = append(all, s)
		}
		data, err := encode(all)
		if err != nil {
			serr = err
			return nil, false
		}
		return data, true
	})
	if serr != nil {
		return s, serr
	}
	return s, err
}

// Remove takes the stack id away. Its apps, and their data, stay.
func Remove(root, id string) error {
	var rerr error
	err := lockedfile.Update(filepath.Join(root, File), 0o644, func(old []byte) ([]byte, bool) {
		all, err := parse(old)
		if err != nil {
			rerr = err
			return nil, false
		}
		kept := all[:0]
		for _, s := range all {
			if s.ID != id {
				kept = append(kept, s)
			}
		}
		if len(kept) == len(all) {
			rerr = fmt.Errorf("%s: %w", id, ErrNotFound)
			return nil, false
		}
		if len(kept) == 0 {
			return nil, true // the last one: the file goes
		}
		data, err := encode(kept)
		if err != nil {
			rerr = err
			return nil, false
		}
		return data, true
	})
	if rerr != nil {
		return rerr
	}
	return err
}
