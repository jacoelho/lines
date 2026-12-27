package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// save writes a file that only its owner can read, or replaces one and keeps its permissions. A device, a named
// pipe or an open descriptor gets the data directly.
func save(ctx context.Context, path string, data []byte) error {
	if namesDescriptor(path) {
		return writeThrough(ctx, path, data)
	}
	named, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(path); err == nil {
			// A link without a target: writing through it creates the target.
			return os.WriteFile(path, data, 0o600)
		}
		return replace(path, data, nil)
	}
	if err != nil {
		return err
	}
	if !named.Mode().IsRegular() {
		return writeThrough(ctx, path, data)
	}
	// A rename needs no permission to write to the old file, so ask for it here.
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	old, statErr := f.Stat()
	if err := errors.Join(statErr, f.Close()); err != nil {
		return err
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	return replace(target, data, old)
}

func writeThrough(ctx context.Context, path string, data []byte) error {
	_, err := interruptible(ctx, func() (struct{}, error) { return struct{}{}, os.WriteFile(path, data, 0o600) })
	return err
}

// namesDescriptor reports whether path stands for an open descriptor, whatever file that descriptor writes to.
func namesDescriptor(path string) bool {
	path = filepath.Clean(path)
	directory := filepath.Dir(path)
	return path == "/dev/stdout" || path == "/dev/stderr" || directory == "/dev/fd" || directory == "/proc/self/fd"
}

// replace puts a complete file at path, or leaves what is there. The file gets the owner, group and permissions of
// old, or is readable only by its owner when old is nil. Ctrl-C does not stop it, so that it can remove its
// temporary file.
func replace(path string, data []byte, old fs.FileInfo) (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("write %s: %w", path, err)
		}
	}()
	f, err := os.CreateTemp(filepath.Dir(path), ".lines-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(f.Name()))
		}
	}()
	if err := errors.Join(fill(f, data, path, old), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func fill(f *os.File, data []byte, path string, old fs.FileInfo) error {
	if old != nil {
		if err := keepOwner(f, old); err != nil {
			return err
		}
		if err := keepPermissions(f, path, old); err != nil {
			return err
		}
	}
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Sync()
}
