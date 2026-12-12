// Command notif-audit finds macOS notification entries whose app or binary no
// longer exists. This file is a placeholder, so that the module builds and
// 'make check' has something to check.
package main

import (
	"fmt"
	"os"
)

// Version and BuildTime are set at build time with -ldflags (see the Makefile).
var (
	Version   = "dev"
	BuildTime = "unknown"
)

func main() {
	fmt.Fprintf(os.Stderr, "notif-audit %s (built %s): not implemented yet\n", Version, BuildTime)
	os.Exit(1)
}
