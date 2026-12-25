// Package stars says which version of the program this is. The number stands in the file VERSION only.
package stars

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var version string

// Version is the version of the release, such as 0.1.0.
func Version() string { return strings.TrimSpace(version) }
