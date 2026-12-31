package setup

// Asked is what an app said about its step when it was asked (qBittorrent
// and the VPN, Prowlarr's search sites).
type Asked struct {
	// Read: it answered. The download apps rest by day, and one at rest (or
	// that didn't answer) says nothing about its step.
	Read bool `json:"-"`
	Done bool `json:"-"`
	// Title is the step's, where how it isn't done changes it.
	Title string `json:"title,omitempty"`
	Said  string `json:"said"`
	Wire  bool   `json:"-"` // Connect apps puts it right
	Open  string `json:"-"` // the page to put it right on
	// Passing: not done, but it may mend by itself (search sites that are
	// blocked a while), so it isn't still so once the app rests.
	Passing bool `json:"-"`
	// Kept: said the last time it could be asked, not now.
	Kept bool `json:"-"`
}

// Remember is what to show for step id: a, when the app answered, noted if
// it isn't done; else what was noted, so a known failure stays while the app
// rests. A pass is never noted: it only takes the note away, as nothing that
// wasn't read just now is said to be fine.
func Remember(root, id string, a Asked) Asked {
	kept, noted := load(root).Asked[id]
	if !a.Read {
		if noted {
			return Asked{Read: true, Kept: true, Title: kept.Title, Said: kept.Said}
		}
		return a
	}
	note := Asked{Title: a.Title, Said: a.Said}
	keep := !a.Done && !a.Passing
	if keep == noted && (!keep || kept == note) {
		return a
	}
	// Not written (a full disk): the note is as it was, and tried again next time.
	_ = change(root, func(f *saved) bool {
		if keep {
			if f.Asked == nil {
				f.Asked = map[string]Asked{}
			}
			f.Asked[id] = note
		} else {
			delete(f.Asked, id)
		}
		return true
	})
	return a
}
