package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/WendellAdriel/mailnook/internal/release"
)

func TestAReleaseArchiveRunsAndMatchesChecksumsOnEveryRebuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the executable")
	}
	t.Chdir(filepath.Join("..", ".."))
	output := t.TempDir()
	host := release.Target{OS: runtime.GOOS, Arch: runtime.GOARCH}
	if err := build(t.Context(), "v9.8.7", output, []release.Target{host}, true); err != nil {
		t.Fatal(err)
	}
	archive, _ := release.ArchiveName("v9.8.7", host.OS, host.Arch)
	asset, _ := release.AssetName(host.OS, host.Arch)
	dir := filepath.Join(output, "release")

	checksums := readChecksums(t, filepath.Join(dir, "checksums.txt"))
	if len(checksums) != 2 || checksums[archive] == "" || checksums[asset] == "" {
		t.Fatalf("checksums.txt lists %v, want %s and %s", checksums, archive, asset)
	}
	for name, sum := range checksums {
		data, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // A name from the test's own checksums.txt.
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != sum {
			t.Errorf("%s hashes to %s, checksums.txt says %s", name, got, sum)
		}
	}

	files := readArchive(t, filepath.Join(dir, archive))
	name := executable(host.OS)
	if len(files) != 3 || files[name].data == nil || files["LICENSE.md"].data == nil || files["INSTALL.md"].data == nil {
		t.Fatalf("the archive holds %v, want %s, LICENSE.md and INSTALL.md", keys(files), name)
	}
	extracted := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(extracted, files[name].data, 0o700); err != nil { //nolint:gosec // The test binary must run.
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), extracted, "--version").Output() //nolint:gosec // The binary this test built.
	if err != nil || strings.TrimSpace(string(out)) != "Mailnook v9.8.7" {
		t.Fatalf("--version printed %q, %v; want Mailnook v9.8.7", out, err)
	}

	before, _ := os.ReadFile(filepath.Join(dir, archive)) //nolint:gosec // Inside t.TempDir.
	if err := build(t.Context(), "v9.8.7", output, []release.Target{host}, true); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, archive)) //nolint:gosec // Inside t.TempDir.
	if !bytes.Equal(before, after) {
		t.Error("rebuilding the same commit wrote a different archive")
	}
}

func TestArchivesNameTheExecutableForTheirPlatform(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	for _, goos := range []string{"darwin", "linux", "windows"} {
		binary := filepath.Join(t.TempDir(), "binary")
		if err := os.WriteFile(binary, []byte("binary"), 0o600); err != nil {
			t.Fatal(err)
		}
		path, err := writeArchive("v9.8.7", release.Target{OS: goos, Arch: "amd64"}, binary)
		if err != nil {
			t.Fatal(err)
		}
		want := executable(goos)
		files := readArchive(t, path)
		if string(files[want].data) != "binary" {
			t.Fatalf("the %s archive holds %v, want %s", goos, keys(files), want)
		}
		if mode := files[want].mode.Perm(); mode != 0o755 {
			t.Errorf("the %s archive stores %s with mode %o, want 755", goos, want, mode)
		}
	}
}

func readChecksums(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // Inside t.TempDir.
	if err != nil {
		t.Fatal(err)
	}
	sums := map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		sum, name, ok := strings.Cut(scanner.Text(), "  ")
		if !ok {
			t.Fatalf("malformed checksum line %q", scanner.Text())
		}
		sums[name] = sum
	}

	return sums
}

type archivedFile struct {
	data []byte
	mode os.FileMode
}

func readArchive(t *testing.T, path string) map[string]archivedFile {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // Inside t.TempDir.
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]archivedFile{}
	if strings.HasSuffix(path, ".zip") {
		reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range reader.File {
			content, err := entry.Open()
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(content)
			_ = content.Close()
			if err != nil {
				t.Fatal(err)
			}
			files[entry.Name] = archivedFile{body, entry.Mode()}
		}
		return files
	}
	compressed, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(compressed)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		files[header.Name] = archivedFile{body, header.FileInfo().Mode()}
	}
}

func keys(files map[string]archivedFile) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}

	return names
}
