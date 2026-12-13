package barcode

import "os"

// LintBreak exists only to prove the golangci-lint gate fails (throwaway).
func LintBreak() { os.Remove("x") }
