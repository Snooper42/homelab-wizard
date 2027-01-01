package history

import "slices"

// What is kept of an app's nightly updates going off or on, word for word:
// HeldByUpdate reads them back, in a record up to Keep old.
const (
	UpdatesOff = "Turned its nightly updates off"
	UpdatesOn  = "Turned its nightly updates on"
	// NotStarted and NotWell: it went back to the version from before, which
	// turned them off: the new one did not start, or did not run well.
	NotStarted = "Went back to the version from before its update, which did not start"
	NotWell    = "Went back to the version from before its update, which did not run well"
	// CutShort: it went back for another app's fault, its nightly updates left on.
	CutShort = "Went back to the version from before its update, which was cut short"
)

// HeldByUpdate are those of apps, all with their nightly updates off, that an
// update turned off, not a person, as far as root's record goes: an app it
// says nothing of is a person's. It can't say whose fault it was: until #1555
// one app that didn't start turned off every app beside it.
func HeldByUpdate(root string, apps []string) map[string]bool {
	by := map[string]bool{}
	for _, app := range apps {
		es, err := List(root, Filter{App: app, Limit: 500})
		if err != nil {
			continue
		}
		i := slices.IndexFunc(es, func(e Entry) bool { // the newest that says
			return e.Text == UpdatesOff || e.Text == UpdatesOn || e.Kind == "rollback" && e.Text != CutShort
		})
		if i >= 0 && (es[i].Text == NotStarted || es[i].Text == NotWell) {
			by[app] = true
		}
	}
	return by
}
