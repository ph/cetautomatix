package barcode

import "golang.org/x/text/language"

// VulnBreak exists only to prove the govulncheck gate fails (throwaway).
func VulnBreak() { _, _, _ = language.ParseAcceptLanguage("en") }
