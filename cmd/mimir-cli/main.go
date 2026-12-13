// Command mimir-cli sends scanned or typed codes to mimir and shows each book (spec 003).
//
// With codes as arguments it looks each one up and exits. With no arguments it reads codes
// from input: an interactive session at a terminal, or one code per line when input is piped.
package main

import "os"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
