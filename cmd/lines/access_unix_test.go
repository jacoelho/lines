//go:build unix

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func groupOf(t *testing.T, path string) int {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("%s has no group", path)
	}
	return int(stat.Gid)
}

func TestReplacedFileKeepsItsGroup(t *testing.T) {
	directory := t.TempDir()
	fresh, output := filepath.Join(directory, "fresh.svg"), filepath.Join(directory, "out.svg")
	writeOld(t, fresh, 0o600)
	writeOld(t, output, 0o640)
	groups, err := os.Getgroups()
	if err != nil {
		t.Fatal(err)
	}
	usual := groupOf(t, fresh)
	for _, group := range groups {
		if group == usual || os.Chown(output, -1, group) != nil {
			continue
		}
		if code, stderr := drawTo(t, output); code != 0 {
			t.Fatalf("exit status %d: %s", code, stderr)
		}
		if got := groupOf(t, output); got != group {
			t.Errorf("the replaced file has group %d, want that of the old one, %d", got, group)
		}
		return
	}
	t.Skip("this user has no second group")
}

func TestReplacedFileKeepsItsMode(t *testing.T) {
	output := filepath.Join(t.TempDir(), "out.svg")
	writeOld(t, output, 0o640)
	if code, stderr := drawTo(t, output); code != 0 {
		t.Fatalf("exit status %d: %s", code, stderr)
	}
	info, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Errorf("the replaced file has mode %v, want that of the old one, -rw-r-----", got)
	}
}

func TestNameOfADescriptorWritesToItsFile(t *testing.T) {
	for _, directory := range []string{"/dev/fd", "/proc/self/fd"} {
		t.Run(directory, func(t *testing.T) {
			if _, err := os.Stat(directory); err != nil {
				t.Skip(err)
			}
			path := filepath.Join(t.TempDir(), "redirected.svg")
			redirected, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			defer redirected.Close()
			if code, stderr := drawTo(t, fmt.Sprintf("%s/%d", directory, redirected.Fd())); code != 0 {
				t.Fatalf("exit status %d: %s", code, stderr)
			}
			checkImage(t, "svg", readFile(t, path))
			open, openErr := redirected.Stat()
			named, err := os.Stat(path)
			if openErr != nil || err != nil {
				t.Fatal(openErr, err)
			}
			if !os.SameFile(open, named) {
				t.Error("the descriptor no longer writes to the file")
			}
		})
	}
}

func TestDirectoryWithoutPermissionKeepsTheOldImage(t *testing.T) {
	directory := t.TempDir()
	output := filepath.Join(directory, "out.svg")
	writeOld(t, output, 0o600)
	if err := os.Chmod(directory, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(directory, 0o700); err != nil {
			t.Error(err)
		}
	})
	if os.Geteuid() == 0 {
		t.Skip("root can write to every directory")
	}
	if code, _ := drawTo(t, output); code != 1 {
		t.Errorf("exit status %d, want 1", code)
	}
	if data := readFile(t, output); string(data) != "old" {
		t.Errorf("the file holds %d new bytes, want its old content", len(data))
	}
}

func TestDescriptorPaths(t *testing.T) {
	for _, path := range []string{"/dev/stdout", "/dev/stderr", "/dev/fd/4", "/proc/self/fd/4"} {
		if !namesDescriptor(path) {
			t.Errorf("%s should be written through", path)
		}
	}
	for _, path := range []string{"out.svg", "/dev/fdx/4", "/tmp/stdout"} {
		if namesDescriptor(path) {
			t.Errorf("%s should be replaced", path)
		}
	}
}
