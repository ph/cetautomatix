package search

import (
	"testing"

	"github.com/ph/cetautomatix/services/mimir/internal/catalog"
)

func TestNormalise(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{name: "accent", in: "Idéfix", want: "idefix"},
		{name: "upper case accent", in: "ASTÉRIX", want: "asterix"},
		{name: "curly apostrophe", in: "d’Asterix", want: "d'asterix"},
		{name: "other apostrophes", in: "a‘b ʼc `d", want: "a'b 'c 'd"},
		{name: "white space", in: "  a \t b\n", want: "a b"},
		{name: "letters without decomposition", in: "Ærø", want: "ærø"},
		{name: "cedilla and tilde", in: "Ça Ñ", want: "ca n"},
		{name: "empty", in: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalise(tt.in); got != tt.want {
				t.Errorf("normalise(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRecordText(t *testing.T) {
	b := catalog.Book{Title: "Le meilleur d’Asterix", Subtitle: "Idéfix", Authors: []string{"René Goscinny", "Albert Uderzo"},
		Publisher: "Editions Albert René", ISBN13: "9782014002003", ISBN10: "2014002002"}
	want := "le meilleur d'asterix idefix rene goscinny albert uderzo editions albert rene 9782014002003 2014002002"
	if got := recordText(b); got != want {
		t.Errorf("recordText = %q\nwant %q", got, want)
	}
}
