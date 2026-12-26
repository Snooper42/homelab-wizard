package upgrade

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Snooper42/homelab-wizard/internal/selfupdate"
)

// MaxNotes is how many CHANGELOG entries a Check lists.
const MaxNotes = 20

// NewNotes are the CHANGELOG entries (its "- " lines) in next that are not
// in current: what an upgrade brings, in the CHANGELOG's order. Each is
// cut to its first sentence. Only the sections above the newest version
// both have are read, so notes reworded in an older version are not news.
func NewNotes(current, next string) []string {
	var out []string
	for _, e := range newEntries(current, next) {
		out = append(out, plain(firstSentence(e.text)))
	}
	return out
}

// NewNews are the same entries for What's new: the group each stands under,
// its words in bold as a title, and one sentence.
func NewNews(current, next string) []selfupdate.News {
	var out []selfupdate.News
	for _, e := range newEntries(current, next) {
		title, text := titled(e.text)
		out = append(out, selfupdate.News{Kind: e.kind, Title: title, Text: text})
	}
	return out
}

// newEntry is an entry with its group: new, improved, fixed or "".
type newEntry struct{ kind, text string }

func newEntries(current, next string) []newEntry {
	have := map[string]bool{}
	versions := map[string]bool{}
	for _, line := range strings.Split(current, "\n") {
		if e, ok := entry(line); ok {
			have[e] = true
		}
		if v, ok := version(line); ok {
			versions[v] = true
		}
	}
	var out []newEntry
	kind := ""
	for _, line := range strings.Split(next, "\n") {
		if v, ok := version(line); ok && versions[v] {
			break
		}
		if strings.HasPrefix(line, "## ") {
			kind = ""
		} else if h, ok := strings.CutPrefix(line, "### "); ok {
			kind = strings.ToLower(strings.TrimSpace(h))
			if kind != "new" && kind != "improved" && kind != "fixed" {
				kind = ""
			}
		}
		e, ok := entry(line)
		if !ok || have[e] {
			continue
		}
		have[e] = true // the same entry twice is listed once
		out = append(out, newEntry{kind, e})
		if len(out) == MaxNotes {
			break
		}
	}
	return out
}

// titled splits an entry into its title and one sentence. The title is what
// stands in bold when it ends there ("**Fix all:** one press…"), or all
// before the colon when the sentence runs on past the bold. An entry with
// neither is its sentence alone.
func titled(e string) (title, text string) {
	if bold, ok := strings.CutPrefix(e, "**"); ok {
		head, rest, closed := strings.Cut(bold, "**")
		if closed {
			switch {
			case strings.HasSuffix(head, ":") || strings.HasSuffix(head, ".") || strings.TrimSpace(plain(rest)) == "":
				title = strings.TrimRight(head, ":.")
			case strings.HasSuffix(head, ","): // half a sentence
			default:
				if more, after, ok := strings.Cut(rest, ": "); ok && !strings.Contains(more, ". ") {
					title, rest = head+more, after
				}
			}
			if title != "" {
				return plain(title), capital(sentence(plain(strings.TrimSpace(rest))))
			}
		}
	}
	return "", sentence(plain(e))
}

// sentence is s up to its first full stop with another sentence after it.
func sentence(s string) string {
	for i := 0; i+2 < len(s); i++ {
		if s[i] == '.' && s[i+1] == ' ' && unicode.IsUpper(rune(s[i+2])) {
			return s[:i+1]
		}
	}
	return s
}

func capital(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 || strings.HasPrefix(s, "homelab ") { // the command's own name
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// marks are what an entry is written with and a line of plain text is not:
// bold, italics, code, and the issue it closes.
var marks = strings.NewReplacer("*", "", "`", "")
var issue = regexp.MustCompile(` ?\((?:ISSUE-\d+(?:, )?|to \d+|\d{4}(?:, )?)+\)`)

func plain(s string) string { return issue.ReplaceAllString(marks.Replace(s), "") }

// version is a released version's heading ("## [0.9.0-beta] - …"), not
// Unreleased's.
func version(line string) (string, bool) {
	rest, ok := strings.CutPrefix(line, "## [")
	v, _, closed := strings.Cut(rest, "]")
	return v, ok && closed && v != "Unreleased"
}

// entry is a top-level list item's text.
func entry(line string) (string, bool) {
	e, ok := strings.CutPrefix(line, "- ")
	e = strings.TrimSpace(e)
	return e, ok && e != ""
}

// firstSentence cuts at the first ". " or ": " followed by a capital
// letter, so a long entry reads as its headline.
func firstSentence(s string) string {
	for i := 0; i+2 < len(s); i++ {
		if (s[i] == '.' || s[i] == ':') && s[i+1] == ' ' && unicode.IsUpper(rune(s[i+2])) {
			if s[i] == '.' {
				return s[:i+1]
			}
			return s[:i]
		}
	}
	return s
}
