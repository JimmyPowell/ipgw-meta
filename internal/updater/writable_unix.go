//go:build !windows

package updater

import "golang.org/x/sys/unix"

// directoryWritable asks the system without creating a file. This also covers
// read-only file systems and access control lists.
func directoryWritable(dir string) bool {
	return unix.Access(dir, unix.W_OK|unix.X_OK) == nil
}
