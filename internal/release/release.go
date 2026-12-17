// Package release holds what the build tool, the installers and the updater
// agree on: the repository, the version format, the release file names and
// the notes each release ships with.
package release

import (
	"embed"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Next is the release being prepared, which must have notes before it ships.
const Next = "v0.1.0"

// Repository is where releases are published.
const Repository = "WendellAdriel/mailnook"

// Target is a platform Mailnook ships a binary for.
type Target struct {
	OS, Arch string
}

// Targets are the release platforms.
var Targets = []Target{
	{"darwin", "amd64"}, {"darwin", "arm64"},
	{"linux", "amd64"}, {"linux", "arm64"},
	{"windows", "amd64"}, {"windows", "arm64"},
}

// releaseVersion matches a stable tag, or a preview tag published as a GitHub
// pre-release: vX.Y.Z-beta.N or vX.Y.Z-rc.N.
var releaseVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-(beta|rc)\.([1-9][0-9]*))?$`)

// ValidVersion reports whether version is a release tag.
func ValidVersion(version string) bool {
	return releaseVersion.MatchString(version)
}

// Prerelease reports whether a valid version is a preview.
func Prerelease(version string) bool {
	return strings.Contains(version, "-")
}

// Compare orders two valid versions, returning -1, 0 or 1. A preview comes
// before its stable release, and beta before rc.
func Compare(a, b string) int {
	left, right := releaseVersion.FindStringSubmatch(a)[1:], releaseVersion.FindStringSubmatch(b)[1:]
	for i := range 3 {
		if result := compareNumbers(left[i], right[i]); result != 0 {
			return result
		}
	}
	if left[3] != right[3] {
		switch {
		case left[3] == "":
			return 1
		case right[3] == "":
			return -1
		}
		return strings.Compare(left[3], right[3])
	}

	return compareNumbers(left[4], right[4])
}

// compareNumbers orders decimal strings without leading zeros by value,
// however long they are.
func compareNumbers(a, b string) int {
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}

	return strings.Compare(a, b)
}

// AssetName is the binary a release publishes for a platform, such as
// mailnook_linux_amd64 or mailnook_windows_arm64.exe.
func AssetName(goos, arch string) (string, error) {
	if !slices.Contains(Targets, Target{goos, arch}) {
		return "", fmt.Errorf("no Mailnook binary for %s/%s", goos, arch)
	}
	name := "mailnook_" + goos + "_" + arch
	if goos == "windows" {
		name += ".exe"
	}

	return name, nil
}

// ArchiveName is the archive a release publishes for a platform: a zip on
// Windows and a tar.gz elsewhere.
func ArchiveName(version, goos, arch string) (string, error) {
	if !ValidVersion(version) {
		return "", fmt.Errorf("no release archive for version %q", version)
	}
	if _, err := AssetName(goos, arch); err != nil {
		return "", err
	}
	extension := ".tar.gz"
	if goos == "windows" {
		extension = ".zip"
	}

	return "mailnook_" + version + "_" + goos + "_" + arch + extension, nil
}

//go:embed notes/*.md
var notes embed.FS

// Notes returns what changed in a release, which the terminal UI shows once
// after an update to it.
func Notes(version string) (string, bool) {
	data, err := notes.ReadFile("notes/" + version + ".md")
	return string(data), err == nil
}
