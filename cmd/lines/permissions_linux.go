package main

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

const accessList = "system.posix_acl_access"

// keepPermissions gives f the access list of the file at path, or the permission bits of old when it has none. With a
// list, the group bits are only an upper limit, so copying them alone could give the group more access.
func keepPermissions(f *os.File, path string, old fs.FileInfo) error {
	const largest = 1 << 16
	list := make([]byte, largest)
	n, err := syscall.Getxattr(path, accessList, list)
	if errors.Is(err, syscall.ENOTSUP) {
		return f.Chmod(old.Mode().Perm())
	}
	if errors.Is(err, syscall.ENODATA) {
		// The directory may have given f a list that the old file does not have.
		if err := syscall.Removexattr(f.Name(), accessList); err != nil && !errors.Is(err, syscall.ENODATA) {
			return os.NewSyscallError("removexattr", err)
		}
		return f.Chmod(old.Mode().Perm())
	}
	if err != nil {
		return os.NewSyscallError("getxattr", err)
	}
	return os.NewSyscallError("setxattr", syscall.Setxattr(f.Name(), accessList, list[:n], 0))
}
