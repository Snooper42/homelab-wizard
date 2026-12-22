package finance

import (
	"slices"
	"strings"
	"time"
)

// SavedReport is what Reports was narrowed to, kept under a name to open again: a stretch (or two days typed), one
// account, one tag. Only the choices are kept, never a sum: it's read afresh each time.
type SavedReport struct {
	Name string `json:"name"`
	// Stretch is one of Reports' own ("month", "last", "three", "year", "before", "all"), which moves with the day, or
	// "dates" for From to To (YYYY-MM-DD).
	Stretch string `json:"stretch"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	Account string `json:"account,omitempty"`
	Tag     string `json:"tag,omitempty"`
}

var stretches = []string{"month", "last", "three", "year", "before", "all", "dates"}

// cleanReports keeps each named report once (whatever its case, the last saved), in the order saved. One of an account
// that went, or of days that are none, goes with them.
func cleanReports(in []SavedReport, accounts []Account) []SavedReport {
	var out []SavedReport
	for _, r := range in {
		r.Name, r.Tag = strings.TrimSpace(r.Name), strings.TrimSpace(r.Tag)
		if letters := []rune(r.Name); len(letters) > 40 {
			r.Name = strings.TrimSpace(string(letters[:40]))
		}
		if r.Stretch != "dates" {
			r.From, r.To = "", ""
		} else if !isDay(r.From) || !isDay(r.To) {
			continue
		}
		if r.Name == "" || !slices.Contains(stretches, r.Stretch) ||
			r.Account != "" && !slices.ContainsFunc(accounts, func(a Account) bool { return a.ID == r.Account }) {
			continue
		}
		if i := slices.IndexFunc(out, func(x SavedReport) bool { return strings.EqualFold(x.Name, r.Name) }); i >= 0 {
			out[i] = r
		} else {
			out = append(out, r)
		}
	}
	return out
}

func isDay(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}
