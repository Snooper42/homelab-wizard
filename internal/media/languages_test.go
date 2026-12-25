package media

import (
	"fmt"
	"testing"
)

// What isn't kept is removed from every film Tdarr shrinks: a language said another way must still be found.
func TestLanguagesToKeepAreThoseTheTracksCarry(t *testing.T) {
	for in, want := range map[string]string{
		"":                  "[eng]",
		"eng":               "[eng]",
		"English":           "[eng]",
		"eng, jpn":          "[eng jpn]",
		"en,fr":             "[eng fre fra]",
		"fra;fre":           "[fre fra]",
		"English, Japanese": "[eng jpn]",
		"eng,ice":           "[eng ice]",
		"everything":        "[eng]",
		"eng,klingon,12a":   "[eng]",
	} {
		if got := fmt.Sprint(keepLanguages(in)); got != want {
			t.Errorf("%q keeps %s, want %s", in, got, want)
		}
	}
}
