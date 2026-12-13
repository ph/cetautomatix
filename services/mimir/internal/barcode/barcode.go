// Package barcode parses what a barcode scanner, or a person typing an ISBN, sends.
//
// It recognizes 13-digit EAN and 12-digit UPC barcodes, optionally followed by a
// 2- or 5-digit add-on, and 10- or 13-digit ISBNs with hyphens or spaces.
package barcode

import (
	"errors"
	"strings"
)

// MaxLen is the longest input accepted; anything longer is rejected before parsing.
const MaxLen = 32

// ErrInvalid means the input is not a valid barcode or ISBN.
var ErrInvalid = errors.New("invalid barcode or ISBN")

// Kind says what a valid code identifies.
type Kind int

// The zero Kind is never returned with a nil error.
const (
	Book  Kind = iota + 1 // an ISBN: EAN-13 starting with 978 or 979, or an ISBN-10
	Other                 // a valid barcode that is not a book
)

// Code is a parsed barcode or ISBN.
type Code struct {
	Kind   Kind
	ISBN13 string // set for books
	ISBN10 string // set for books with the 978 prefix; uses an uppercase X
}

// Parse reads s, which may contain hyphens and spaces.
func Parse(s string) (Code, error) {
	if len(s) > MaxLen {
		return Code{}, ErrInvalid
	}
	c := strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}
		return r
	}, s)

	if len(c) == 10 {
		return parseISBN10(c)
	}
	if !allDigits(c) {
		return Code{}, ErrInvalid
	}
	switch len(c) {
	case 13, 15, 18: // EAN-13, alone or with a 2- or 5-digit add-on
		return parseEAN13(c[:13])
	case 12, 14, 17: // UPC-A, alone or with a 2- or 5-digit add-on
		if !validEAN13("0" + c[:12]) {
			return Code{}, ErrInvalid
		}
		return Code{Kind: Other}, nil
	}
	return Code{}, ErrInvalid
}

func parseEAN13(c string) (Code, error) {
	if !validEAN13(c) {
		return Code{}, ErrInvalid
	}
	switch c[:3] {
	case "978":
		return Code{Kind: Book, ISBN13: c, ISBN10: isbn10From13(c)}, nil
	case "979":
		return Code{Kind: Book, ISBN13: c}, nil
	}
	return Code{Kind: Other}, nil
}

func parseISBN10(c string) (Code, error) {
	if !allDigits(c[:9]) {
		return Code{}, ErrInvalid
	}
	last := c[9]
	if last == 'x' {
		last = 'X'
	}
	if last != 'X' && (last < '0' || last > '9') {
		return Code{}, ErrInvalid
	}
	c = c[:9] + string(last)
	if isbn10CheckDigit(c[:9]) != last {
		return Code{}, ErrInvalid
	}
	isbn13 := "978" + c[:9]
	isbn13 += string(ean13CheckDigit(isbn13))
	return Code{Kind: Book, ISBN13: isbn13, ISBN10: c}, nil
}

// validEAN13 reports whether c is 13 digits with a correct check digit.
func validEAN13(c string) bool {
	return len(c) == 13 && allDigits(c) && ean13CheckDigit(c[:12]) == c[12]
}

// ean13CheckDigit returns the check digit for the first 12 digits of an EAN-13.
func ean13CheckDigit(d string) byte {
	sum := 0
	for i := range 12 {
		v := int(d[i] - '0')
		if i%2 == 1 {
			v *= 3
		}
		sum += v
	}
	return byte('0' + (10-sum%10)%10)
}

// isbn10CheckDigit returns the check digit for the first 9 digits of an ISBN-10.
func isbn10CheckDigit(d string) byte {
	sum := 0
	for i := range 9 {
		sum += int(d[i]-'0') * (10 - i)
	}
	switch r := (11 - sum%11) % 11; r {
	case 10:
		return 'X'
	default:
		return byte('0' + r)
	}
}

func isbn10From13(c string) string {
	return c[3:12] + string(isbn10CheckDigit(c[3:12]))
}

func allDigits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

func broken( {
