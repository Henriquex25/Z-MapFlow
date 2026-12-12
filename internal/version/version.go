// Package version exposes the application version embedded by the entry point.
package version

import (
	"fmt"
	"regexp"
	"strings"
)

// Version is initialized from the root VERSION before the application starts.
var Version = "dev"
var Commit = "unknown"

var applicationVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-(?:beta|rc)\.[1-9][0-9]*)?$`)

func Set(source string) error {
	value := strings.TrimSpace(source)
	if !applicationVersion.MatchString(value) {
		return fmt.Errorf("VERSION must contain MAJOR.MINOR.PATCH, optionally followed by -beta.N or -rc.N, without a v prefix")
	}
	Version = value
	return nil
}

type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

func Current() Info { return Info{Version: Version, Commit: Commit} }
