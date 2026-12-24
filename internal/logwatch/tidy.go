package logwatch

import (
	"fmt"
	"regexp"
	"strings"
)

// when is the time a line starts with: Docker's, then the app's own.
var when = regexp.MustCompile(`^(?:[\s\["\]]|time=|ts=|(?:\d{4}[-/]\d\d[-/]\d\d(?:T\d\d:\d\d(?::\d\d)?)?|\d\d?:\d\d(?::\d\d)?)(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?|\d\d?/\d\d?/\d{4},?|(?:AM|PM)\b)+`)

// Plain is a log without the colors a terminal shows it in: anywhere else they are a [36m before every word, and one
// inside "token=" hides the token from what takes secrets out.
func Plain(log string) string { return ansi.ReplaceAllString(log, "") }

// Tidy is a log to read or to hand on: without a terminal's colors, and a line said again and again once, as it was last
// said, with how often. Forty of the same line leave no room for what came before them.
func Tidy(log string) string {
	var out []string
	last, times := "", 0
	flush := func() {
		if times > 1 {
			out[len(out)-1] += fmt.Sprintf(" (%d times)", times)
		}
	}
	for line := range strings.Lines(Plain(log)) {
		line = strings.TrimRight(line, "\r\n")
		said := when.ReplaceAllString(line, "")
		if said != "" && said == last {
			out[len(out)-1] = line
			times++
			continue
		}
		flush()
		out = append(out, line)
		last, times = said, 1
	}
	flush()
	return strings.Join(out, "\n")
}
