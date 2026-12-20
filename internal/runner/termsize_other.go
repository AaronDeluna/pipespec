//go:build !(darwin || linux || freebsd || netbsd || openbsd)

package runner

import "os"

// TermWidth is the width of the terminal f, 0 if unknown.
func TermWidth(f *os.File) int { return 0 }
