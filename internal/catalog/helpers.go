package catalog

import "slices"

// Needs are the containers the app's own depend on, and theirs in turn.
func (c *Catalog) Needs(id string) []string {
	var out []string
	var walk func(string)
	walk = func(id string) {
		a, ok := c.byID[id]
		if !ok {
			return
		}
		for _, d := range a.DependsOn {
			if !slices.Contains(out, d) {
				out = append(out, d)
				walk(d)
			}
		}
	}
	walk(id)
	return out
}

// HelpersLeft are the helpers that nothing here needs once the apps ids are
// gone: a database or a cache in the same project, with no page of its own,
// that no other app here depends on. here are the services with a container.
func (c *Catalog) HelpersLeft(ids, here []string) []*App {
	going := slices.Clone(ids)
	var out []*App
	for more := true; more; {
		more = false
		for _, id := range slices.Clone(going) {
			a, ok := c.byID[id]
			if !ok || a.native != nil {
				continue
			}
			for _, d := range a.DependsOn {
				h, ok := c.byID[d]
				if !ok || h.native != nil || !h.Internal() || h.File != a.File || slices.Contains(going, d) || !slices.Contains(here, d) {
					continue
				}
				needed := slices.ContainsFunc(here, func(other string) bool {
					o, ok := c.byID[other]
					return ok && !slices.Contains(going, other) && slices.Contains(o.DependsOn, d)
				})
				if !needed {
					going, out, more = append(going, d), append(out, h), true
				}
			}
		}
	}
	return out
}
