package savings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// FreeApp is one free program that can stand in for a paid one.
type FreeApp struct {
	Name string `json:"name"`
	URL  string `json:"url"` // its public source code
	// Here is whether it's in this computer's Applications folder.
	Here bool `json:"here"`
}

// Free is one paid program docs/Free Software.md lists, and whether you use a free one instead.
type Free struct {
	Replaces string    `json:"replaces"`
	Group    string    `json:"group"`
	Monthly  float64   `json:"monthly"`
	Annual   float64   `json:"annual"`
	Apps     []FreeApp `json:"apps"`
	// Used is what you ticked or unticked, or else whether one of Apps is installed.
	Used bool `json:"used"`
}

// AdobeAll is Creative Cloud Pro's year: nobody pays more than it for several Adobe programs.
const AdobeAll = 779.88

// gitLink is a program and its public source: GitHub, or where the project keeps it.
var gitLink = regexp.MustCompile(`\[([^\]]+)\]\((https://[^)\s]+)\)`)

// appDirs are the folders a Mac keeps its programs in; a test sets its own.
var appDirs = func() []string {
	dirs := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return dirs
}

// bundles are the programs whose file isn't called by their name.
var bundles = map[string]string{"LanguageTool": "languagetool for desktop", "OBS Studio": "obs"}

// installed is every program in dirs, by its file's name in lower case without ".app".
func installed(dirs []string) []string {
	var out []string
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if n := strings.ToLower(e.Name()); strings.HasSuffix(n, ".app") {
				out = append(out, strings.TrimSuffix(n, ".app"))
			}
		}
	}
	return out
}

// hasProgram is whether name is one of files, with or without its version ("MuseScore 4", "Ardour8", "GIMP-2.10"), but
// not a longer name that only starts alike.
func hasProgram(files []string, name string) bool {
	want := strings.ToLower(name)
	if b, ok := bundles[name]; ok {
		want = b
	}
	for _, f := range files {
		if rest, ok := strings.CutPrefix(f, want); ok && strings.Trim(rest, " -.0123456789") == "" {
			return true
		}
	}
	return false
}

// FreePath is where the programs you ticked or unticked yourself are kept.
func FreePath(root string) string { return filepath.Join(root, "data", "free-software.json") }

func freeChosen(root string) map[string]bool {
	m := map[string]bool{}
	if data, err := os.ReadFile(FreePath(root)); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	return m
}

// LoadFree reads docs/Free Software.md's table, in its order, with what this computer has installed.
func LoadFree(root string) ([]Free, error) {
	data, err := os.ReadFile(filepath.Join(root, "docs", "Free Software.md"))
	if err != nil {
		return nil, err
	}
	files, chosen := installed(appDirs()), freeChosen(root)
	out := []Free{}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if len(cells) != 5 {
			continue
		}
		f := Free{Replaces: strings.TrimSpace(cells[0]), Group: strings.TrimSpace(cells[1]), Apps: []FreeApp{}}
		if f.Annual, err = price(cells[3]); err != nil {
			continue // the header and its rule
		}
		f.Monthly, _ = price(cells[2])
		for _, l := range gitLink.FindAllStringSubmatch(cells[4], -1) {
			a := FreeApp{Name: l[1], URL: l[2], Here: hasProgram(files, l[1])}
			f.Used = f.Used || a.Here
			f.Apps = append(f.Apps, a)
		}
		if v, ok := chosen[f.Replaces]; ok {
			f.Used = v
		}
		out = append(out, f)
	}
	return out, nil
}

// SetFree ticks or unticks one paid program, by its name in the table.
func SetFree(root, replaces string, used bool) error {
	list, err := LoadFree(root)
	if err != nil {
		return err
	}
	for _, f := range list {
		if f.Replaces == replaces {
			if err := os.MkdirAll(filepath.Dir(FreePath(root)), 0o755); err != nil { // #nosec G301 -- the homelab's own data folder, made as everywhere else
				return err
			}
			return lockedfile.Update(FreePath(root), 0o600, func(old []byte) ([]byte, bool) {
				m := map[string]bool{}
				_ = json.Unmarshal(old, &m)
				if m == nil {
					m = map[string]bool{}
				}
				m[replaces] = used
				data, err := json.MarshalIndent(m, "", "  ")
				return data, err == nil
			})
		}
	}
	return errors.New("that program isn't in the list")
}

// FreeAnnual is what the free programs you use save a year; Adobe's together never more than Creative Cloud Pro. 0
// when the list is missing.
func FreeAnnual(root string) float64 {
	list, _ := LoadFree(root)
	total, adobe := 0.0, 0.0
	for _, f := range list {
		switch {
		case !f.Used:
		case f.Group == "Adobe":
			adobe += f.Annual
		default:
			total += f.Annual
		}
	}
	return total + min(adobe, AdobeAll)
}
