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
// that no other app here depends on; and once every app of a stack goes, the
// helpers no app lists (Immich's machine learning, Nextcloud's cron). here are
// the services with a container.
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
				if !ok || h.native != nil || !h.Internal() || h.File != a.File || slices.Contains(going, d) {
					continue
				}
				needed := slices.ContainsFunc(here, func(other string) bool {
					o, ok := c.byID[other]
					return ok && !slices.Contains(going, other) && slices.Contains(o.DependsOn, d)
				})
				if needed {
					continue
				}
				// One with no container left still leads to its own: a database behind a part that is gone.
				if going, more = append(going, d), true; slices.Contains(here, d) {
					out = append(out, h)
				}
			}
		}
		for _, id := range here {
			h, ok := c.byID[id]
			if !ok || slices.Contains(going, id) || !c.unlisted(h) || slices.ContainsFunc(here, func(other string) bool {
				o, ok := c.byID[other]
				return ok && !slices.Contains(going, other) && o.File == h.File && (!o.Internal() || slices.Contains(o.DependsOn, id))
			}) || !slices.ContainsFunc(going, func(g string) bool { a, ok := c.byID[g]; return ok && a.File == h.File }) {
				continue
			}
			going, out, more = append(going, id), append(out, h), true
		}
	}
	return out
}

// unlisted says h is a stack's helper that no app with a page depends on.
func (c *Catalog) unlisted(h *App) bool {
	if h.native != nil || !h.Internal() || h.Stack() == "" {
		return false
	}
	for _, a := range c.byID {
		if a.File == h.File && !a.Internal() && slices.Contains(c.Needs(a.ID), h.ID) {
			return false
		}
	}
	return true
}

// Helps says helper stops and starts with the app id (HelpersLeft).
func (c *Catalog) Helps(helper, id string) bool {
	h, ok := c.byID[helper]
	a, here := c.byID[id]
	return ok && here && helper != id && h.Internal() && h.File == a.File && (slices.Contains(c.Needs(id), helper) || c.unlisted(h))
}
