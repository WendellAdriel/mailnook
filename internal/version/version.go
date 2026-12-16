// Package version reports which Mailnook release is running.
package version

import "runtime/debug"

// Version is set at build time with -ldflags "-X ...version.Version=v0.1.0".
// When unset, it falls back to the module version Go recorded, or "dev".
var Version = ""

// Current returns the running version, such as "v0.1.0" or "dev".
func Current() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}

	return "dev"
}
