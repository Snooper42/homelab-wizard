package media

import (
	"slices"
	"strings"
)

// languageWords are the ways a language is written: the codes a file's
// tracks carry first (ISO 639-2, which has two for some: Matroska writes
// French as fre, others fra), then its short code and its English name.
var languageWords = []struct{ tracks, others []string }{
	{[]string{"eng"}, []string{"en", "english"}},
	{[]string{"spa"}, []string{"es", "spanish"}},
	{[]string{"fre", "fra"}, []string{"fr", "french"}},
	{[]string{"ger", "deu"}, []string{"de", "german"}},
	{[]string{"ita"}, []string{"it", "italian"}},
	{[]string{"por"}, []string{"pt", "portuguese"}},
	{[]string{"dut", "nld"}, []string{"nl", "dutch"}},
	{[]string{"swe"}, []string{"sv", "swedish"}},
	{[]string{"nor", "nob"}, []string{"no", "nb", "norwegian"}},
	{[]string{"dan"}, []string{"da", "danish"}},
	{[]string{"fin"}, []string{"fi", "finnish"}},
	{[]string{"pol"}, []string{"pl", "polish"}},
	{[]string{"rus"}, []string{"ru", "russian"}},
	{[]string{"ukr"}, []string{"uk", "ukrainian"}},
	{[]string{"jpn"}, []string{"ja", "japanese"}},
	{[]string{"kor"}, []string{"ko", "korean"}},
	{[]string{"chi", "zho"}, []string{"zh", "chinese"}},
	{[]string{"hin"}, []string{"hi", "hindi"}},
	{[]string{"ara"}, []string{"ar", "arabic"}},
	{[]string{"heb"}, []string{"he", "hebrew"}},
	{[]string{"tur"}, []string{"tr", "turkish"}},
	{[]string{"gre", "ell"}, []string{"el", "greek"}},
}

// keepLanguages is TIDY_KEEP_LANGUAGES as the tracks say it. Tdarr removes
// every track in none of these, so a name or a short code ("English", "fr")
// that no track carries would take the ones that were to stay with it. A
// three-letter code not in the list is kept as it is; with nothing left it
// is English, as with nothing set.
func keepLanguages(s string) []string {
	var out []string
	for _, w := range list(s) {
		found := false
		for _, l := range languageWords {
			if slices.Contains(l.tracks, w) || slices.Contains(l.others, w) {
				for _, c := range l.tracks {
					if !slices.Contains(out, c) {
						out = append(out, c)
					}
				}
				found = true
				break
			}
		}
		if !found && len(w) == 3 && strings.Trim(w, "abcdefghijklmnopqrstuvwxyz") == "" && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		return []string{"eng"}
	}
	return out
}
