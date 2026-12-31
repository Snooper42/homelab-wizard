package outside

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// given are the examples Homepage writes in a new bookmarks.yaml: nobody
// put them there.
var given = map[string]bool{"https://github.com": true, "https://reddit.com": true, "https://youtube.com": true}

// FromHomepage reads the bookmarks of a Homepage's bookmarks.yaml, as links
// that can be added: groups of names, each with its href. Of each only its
// name and address are read; none is there when the file isn't.
func FromHomepage(file string, have []Address) (Kuma, error) {
	k := Kuma{Found: []Address{}}
	data, err := os.ReadFile(file) // #nosec G304 -- Homepage's own file in the homelab folder
	if errors.Is(err, fs.ErrNotExist) {
		return k, nil
	}
	if err != nil {
		return k, err
	}
	var groups []map[string][]map[string][]struct {
		Href string `yaml:"href"`
	}
	if yaml.Unmarshal(data, &groups) != nil {
		// Its own words quote the file, which may hold an address with a password.
		return k, errors.New("bookmarks.yaml isn't written as Homepage's are, so it can't be read")
	}
	names, places := map[string]bool{}, map[string]bool{}
	for _, a := range have {
		names[strings.ToLower(a.Name)], places[strings.TrimSuffix(a.Address, "/")] = true, true
	}
	for _, group := range groups {
		for _, list := range group {
			for _, item := range list {
				for name, links := range item {
					for _, l := range links {
						a := Address{Name: strings.Join(strings.Fields(name), " "), Address: strings.TrimSpace(l.Href), Quiet: true}
						place := strings.TrimSuffix(a.Address, "/")
						switch {
						case given[place]:
						case places[place]:
							k.Already++
						case a.Name == "" || len([]rune(a.Name)) > maxName || names[strings.ToLower(a.Name)] || a.check() != nil:
							k.Left = append(k.Left, a.Name)
						default:
							names[strings.ToLower(a.Name)], places[place] = true, true
							k.Found = append(k.Found, a)
						}
					}
				}
			}
		}
	}
	return k, nil
}
