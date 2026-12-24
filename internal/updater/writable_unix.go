//go:build !windows

package updater

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// directoryWritable asks the system without creating a file. This also covers
// read-only file systems and access control lists.
func directoryWritable(dir string) bool {
	return unix.Access(dir, unix.W_OK|unix.X_OK) == nil
}

func systemOwned(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == 0
}
