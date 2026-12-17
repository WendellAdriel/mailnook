package release_test

import (
	"testing"

	"github.com/WendellAdriel/mailnook/internal/release"
)

func TestValidVersionAcceptsStableAndPreviewTags(t *testing.T) {
	for _, version := range []string{"v0.1.0", "v1.10.2", "v0.3.0-rc.1", "v0.3.0-beta.12"} {
		if !release.ValidVersion(version) {
			t.Errorf("ValidVersion(%q) = false, want true", version)
		}
	}
	for _, version := range []string{"dev", "0.1.0", "v01.0.0", "v1.0.0-rc.0", "v1.0.0-alpha.1", "v1.0", "v0.0.0-20261217013333-47d861574928+dirty"} {
		if release.ValidVersion(version) {
			t.Errorf("ValidVersion(%q) = true, want false", version)
		}
	}
}

func TestCompareOrdersVersionsNumerically(t *testing.T) {
	for _, pair := range [][2]string{
		{"v0.2.0", "v0.10.0"}, {"v1.9.99", "v2.0.0"}, {"v0.3.0-beta.2", "v0.3.0-rc.1"},
		{"v0.3.0-rc.2", "v0.3.0-rc.10"}, {"v0.3.0-rc.10", "v0.3.0"}, {"v0.2.9", "v0.3.0-beta.1"},
	} {
		if release.Compare(pair[0], pair[1]) >= 0 || release.Compare(pair[1], pair[0]) <= 0 || release.Compare(pair[0], pair[0]) != 0 {
			t.Errorf("Compare orders %s and %s wrongly", pair[0], pair[1])
		}
	}
}

func TestReleaseFileNames(t *testing.T) {
	tests := []struct{ goos, arch, asset, archive string }{
		{"linux", "amd64", "mailnook_linux_amd64", "mailnook_v1.2.3_linux_amd64.tar.gz"},
		{"darwin", "arm64", "mailnook_darwin_arm64", "mailnook_v1.2.3_darwin_arm64.tar.gz"},
		{"windows", "arm64", "mailnook_windows_arm64.exe", "mailnook_v1.2.3_windows_arm64.zip"},
	}
	for _, test := range tests {
		asset, err := release.AssetName(test.goos, test.arch)
		if err != nil || asset != test.asset {
			t.Errorf("AssetName(%s, %s) = %q, %v; want %q", test.goos, test.arch, asset, err, test.asset)
		}
		archive, err := release.ArchiveName("v1.2.3", test.goos, test.arch)
		if err != nil || archive != test.archive {
			t.Errorf("ArchiveName(%s, %s) = %q, %v; want %q", test.goos, test.arch, archive, err, test.archive)
		}
	}
	if _, err := release.AssetName("freebsd", "amd64"); err == nil {
		t.Error("AssetName accepted freebsd")
	}
	if _, err := release.ArchiveName("dev", "linux", "amd64"); err == nil {
		t.Error("ArchiveName accepted a development version")
	}
}

func TestTheNextReleaseHasNotes(t *testing.T) {
	if notes, ok := release.Notes(release.Next); !ok || notes == "" {
		t.Errorf("no release notes for %s in internal/release/notes", release.Next)
	}
}
