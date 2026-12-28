package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func drawTo(t *testing.T, output string) (code int, stderr string) {
	t.Helper()
	var messages bytes.Buffer
	code = run(t.Context(), []string{"-format", "svg", "-o", output}, strings.NewReader(source), io.Discard, &messages)
	return code, messages.String()
}

func writeOld(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestNewImageNeverOverwritesTheOldFileInPlace(t *testing.T) {
	directory := t.TempDir()
	output := filepath.Join(directory, "out.svg")
	writeOld(t, output, 0o640)
	old, err := os.Open(output)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if code, stderr := drawTo(t, output); code != 0 {
		t.Fatalf("exit status %d: %s", code, stderr)
	}
	if data, err := io.ReadAll(old); err != nil || string(data) != "old" {
		t.Errorf("a program with the old file open reads %q (error %v), want its old content", data, err)
	}
	checkImage(t, "svg", readFile(t, output))
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the directory holds %v, want only the image", entries)
	}
}

func TestLinkToTheOutputStaysALink(t *testing.T) {
	for name, exists := range map[string]bool{"with a target": true, "without a target": false} {
		t.Run(name, func(t *testing.T) {
			directory := t.TempDir()
			target, link := filepath.Join(directory, "target.svg"), filepath.Join(directory, "link.svg")
			if exists {
				writeOld(t, target, 0o600)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Skip(err)
			}
			if code, stderr := drawTo(t, link); code != 0 {
				t.Fatalf("exit status %d: %s", code, stderr)
			}
			info, err := os.Lstat(link)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode()&os.ModeSymlink == 0 {
				t.Error("the link was replaced by a file")
			}
			checkImage(t, "svg", readFile(t, target))
		})
	}
}

func TestOutputThatStandardOutputAppendsToHoldsOneImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.svg")
	writeOld(t, path, 0o600)
	stdout, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()
	var stderr bytes.Buffer
	if code := run(t.Context(), []string{"-o", path}, strings.NewReader(source), stdout, &stderr); code != 0 {
		t.Fatalf("exit status %d: %s", code, &stderr)
	}
	data := readFile(t, path)
	checkImage(t, "svg", data)
	if bytes.HasPrefix(data, []byte("old")) {
		t.Error("the image was added after the old content")
	}
}

func TestReadOnlyOutputIsKept(t *testing.T) {
	output := filepath.Join(t.TempDir(), "out.svg")
	writeOld(t, output, 0o400)
	if f, err := os.OpenFile(output, os.O_WRONLY, 0); err == nil {
		f.Close()
		t.Skip("this user can write to read-only files")
	}
	if code, _ := drawTo(t, output); code != 1 {
		t.Errorf("exit status %d, want 1", code)
	}
	if data := readFile(t, output); string(data) != "old" {
		t.Errorf("the read-only file holds %d new bytes, want its old content", len(data))
	}
}

func TestDrawsToADevice(t *testing.T) {
	if code, stderr := drawTo(t, os.DevNull); code != 0 {
		t.Errorf("exit status %d: %s", code, stderr)
	}
}

func TestFailedRenameLeavesOnlyOriginalDirectory(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "original")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := replace(target, []byte("image"), nil); err == nil {
		t.Fatal("replaced a directory with a file")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !entries[0].IsDir() || entries[0].Name() != "original" {
		t.Errorf("after failed replacement, found %v", entries)
	}
}

func TestFillReportsFailedWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "read-only")
	writeOld(t, path, 0o600)
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	err = fill(f, []byte("new"), path, nil)
	if failure, ok := errors.AsType[*os.PathError](err); !ok || failure.Op != "write" || failure.Path != path {
		t.Errorf("got %v, want write failure for %s", err, path)
	}
}
