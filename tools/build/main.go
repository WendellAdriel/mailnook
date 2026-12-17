// Command build cross-compiles Mailnook for every release platform. With
// -release it also writes the binaries, byte-identical archives and
// checksums.txt to dist/release.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/WendellAdriel/mailnook/internal/release"
)

//go:embed INSTALL.md
var installNotes []byte

// Zip can't store times before 1980, and a fixed time keeps rebuilt archives
// identical.
var archiveTime = time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)

func main() {
	// Without -version a build reports Go's pseudo-version, so a local build
	// never passes for a release.
	version := flag.String("version", "", "the release version embedded in every binary; required with -release")
	assets := flag.Bool("release", false, "also write release binaries, archives and checksums to dist/release")
	flag.Parse()
	valid := release.ValidVersion(*version) || *version == "" && !*assets
	if !valid || flag.NArg() != 0 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: go run ./tools/build [-version vMAJOR.MINOR.PATCH[-beta.N|-rc.N]] [-release]")
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := build(ctx, *version, "dist", release.Targets, *assets)
	stop()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func build(ctx context.Context, version, dist string, targets []release.Target, assets bool) error {
	var checksums strings.Builder
	for _, t := range targets {
		asset, err := release.AssetName(t.OS, t.Arch)
		if err != nil {
			return err
		}
		output := filepath.Join(dist, "mailnook_"+t.OS+"_"+t.Arch, executable(t.OS))
		if assets {
			output = filepath.Join(dist, "release", asset)
		}
		//nolint:gosec // Go and the targets are fixed, and the version is validated first.
		cmd := exec.CommandContext(ctx, "go", "build", "-trimpath",
			"-ldflags", ldflags(version),
			"-o", output, "./cmd/mailnook")
		// Pin the settings that change the binary, so the publisher's shell
		// can't alter a release.
		cmd.Env = append(os.Environ(), "GOOS="+t.OS, "GOARCH="+t.Arch, "CGO_ENABLED=0",
			"GOAMD64=v1", "GOARM64=v8.0", "GOFLAGS=", "GOEXPERIMENT=")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("build %s/%s: %w", t.OS, t.Arch, err)
		}
		if _, err := fmt.Fprintln(os.Stdout, output); err != nil {
			return err
		}
		if !assets {
			continue
		}

		archive, err := writeArchive(version, t, output)
		if err != nil {
			return fmt.Errorf("package %s/%s: %w", t.OS, t.Arch, err)
		}
		if _, err := fmt.Fprintln(os.Stdout, archive); err != nil {
			return err
		}
		for _, path := range []string{output, archive} {
			line, err := checksumLine(path)
			if err != nil {
				return err
			}
			checksums.WriteString(line)
		}
	}
	if !assets {
		return nil
	}

	return os.WriteFile(filepath.Join(dist, "release", "checksums.txt"), []byte(checksums.String()), 0o600)
}

func ldflags(version string) string {
	if version == "" {
		return "-s -w"
	}

	return "-s -w -X github.com/WendellAdriel/mailnook/internal/version.Version=" + version
}

func executable(goos string) string {
	if goos == "windows" {
		return "mailnook.exe"
	}

	return "mailnook"
}

type archiveEntry struct {
	name string
	mode os.FileMode
	data []byte
}

// writeArchive packs the binary with the license and install notes, next to
// the binary, and returns the archive's path.
func writeArchive(version string, t release.Target, binaryPath string) (string, error) {
	name, err := release.ArchiveName(version, t.OS, t.Arch)
	if err != nil {
		return "", err
	}
	binary, err := os.ReadFile(binaryPath) //nolint:gosec // The path comes from the fixed targets.
	if err != nil {
		return "", err
	}
	license, err := os.ReadFile("LICENSE.md")
	if err != nil {
		return "", err
	}
	entries := []archiveEntry{
		{executable(t.OS), 0o755, binary},
		{"LICENSE.md", 0o644, license},
		{"INSTALL.md", 0o644, installNotes},
	}

	var data bytes.Buffer
	if t.OS == "windows" {
		err = writeZip(&data, entries)
	} else {
		err = writeTarGz(&data, entries)
	}
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(binaryPath), name)

	return path, os.WriteFile(path, data.Bytes(), 0o600)
}

func writeTarGz(w io.Writer, entries []archiveEntry) error {
	compressed := gzip.NewWriter(w)
	archive := tar.NewWriter(compressed)
	for _, entry := range entries {
		header := &tar.Header{Name: entry.name, Mode: int64(entry.mode), Size: int64(len(entry.data)), ModTime: archiveTime, Format: tar.FormatPAX}
		if err := archive.WriteHeader(header); err != nil {
			return err
		}
		if _, err := archive.Write(entry.data); err != nil {
			return err
		}
	}
	if err := archive.Close(); err != nil {
		return err
	}

	return compressed.Close()
}

func writeZip(w io.Writer, entries []archiveEntry) error {
	archive := zip.NewWriter(w)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate, Modified: archiveTime}
		header.SetMode(entry.mode)
		file, err := archive.CreateHeader(header)
		if err != nil {
			return err
		}
		if _, err := file.Write(entry.data); err != nil {
			return err
		}
	}

	return archive.Close()
}

func checksumLine(path string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // The path comes from the fixed targets.
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%x  %s\n", sha256.Sum256(data), filepath.Base(path)), nil
}
