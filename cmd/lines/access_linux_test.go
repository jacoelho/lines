package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

const defaultAccessList = "system.posix_acl_default"

// listForUser is an access list in the kernel's format. It lets one named user read and write, and gives the group
// nothing, although its mask makes the mode of the file read 0660.
func listForUser(t *testing.T) []byte {
	t.Helper()
	const version, everyID = 2, 0xffffffff
	type entry struct {
		Tag, Permission uint16
		ID              uint32
	}
	var list bytes.Buffer
	for _, part := range []any{uint32(version), []entry{
		{Tag: 0x01, Permission: 6, ID: everyID},
		{Tag: 0x02, Permission: 6, ID: 12345},
		{Tag: 0x04, Permission: 0, ID: everyID},
		{Tag: 0x10, Permission: 6, ID: everyID},
		{Tag: 0x20, Permission: 0, ID: everyID},
	}} {
		if err := binary.Write(&list, binary.LittleEndian, part); err != nil {
			t.Fatal(err)
		}
	}
	return list.Bytes()
}

func setList(t *testing.T, path, name string, list []byte) {
	t.Helper()
	err := syscall.Setxattr(path, name, list, 0)
	if errors.Is(err, syscall.ENOTSUP) {
		t.Skip("this file system has no access lists")
	}
	if err != nil {
		t.Fatal(err)
	}
}

func listOf(t *testing.T, path string) []byte {
	t.Helper()
	list := make([]byte, 1<<16)
	n, err := syscall.Getxattr(path, "system.posix_acl_access", list)
	if errors.Is(err, syscall.ENODATA) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return list[:n]
}

func TestReplacedFileKeepsItsAccessList(t *testing.T) {
	output := filepath.Join(t.TempDir(), "out.svg")
	writeOld(t, output, 0o600)
	want := listForUser(t)
	setList(t, output, "system.posix_acl_access", want)
	if code, stderr := drawTo(t, output); code != 0 {
		t.Fatalf("exit status %d: %s", code, stderr)
	}
	if got := listOf(t, output); !bytes.Equal(got, want) {
		t.Errorf("the replaced file has access list %x, want that of the old one, %x", got, want)
	}
}

func TestReplacedFileTakesNoAccessListFromItsDirectory(t *testing.T) {
	directory := t.TempDir()
	output := filepath.Join(directory, "out.svg")
	writeOld(t, output, 0o640)
	setList(t, directory, defaultAccessList, listForUser(t))
	if code, stderr := drawTo(t, output); code != 0 {
		t.Fatalf("exit status %d: %s", code, stderr)
	}
	if got := listOf(t, output); got != nil {
		t.Errorf("the replaced file has access list %x, want none, as the old one", got)
	}
	info, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Errorf("the replaced file has mode %v, want that of the old one, -rw-r-----", got)
	}
}
