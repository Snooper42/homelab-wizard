package library

import (
	"context"
	"errors"
	"regexp"

	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/setup"
)

var aComicKey = regexp.MustCompile(`(?i)^[0-9a-f]{40}$`)

// ComicVineURL is Comic Vine's API, "" for its own address (a test's stand-in otherwise).
var ComicVineURL string

// KeepComicKey keeps the Comic Vine key found in what was pasted, once Comic Vine has taken it: a key that is wrong,
// or can't be asked about, is never kept over one that works. No error says any of it.
func KeepComicKey(ctx context.Context, pasted string, save Save) error {
	key := media.KeyIn("COMICVINE_API_KEY", pasted)
	if !aComicKey.MatchString(key) {
		return errors.New("that isn't a Comic Vine key: it's 40 letters and numbers, on Comic Vine's API page")
	}
	t := setup.Tester{Env: map[string]string{"COMICVINE_API_KEY": key}, ComicVineURL: ComicVineURL}
	if r := t.Test(ctx, "COMICVINE_API_KEY"); !r.OK {
		return errors.New(r.Message)
	}
	return save(map[string]string{"COMICVINE_API_KEY": key})
}
