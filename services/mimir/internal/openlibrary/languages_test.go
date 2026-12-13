package openlibrary

import "testing"

func TestLanguageCode(t *testing.T) {
	for _, tt := range []struct{ key, want string }{
		{"/languages/fre", "fr"},
		{"/languages/eng", "en"},
		{"/languages/xyz", ""},
		{"", ""},
		{"fre", ""},
	} {
		t.Run(tt.key, func(t *testing.T) {
			if got := languageCode(tt.key); got != tt.want {
				t.Errorf("languageCode(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}
