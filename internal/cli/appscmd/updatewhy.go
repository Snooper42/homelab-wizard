package appscmd

import (
	"errors"
	"regexp"
)

// updateWhys are what Docker and the copy say when an app isn't updated, and
// the same in a few words, with what to put right: as Update apps says it on
// its rows (updateWhy in web/src/status/UpdateRows.tsx).
var updateWhys = []struct {
	said *regexp.Regexp
	why  string
}{
	{regexp.MustCompile(`(?i)no space left`), "the disk is full, so free some space first"},
	{regexp.MustCompile(`(?i)download limit|too ?many ?requests`), "too many downloads today"},
	{regexp.MustCompile(`(?i)refused the download|image download from .* was refused`), "its download was refused"},
	{regexp.MustCompile(`(?i)image registry`), "where it's downloaded from didn't answer"},
	{regexp.MustCompile(`(?i)could not reach|no such host|i/o timeout|connection refused|network is unreachable`), "it couldn't be downloaded, so check the internet connection"},
	{regexp.MustCompile(`(?i)database is damaged`), "its library's database is damaged"},
	{regexp.MustCompile(`(?i)changed while it was copied`), "it was busy"},
	{regexp.MustCompile(`(?i)operation not permitted|permission denied`), "its files couldn't be read"},
	{regexp.MustCompile(`(?i)media drive .* is not mounted|source path does not exist|no such file or directory`), "one of its folders is missing, so check its drive is plugged in"},
}

// notMovedWhy is why an app stayed on its old version, in a few words; held,
// its nightly updates were turned off as it was put back.
func notMovedWhy(err error, held bool) string {
	switch {
	case errors.Is(err, errNoTunnel):
		return "the VPN isn't connected, so fix Gluetun first"
	case errors.Is(err, errNeededDown):
		return "an app it needs isn't running well"
	case errors.As(err, new(needsErr)):
		var needs needsErr
		errors.As(err, &needs)
		return needs.Error()
	case errors.Is(err, errNewNotUp) && held:
		return "its new version didn't start, so the old one is back. Nightly updates are off for it: turn them on from its page"
	case errors.Is(err, errNewNotUp):
		return "its new version didn't start, so check it's running on its page"
	}
	for _, w := range updateWhys {
		if w.said.MatchString(err.Error()) {
			return w.why
		}
	}
	return "something went wrong"
}
