package search

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
)

var apostrophes = strings.NewReplacer("’", "'", "‘", "'", "ʼ", "'", "`", "'")

// normalise prepares text for matching (data-model "Normalised text"): accents dropped, lower
// case, one kind of apostrophe, single spaces.
func normalise(s string) string {
	if isASCII(s) { // most catalog text: nothing to decompose
		return strings.Join(strings.Fields(apostrophes.Replace(strings.ToLower(s))), " ")
	}
	// A new transformer each time: they keep state and aren't safe to share between requests.
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)))
	folded, _, err := transform.String(t, s)
	if err != nil {
		folded = s // only on invalid UTF-8, which the handler refuses before this
	}
	folded = apostrophes.Replace(strings.ToLower(folded))
	return strings.Join(strings.Fields(folded), " ")
}

// recordText is the text a query is matched against.
func recordText(b catalog.Book) string {
	return normalise(b.Title + " " + b.Subtitle + " " + strings.Join(b.Authors, " ") + " " +
		b.Publisher + " " + b.ISBN13 + " " + b.ISBN10)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
