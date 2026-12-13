package openlibrary

import "strings"

// marcToISO maps Open Library's language codes (MARC, ISO 639-2/B) to the two-letter ISO 639-1
// codes Google Books uses (research R7).
var marcToISO = map[string]string{
	"eng": "en", "fre": "fr", "ger": "de", "spa": "es", "ita": "it", "por": "pt", "dut": "nl",
	"swe": "sv", "dan": "da", "nor": "no", "fin": "fi", "ice": "is", "pol": "pl", "cze": "cs",
	"slo": "sk", "hun": "hu", "rum": "ro", "bul": "bg", "gre": "el", "rus": "ru", "ukr": "uk",
	"srp": "sr", "hrv": "hr", "slv": "sl", "tur": "tr", "ara": "ar", "heb": "he", "per": "fa",
	"hin": "hi", "ben": "bn", "urd": "ur", "chi": "zh", "jpn": "ja", "kor": "ko", "vie": "vi",
	"tha": "th", "ind": "id", "may": "ms", "tgl": "tl", "cat": "ca", "baq": "eu", "glg": "gl",
	"wel": "cy", "gle": "ga", "lat": "la", "epo": "eo", "lit": "lt", "lav": "lv", "est": "et",
	"alb": "sq", "arm": "hy", "geo": "ka", "afr": "af", "swa": "sw",
}

// languageCode turns a key such as /languages/fre into fr, or "" when it has no two-letter form.
func languageCode(key string) string {
	code, ok := strings.CutPrefix(key, "/languages/")
	if !ok {
		return ""
	}
	return marcToISO[code]
}
