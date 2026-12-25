package wiring

import (
	"regexp"
	"sort"
	"strings"
)

// A link in a few words, for a screen that lists them under their app: the
// link's text without its app's name, as the rule it sets ("Library: /tv").
var labels = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`^signs in with the login in Sign-in details$`), "Sign-in"},
	{regexp.MustCompile(`^keeps its library in (.+)$`), "Library: $1"},
	{regexp.MustCompile(`^stops importing with under (\d+) GB free on the drive$`), "Min free space: $1 GB"},
	{regexp.MustCompile(`^skips foreign dubs with no English$`), "Foreign dubs: skipped"},
	{regexp.MustCompile(`^sends indexers to (.+)$`), "Indexers to $1"},
	{regexp.MustCompile(`^is the first download client for (.+)$`), "First download client for $1"},
	{regexp.MustCompile(`^is the download client for (.+)$`), "Download client for $1"},
	{regexp.MustCompile(`^fetches subtitles for (.+)$`), "Subtitles for $1"},
	{regexp.MustCompile(`^sends requests to (.+)$`), "Requests to $1"},
	{regexp.MustCompile(`^stops renaming files$`), "Renaming: off"},
	{regexp.MustCompile(`^leaves finished downloads for Library$`), "Finished downloads: Library"},
	{regexp.MustCompile(`^waits (\d+) minutes for Usenet before taking a torrent$`), "Usenet first: $1 min"},
	{regexp.MustCompile(`^takes a torrent at once until there's a Usenet server$`), "Torrents at once"},
	{regexp.MustCompile(`^downloads (.+)$`), "Quality: $1"},
	{regexp.MustCompile(`^stops sharing once a download is finished$`), "Sharing: stops when done"},
	{regexp.MustCompile(`^takes the VPN's forwarded port by itself$`), "Port: the VPN's"},
	{regexp.MustCompile(`^is set up in Prowlarr$`), "In Prowlarr"},
	{regexp.MustCompile(`^keeps downloads in (.+)$`), "Downloads: $1"},
	{regexp.MustCompile(`^downloads from your Usenet server$`), "Usenet server"},
	{regexp.MustCompile(`^finds books with your Hardcover key$`), "Books: Hardcover"},
	{regexp.MustCompile(`^sends to Kindle from your mail account$`), "Send to Kindle"},
	{regexp.MustCompile(`^'s links open at (.+)$`), "Links open at $1"},
}

// describe gives a link its app and its label: the app is the one whose name
// starts the text (the longest, so "Lidarr" never takes "Lidarr Extended").
func (w *Wirer) describe(l *Link) {
	names := make([]App, 0, len(w.Apps))
	for _, a := range w.Apps {
		names = append(names, a)
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i].Name) > len(names[j].Name) })
	for _, a := range names {
		if a.Name != "" && strings.HasPrefix(l.Text, a.Name) && (len(l.Text) == len(a.Name) || strings.ContainsAny(l.Text[len(a.Name):len(a.Name)+1], " '")) {
			l.App = a.ID
			l.Label = labelOf(strings.TrimPrefix(l.Text[len(a.Name):], " "))
			return
		}
	}
	l.Label = l.Text
}

// labelOf is the rest of a link's text, after its app's name, in a few words.
func labelOf(rest string) string {
	for _, x := range labels {
		if x.re.MatchString(rest) {
			return x.re.ReplaceAllString(rest, x.with)
		}
	}
	if rest == "" {
		return rest
	}
	return strings.ToUpper(rest[:1]) + rest[1:]
}

// signInSettings are the settings a failed or manual sign-in needs put right:
// DroppedNeedle's or ReadMeABook's own login, or the *arr apps' and SABnzbd's shared one.
func signInSettings(l Link) []string {
	if !strings.HasSuffix(l.Text, "signs in with the login in Sign-in details") {
		return nil
	}
	if l.App == "droppedneedle" {
		return []string{"DROPPEDNEEDLE_PASSWORD", "DROPPEDNEEDLE_USER"}
	}
	if l.App == "readmeabook" {
		// Its sign-in sets it up whole, so it can also want another app's.
		for _, k := range []string{"AUDIOBOOKSHELF_API_KEY", "QBITTORRENT_PASSWORD"} {
			if strings.Contains(l.Detail, k) {
				return []string{k}
			}
		}
		if strings.Contains(l.Detail, "READMEABOOK_PASSWORD") {
			return []string{"READMEABOOK_PASSWORD", "READMEABOOK_USER"}
		}
		return nil
	}
	return []string{"ARR_PASSWORD"}
}
