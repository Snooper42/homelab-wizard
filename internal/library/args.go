// What a job may be run with: the screen's arguments, checked before homelab media sees them.

package library

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

// Args is the homelab command line for one of the screen's jobs; staged are the paths of what
// waits to be organized, by ID (the window's own: a drop, Choose files…).
func Args(kind, action string, args []string, yes bool, staged func(ids []string) ([]string, error)) ([]string, error) {
	var cli []string
	switch kind {
	case "inbox":
		cli = []string{"media", "inbox"}
		if action == "undo" || NeedsAnswer(action) || action == "organize" {
			cli = append(cli, action)
		}
	case "scrubber":
		cli = []string{"media", "scrub"}
	case "tdarr":
		cli = []string{"media", "tdarr", "setup"}
	case "arr":
		return []string{"media", "arr", "--apply"}, nil
	case "trash":
		cli = []string{"media", "restore"}
	case "fix":
		return fixArgs(action, args)
	case "install":
		// The Install button beside a missing tool: ffmpeg and music's Python are what it fetches.
		if action != "ffmpeg" && action != "python" {
			return nil, fmt.Errorf("no install of %q in Library", action)
		}
		cli = []string{"media", "install", action}
	default:
		if kind == "music" && action == "fine" {
			return []string{"media", "music", "fine"}, nil
		}
		if _, err := media.Lookup(kind, action); err != nil {
			return nil, err
		}
		cli = []string{"media", kind, action}
	}
	rest, err := screenArgs(kind, action, args, staged)
	if err != nil {
		return nil, err
	}
	cli = append(cli, rest...)
	cli = append(cli, "--events", "json")
	if yes {
		cli = append(cli, "--yes")
	}
	return cli, nil
}

// What the screen sends a job besides its kind and action: Undo's run, the
// books' ids to leave alone, --apply or --check, and music lyrics' --tidy. Anything else (another
// library, other settings, files of the page's choosing) is refused, so a
// bug in the page can't point Tidy Up at any folder but the libraries.
var (
	tidyRunID = regexp.MustCompile(`^[a-z]+(-[a-z]+)+-[0-9]+$`)
	tidyIDs   = regexp.MustCompile(`^[0-9]+(,[0-9]+)*$`)
	// tidyFiledID is one line of What I did today (inbox.py's describe).
	tidyFiledID = regexp.MustCompile(`^[0-9a-f]{12}$`)
	// cleanupRow is one line of Music cleanup's look (music_tidy_cleanup.py), an artist's with the name to keep.
	cleanupRow = regexp.MustCompile(`^[0-9a-f]{12}(=[^\x00-\x1f]{1,300})?$`)
)

// ChosenBios stands for what TidyChooseBios last picked, wherever the page names it.
const ChosenBios = "chosen"

func screenArgs(kind, action string, args []string, staged func([]string) ([]string, error)) ([]string, error) {
	var out []string
	runs := 0
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--yes" || a == "-y" || a == "--background":
			// the screen's yes is its own argument
		case a == "--apply" || a == "--check":
			out = append(out, a)
		case a == "--tidy" && kind == "music" && action == "lyrics":
			// Tidy lyrics: the songs' own lyrics set right, on this computer.
			out = append(out, a)
		case a == "--skip" && i+1 < len(args) && tidyIDs.MatchString(args[i+1]):
			out = append(out, a, args[i+1])
			i++
		case action == "letgo" && a != "" && !strings.ContainsAny(a, `/\`) && !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "."):
			// A film's or show's own folder, by name: Prepare holds each to what was marked.
			out = append(out, a)
		case kind == "music" && action == "cleanup" && (i == 0 && (a == "names" || a == "twice" || a == "artists" || a == "albums" || a == "loose") || i > 0 && cleanupRow.MatchString(a)):
			// The part set right, and the lines ticked: the engine holds each to what it finds itself.
			out = append(out, a)
		case kind == "trash" && tidyRunID.MatchString(a):
			out = append(out, a)
			runs++
		case kind == "inbox" && action == "undo" && tidyFiledID.MatchString(a):
			out = append(out, a)
			runs++
		case kind == "inbox" && action == "organize" && i == 0:
			// Organize: the library, then what waits for it, by ID (tidydrop.go): never a path of the page's.
			if !slices.Contains(OrganizeKinds, a) {
				return nil, fmt.Errorf("Library doesn't organize into %q", a)
			}
			var ids []string
			for _, x := range args[1:] {
				if x == "--apply" {
					out = append(out, x)
				} else {
					ids = append(ids, x)
				}
			}
			paths, err := staged(ids)
			if err != nil {
				return nil, err
			}
			return append(append([]string{a}, paths...), out...), nil
		case kind == "games" && action == "bios" && a == ChosenBios:
			// The folder or zip just picked on this computer (app's TidyChooseBios): never a path of the page's.
			paths, err := staged([]string{a})
			if err != nil {
				return nil, err
			}
			out = append(out, paths...)
		case kind == "inbox" && NeedsAnswer(action) && i == 0:
			// Needs a look's answers: the download (one Needs a look listed:
			// TidyRun checks), then for name what it is, in the person's words.
			rest, err := tidyNameArgs(action, args)
			if err != nil {
				return nil, err
			}
			return append(out, rest...), nil
		default:
			return nil, fmt.Errorf("Library doesn't run a job with %q", a)
		}
	}
	if kind == "inbox" && NeedsAnswer(action) {
		return nil, errors.New("Library doesn't run that: which download?")
	}
	if (kind == "trash" || kind == "inbox" && action == "undo") && runs != 1 {
		return nil, errors.New("Undo puts back one run at a time")
	}
	return out, nil
}

// tidyNameArgs are Needs a look's: leave <path>..., or name <path> movie
// <title> [<year>] / episode <show> <season> [<episode>] / album <MusicBrainz
// release id>. A word that looks
// like a flag is refused, so a title can't turn into --library.
// NeedsAnswer is one of Needs a look's answers for a download it lists: name it, leave it, keep both (file
// songs the library has already), trash it, or move music taken for an audiobook to Music.
func NeedsAnswer(action string) bool {
	return action == "name" || action == "leave" || action == "keep" || action == "discard" || action == "music"
}

func tidyNameArgs(action string, args []string) ([]string, error) {
	bad := errors.New("Library doesn't run that: say what it is")
	if len(args) == 0 || !filepath.IsAbs(args[0]) {
		return nil, bad
	}
	if action == "leave" {
		// Leave all: several at once, for no file is touched.
		for _, a := range args {
			if !filepath.IsAbs(a) {
				return nil, bad
			}
		}
		return args, nil
	}
	if action != "name" {
		if len(args) != 1 {
			return nil, bad
		}
		return args, nil
	}
	// Choose album: the album picked, by its MusicBrainz id and nothing else.
	if len(args) >= 2 && args[1] == "album" {
		if len(args) != 3 || !media.IsReleaseID(args[2]) {
			return nil, bad
		}
		return args, nil
	}
	if len(args) < 3 || (args[1] != "movie" && args[1] != "episode") || strings.TrimSpace(args[2]) == "" {
		return nil, bad
	}
	nums := args[3:]
	if len(nums) > 2 || args[1] == "movie" && len(nums) > 1 || args[1] == "episode" && len(nums) == 0 {
		return nil, bad
	}
	for _, a := range append([]string{args[2]}, nums...) {
		if strings.HasPrefix(strings.TrimSpace(a), "-") {
			return nil, bad
		}
	}
	for _, n := range nums {
		if !tidyNumber.MatchString(n) {
			return nil, bad
		}
	}
	return args, nil
}

var tidyNumber = regexp.MustCompile(`^[0-9]{1,4}$`)
