//go:build !linux

package main

import (
	"io/fs"
	"os"
)

func keepPermissions(f *os.File, _ string, old fs.FileInfo) error { return f.Chmod(old.Mode().Perm()) }
