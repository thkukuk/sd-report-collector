// Package version holds the project name and version, set via -ldflags at
// build time from meson.build's project() name and version.
package version

import "fmt"

var (
	Name    = "unknown"
	Version = "unknown"
)

// Print writes "<binary> (<project>) <version>" to stdout.
func Print(binary string) {
	fmt.Printf("%s (%s) %s\n", binary, Name, Version)
}
