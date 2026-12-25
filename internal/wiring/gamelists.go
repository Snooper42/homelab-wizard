package wiring

// ROMarrNG knows which games exist from lists in its settings folder. They
// come from the libretro project (RetroArch's), which publishes No-Intro's
// and Redump's (CC BY-SA 4.0). It reads every entry again at each search, and
// SeerrNG waits ten seconds for one: whole, the lists took 15. So each is
// kept to one entry a game, in English, with no demos, betas or cheat discs.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// gameListsURL is where the lists are; a test points it at its own.
var gameListsURL = "https://raw.githubusercontent.com/libretro/libretro-database/master/metadat/"

// gameListsAge is how old they get before Connect apps fetches them again.
const gameListsAge = 90 * 24 * time.Hour

// gameLists are the consoles offered: those Library files games for
// (tools/media/games_file.py), by the list's name and ROMarrNG's own word for
// the console, which is also the folder it puts a game in.
var gameLists = []struct{ from, name, console string }{
	{"no-intro", "Nintendo - Nintendo Entertainment System", "nes"},
	{"no-intro", "Nintendo - Family Computer Disk System", "fds"},
	{"no-intro", "Nintendo - Super Nintendo Entertainment System", "snes"},
	{"no-intro", "Nintendo - Game Boy", "gb"},
	{"no-intro", "Nintendo - Game Boy Color", "gbc"},
	{"no-intro", "Nintendo - Game Boy Advance", "gba"},
	{"no-intro", "Nintendo - Nintendo DS", "nds"},
	{"no-intro", "Nintendo - Nintendo 3DS", "3ds"},
	{"no-intro", "Nintendo - Nintendo 64", "n64"},
	{"redump", "Nintendo - GameCube", "ngc"},
	{"redump", "Nintendo - Wii", "wii"},
	{"no-intro", "Sega - Master System - Mark III", "sms"},
	{"no-intro", "Sega - Mega Drive - Genesis", "genesis-slash-megadrive"},
	{"no-intro", "Sega - 32X", "sega32"},
	{"no-intro", "Sega - Game Gear", "gamegear"},
	{"redump", "Sega - Mega-CD - Sega CD", "segacd"},
	{"redump", "Sega - Saturn", "saturn"},
	{"redump", "Sega - Dreamcast", "dc"},
	{"redump", "Sony - PlayStation", "psx"},
	{"redump", "Sony - PlayStation 2", "ps2"},
	{"redump", "Sony - PlayStation Portable", "psp"},
	{"no-intro", "NEC - PC Engine - TurboGrafx 16", "turbografx16--1"},
	{"no-intro", "Atari - 2600", "atari2600"},
	{"no-intro", "Atari - 7800", "atari7800"},
	{"no-intro", "Atari - Lynx", "lynx"},
	{"no-intro", "SNK - Neo Geo Pocket", "neo-geo-pocket"},
	{"no-intro", "SNK - Neo Geo Pocket Color", "neo-geo-pocket-color"},
}

// GameConsoles are ROMarrNG's folders, one for each console.
func GameConsoles() []string {
	out := make([]string, len(gameLists))
	for i, l := range gameLists {
		out[i] = l.console
	}
	return out
}

var (
	gameName  = regexp.MustCompile(`(?m)^\s*name "([^"]*)"`)
	inParens  = regexp.MustCompile(`\(([^)]*)\)`)
	notAGame  = regexp.MustCompile(`(?i)\([^)]*\b(beta|proto|prototype|demo|sample|kiosk|promo|test program|program|debug|update|dlc|addon|add-on|pirate|enhancement chip|video|tech demo|preview|trial|taikenban|alt)\b[^)]*\)|\[bios\]|\[b\]|^(action replay|gameshark|codebreaker|cheat|xploder)|\bdemo dis[ck]\b|\bdownload play\b`)
	gameFirst = regexp.MustCompile(`(?m)^game \(`)
)

// gameRegions are where an English release comes from, the best first.
var gameRegions = []string{"usa", "world", "europe", "united kingdom", "uk", "australia", "canada"}

// slimGameList keeps one English release of each game: the best region's, and
// of those the plainest name.
func slimGameList(data string) (string, int) {
	at := gameFirst.FindStringIndex(data)
	if at == nil {
		return "", 0
	}
	type entry struct {
		rank int
		name string
		text string
	}
	best := map[string]entry{}
	for _, text := range strings.Split("\n"+data[at[0]:], "\ngame (")[1:] {
		m := gameName.FindStringSubmatch(text)
		if m == nil || notAGame.MatchString(m[1]) {
			continue
		}
		name := m[1]
		notes := inParens.FindAllStringSubmatch(name, -1)
		region := -1
		for i, r := range gameRegions {
			if slices.ContainsFunc(notes[:min(2, len(notes))], func(n []string) bool {
				return slices.Contains(strings.Split(strings.ToLower(n[1]), ", "), r)
			}) {
				region = i
				break
			}
		}
		title, _, _ := strings.Cut(name, " (")
		title = strings.ToLower(strings.TrimSpace(title))
		if region < 0 || title == "" {
			continue
		}
		e := entry{region*100 + len(notes), name, text}
		if had, ok := best[title]; !ok || e.rank < had.rank || (e.rank == had.rank && e.name < had.name) {
			best[title] = e
		}
	}
	var b strings.Builder
	b.WriteString(strings.TrimSpace(data[:at[0]]) + "\n")
	for _, k := range slices.Sorted(maps.Keys(best)) {
		b.WriteString("\ngame (" + strings.TrimRight(best[k].text, "\n") + "\n")
	}
	return b.String(), len(best)
}

// gameListsIn fetches what's missing or old into dir. A list that can't be
// fetched keeps its last copy. fetched says how many are new.
func (w *Wirer) gameListsIn(ctx context.Context, dir string) (fetched int, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	have := 0
	var failed error
	for _, l := range gameLists {
		path := filepath.Join(dir, l.name+".dat")
		fi, statErr := os.Stat(path)
		if statErr == nil {
			have++
			if time.Since(fi.ModTime()) < gameListsAge {
				continue
			}
		}
		if failed != nil && statErr == nil {
			continue // offline: its last copy does
		}
		data, err := w.gameList(ctx, l.from, l.name)
		if err == nil {
			err = writeWhole(path, data)
		}
		if err != nil {
			failed = err
			if have == 0 {
				break // nothing answers
			}
			continue
		}
		if statErr != nil {
			have++
		}
		fetched++
	}
	if have == 0 {
		return 0, fmt.Errorf("the lists of games couldn't be fetched: %w", failed)
	}
	return fetched, nil
}

func (w *Wirer) gameList(ctx context.Context, from, name string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, gameListsURL+from+"/"+url.PathEscape(name)+".dat", nil)
	if err != nil {
		return "", err
	}
	resp, err := (&http.Client{Timeout: time.Minute}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", name, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return "", err
	}
	slim, n := slimGameList(string(data))
	if n == 0 {
		return "", errors.New(name + ": no games in its list")
	}
	return slim, nil
}

// writeWhole puts a file in place in one step, so ROMarrNG never reads half.
func writeWhole(path, data string) error {
	part := path + ".part"
	if err := os.WriteFile(part, []byte(data), 0o644); err != nil {
		return err
	}
	if err := os.Rename(part, path); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}
