package mediacmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

const mediaUsage = `homelab media: Library, your music, books, films, TV, and audiobooks sorted, tagged, and lean

  homelab media [status] [--json]          each library, the lock, and the last runs
  homelab media preflight [--json]         what Tidy Up needs on this machine, with the fixes
  homelab media install python [--yes]     the Python music needs, with Homebrew or winget
  homelab media install ffmpeg [--yes]     fetch ffmpeg and ffprobe for Tidy Up alone (a pinned,
                                           checked build in ~/.homelab-media/bin): no Terminal
  homelab media <library> <action> [...]   run an engine; library is music, books, movies, tv, or audiobooks
      music       scan, run, finalize, verify, free-space, navidrome-cleanup, playlists,
                  lyrics [--check], genres [--apply], genre-counts, explicit [--apply]
                  (clean albums swapped for explicit ones from Soulseek), cleanup (copies, artists
                  under several names, missing songs, leftovers) and cleanup names|twice|artists|albums|loose --apply
                  to set that part right, undo, delete-backup,
                  file <paths>, status
      books       review [--skip 12,34], apply, undo, genre-counts, status,
                  build [--yes] (a Calibre library from a folder of books with none)
      movies, tv  scan, run (into Tdarr's queue), collect, dedupe, leftovers, posters, file <paths>, genre-counts, status,
                  series [--apply] (movies: a collection in Jellyfin for each film series), series-undo <run>,
                  letgo <names> (to %[1]s: Library's Keep or let go)
      audiobooks  scan, run (one .m4b a book), file <paths>, match (through Audiobookshelf), undo,
                  shelf (author pictures, narrators' names, series and collections there:
                  a look; pictures|narrators|series|collections --apply sets that part right), shelf-undo <run>, status
      comics      scan (match against Comic Vine; changes nothing), file [--apply] (as the scan
                  matched, Comic Vine's details written in), undo [--apply], status
      games       scan (what filing would move; changes nothing), file [--apply] (into the
                  folders RomM reads), undo [--apply] (the last filing), status,
                  bios [PATH... --apply] (which consoles have theirs; from a folder or zip),
                  connect (RomM, so it shows what's filed by itself)
  homelab media inbox [--apply]            file what's finished downloading in Downloads
  homelab media inbox undo <id>            put one download What I did today filed back where it was
  homelab media inbox name <path> movie "<title>" [<year>]
  homelab media inbox name <path> episode "<show>" <season> [<episode>]
  homelab media inbox name <path> album <MusicBrainz release id>
                                           file a download Tidy Up couldn't place, as you name it
  homelab media inbox leave <path>...      leave downloads be: Tidy Up never files them
  homelab media inbox keep <path>          songs already in the library: file them all the same
  homelab media inbox discard <path>       a download Needs you lists: to %[1]s
  homelab media inbox music <path>         an album taken for an audiobook: its songs into music
  homelab media inbox organize <library> <path>... [--apply]
                                           file files you chose into music, movies, tv, books,
                                           audiobooks (or auto) now, with Undo, as a download is
  homelab media scrub [--apply]            sweep leftovers whose film, song or book is gone
  homelab media podcasts status|tend       Audiobookshelf's podcasts: what each is missing, asked for (tend)
  homelab media tdarr setup [--apply]      Tdarr's space-saving libraries for films and TV
  homelab media fix [--apply]              names, tags and extra copies set right in every library
  homelab media fix undo [<part>]          put back what the last fix did
  homelab media restore <run> [--yes]      put back what one run put in %[1]s (Undo on Tidy Up)
  homelab media empty-trash <drive> [--apply]
                                           deletes Library's trash on a drive for good (.tidy-trash)
  homelab media arr [--apply]              Sonarr, Radarr and Lidarr stop renaming and importing:
                                           Tidy Up files their downloads instead

  --events json   one JSON object per line, for apps (the engines' own events)
  --yes           the step that asks (finalize, undo, apply) goes ahead: only after you agreed
  --background    run it detached; it outlives this window (scripts/logs/media)

Whatever is thrown away goes to %[1]s, never straight away. One job moves files at a time
(homelab.media.lock); while it does, the nightly updates leave the media apps and Duplicati waits.
`

// media runs Tidy Up (internal/media and the engines in tools/media).
func (h *Cmd) Media(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "status" {
		return h.mediaStatus(ctx, args)
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprintf(h.UI.Out, mediaUsage, media.TrashName(runtime.GOOS))
		return nil
	case "preflight":
		return h.mediaPreflight(ctx, args[1:])
	case "install":
		return h.mediaInstall(ctx, args[1:])
	case "inbox":
		// What I did today's Undo, and Needs a look's answers: homelab media
		// inbox undo <id>, name <path> movie|episode|album ..., leave <path>.
		// organize <library> <path>...: what was dropped on Library, filed now.
		if len(args) > 1 && (args[1] == "undo" || args[1] == "name" || args[1] == "leave" || args[1] == "keep" || args[1] == "discard" || args[1] == "music" || args[1] == "organize") {
			return h.mediaEngine(ctx, "inbox", args[1], args[2:])
		}
		return h.mediaEngine(ctx, "inbox", "scan", args[1:])
	case "scrub":
		return h.mediaEngine(ctx, "scrubber", "scan", args[1:])
	case "tdarr":
		if len(args) < 2 || args[1] != "setup" {
			return errors.New("homelab media tdarr setup [--apply]")
		}
		return h.mediaEngine(ctx, "tdarr", "setup", args[2:])
	case "arr":
		return h.mediaArr(ctx, args[1:])
	case "restore":
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			return errors.New("homelab media restore <run> [--yes]: the run is in Library's record (data/media.json)")
		}
		return h.mediaEngine(ctx, "trash", "restore", args[1:])
	case "empty-trash":
		return h.emptyTrash(args[1:])
	case "requests":
		return errors.Join(h.tendWhole(ctx), h.tendBooks(ctx, time.Now()), h.tendGames(ctx, time.Now()), h.tendAudiobooks(ctx, time.Now()), h.tendMusic(ctx, time.Now()), h.tendRequests(ctx, time.Now()))
	case "tick":
		// --inside: the agent runs it itself. Library's jobs are then processes of their own, as Stop ends the one that
		// holds Library's lock.
		if slices.Contains(args[1:], "--inside") {
			return h.mediaTick(ctx, h.mediaOwnProcess)
		}
		return h.mediaTick(ctx, h.mediaEngine)
	case "fix":
		return h.mediaFix(ctx, args[1:])
	case "podcasts":
		// Audiobookshelf's podcasts: status says what tend would ask for and
		// put back; tend does it (the agent, every half hour).
		if len(args) < 2 || args[1] != "status" && args[1] != "tend" {
			return errors.New("homelab media podcasts status|tend")
		}
		return h.mediaEngine(ctx, "podcasts", args[1], args[2:])
	}
	if args[0] != "games" && !slices.Contains(media.Kinds, args[0]) {
		fmt.Fprintf(h.UI.Out, mediaUsage, media.TrashName(runtime.GOOS))
		return fmt.Errorf("no %q in Library", args[0])
	}
	if len(args) < 2 {
		return fmt.Errorf("homelab media %s <%s>", args[0], strings.Join(media.Actions(args[0]), "|"))
	}
	// Songs that read differently were listened to, and play: only the record of how they read changes.
	if args[0] == "music" && args[1] == "fine" {
		return media.SongsFine(h.Root)
	}
	if args[0] == "games" && args[1] == "connect" {
		return h.connectRomm(ctx)
	}
	return h.mediaEngine(ctx, args[0], args[1], args[2:])
}

// mediaFlags takes homelab's own flags out of an engine's: --events,
// --yes, --background; the rest go to the engine as they are.
type mediaFlags struct {
	events, yes, background, apply bool
	rest                           []string
}

func parseMediaFlags(args []string) mediaFlags {
	var f mediaFlags
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--events" && i+1 < len(args):
			f.events = args[i+1] == "json"
			i++
		case a == "--events=json":
			f.events = true
		case a == "--yes" || a == "-y":
			f.yes = true
		case a == "--background":
			f.background = true
		case a == "--apply":
			f.apply = true
			f.rest = append(f.rest, a)
		default:
			f.rest = append(f.rest, a)
		}
	}
	return f
}

// lockFlags are the flags a job's lock keeps, so the screen's Carry on runs
// it as it was: only the ones the screen sends (app/tidy.go's
// tidyScreenArgs), each once, never a path, a name or an id.
func lockFlags(rest []string) []string {
	out := []string{}
	for _, a := range rest {
		if (a == "--apply" || a == "--check" || a == "--tidy") && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// mediaPython finds Python, or says how to get it.
func (h *Cmd) mediaPython(ctx context.Context) ([]string, error) {
	if py := os.Getenv("HOMELAB_PYTHON"); py != "" {
		return strings.Fields(py), nil
	}
	p := MediaProbe()
	py, _ := p.Python(ctx)
	if py == nil {
		for _, c := range media.Preflight(ctx, p, h.EnvMap(), HomeDir()) {
			if c.ID == "python" {
				return nil, fmt.Errorf("Library needs Python 3.8 or newer. %s", c.Fix)
			}
		}
	}
	return py, nil
}

// mediaProbe looks at this machine for Tidy Up's checks; tests replace it.
var MediaProbe = media.DefaultProbe

func HomeDir() string {
	home, _ := os.UserHomeDir()
	return home
}

// mediaSettings writes homelab_media.json from .env and what's installed.
func (h *Cmd) mediaSettings(ctx context.Context, py []string) error {
	_, err := media.Write(h.Root, media.Settings(h.mediaInputs(ctx, py)))
	return err
}

// mediaInputs is what the engines' settings are made from: .env and what's installed.
func (h *Cmd) mediaInputs(ctx context.Context, py []string) media.Inputs {
	env := h.EnvMap()
	installed := map[string]bool{}
	if client, err := h.Docker(ctx); err == nil {
		if containers, err := client.Containers(ctx); err == nil {
			report := detect.Analyze(h.Catalog, containers)
			for _, a := range h.Catalog.Apps {
				if st, _ := report.State(a.ID); st == detect.Running || st == detect.Stopped {
					installed[a.ID] = true
				}
			}
		}
	}
	probe := MediaProbe()
	gpu, _ := probe.GPU(ctx)
	in := media.Inputs{Root: h.Root, Env: env, Home: HomeDir(), Installed: func(id string) bool { return installed[id] },
		NativeJellyfin: !installed["jellyfin-container"] && PortAnswers(or(env["JELLYFIN_PORT"], "8096")),
		GPU:            gpu, Record: media.LoadRecord(h.Root), LocalEngine: probe.LocalEngine(ctx, py)}
	in.CalibreDir, _ = media.CalibreDir(probe, env, HomeDir())
	in.Room = mediaRoom(h.Root, HomeDir(), env, time.Now())
	return in
}

func or(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

// portAnswers reports whether something listens on a port of this machine.
var PortAnswers = func(port string) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func off(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "false" || v == "0" || v == "no" || v == "off"
}
