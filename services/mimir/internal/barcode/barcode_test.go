package barcode

import (
	"errors"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		want   Code
		wantOK bool
	}{
		{name: "ISBN-13 978", in: "9780141036144", want: Code{Kind: Book, ISBN13: "9780141036144", ISBN10: "0141036141"}, wantOK: true},
		{name: "ISBN-13 979 has no ISBN-10", in: "9791032305690", want: Code{Kind: Book, ISBN13: "9791032305690"}, wantOK: true},
		{name: "ISBN-13 with hyphens", in: "978-0-14-103614-4", want: Code{Kind: Book, ISBN13: "9780141036144", ISBN10: "0141036141"}, wantOK: true},
		{name: "ISBN-13 with spaces", in: "978 0 14 103614 4", want: Code{Kind: Book, ISBN13: "9780141036144", ISBN10: "0141036141"}, wantOK: true},
		{name: "ISBN-10", in: "0141036141", want: Code{Kind: Book, ISBN13: "9780141036144", ISBN10: "0141036141"}, wantOK: true},
		{name: "ISBN-10 ending in X", in: "080442957X", want: Code{Kind: Book, ISBN13: "9780804429573", ISBN10: "080442957X"}, wantOK: true},
		{name: "ISBN-10 ending in lowercase x", in: "080442957x", want: Code{Kind: Book, ISBN13: "9780804429573", ISBN10: "080442957X"}, wantOK: true},
		{name: "EAN-13 with 5-digit add-on", in: "978014103614451299", want: Code{Kind: Book, ISBN13: "9780141036144", ISBN10: "0141036141"}, wantOK: true},
		{name: "EAN-13 with 2-digit add-on", in: "978014103614412", want: Code{Kind: Book, ISBN13: "9780141036144", ISBN10: "0141036141"}, wantOK: true},
		{name: "EAN-13 not a book", in: "4006381333931", want: Code{Kind: Other}, wantOK: true},
		{name: "UPC-A", in: "883929247318", want: Code{Kind: Other}, wantOK: true},
		{name: "UPC-A with 2-digit add-on", in: "88392924731812", want: Code{Kind: Other}, wantOK: true},
		{name: "UPC-A with 5-digit add-on", in: "88392924731812345", want: Code{Kind: Other}, wantOK: true},

		{name: "empty", in: ""},
		{name: "too short", in: "12345"},
		{name: "ISBN-13 wrong check digit", in: "9780141036145"},
		{name: "ISBN-10 wrong check digit", in: "0141036142"},
		{name: "UPC-A wrong check digit", in: "883929247319"},
		{name: "add-on with bad main code", in: "978014103614551299"},
		{name: "add-on with a letter", in: "97801410361445129A"},
		{name: "X not last in ISBN-10", in: "08044295X7"},
		{name: "X in ISBN-13", in: "978014103614X"},
		{name: "letters", in: "97801410361AB"},
		{name: "ISBN prefix", in: "ISBN 9780141036144"},
		{name: "16 digits", in: "9780141036144123"},
		{name: "non-ASCII digits", in: "９７８０１４１０３６１４４"},
		{name: "33 characters", in: strings.Repeat("-", 20) + "9780141036144"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.in)
			if !tc.wantOK {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("Parse(%q) = %+v, %v; want ErrInvalid", tc.in, got, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse(%q) error = %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("Parse(%q) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"9780141036144", "080442957X", "883929247318", "978014103614451299", "", "x", "978-0"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		c, err := Parse(s)
		if err != nil {
			return
		}
		if len(s) > MaxLen {
			t.Fatalf("Parse accepted %d characters", len(s))
		}
		if c.Kind == Book && !validEAN13(c.ISBN13) {
			t.Fatalf("Parse(%q) returned book with invalid ISBN-13 %q", s, c.ISBN13)
		}
	})
}
