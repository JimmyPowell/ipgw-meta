//go:build linux || darwin

package keepalive

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func flock(f *os.File, op int) error {
	for {
		err := unix.Flock(int(f.Fd()), op)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if errors.Is(err, unix.EWOULDBLOCK) {
			return ErrBusy
		}
		return err
	}
}
func lockFile(f *os.File, exclusive bool) error {
	op := unix.LOCK_SH
	if exclusive {
		op = unix.LOCK_EX
	}
	return flock(f, op|unix.LOCK_NB)
}
func unlockFile(f *os.File) error { return flock(f, unix.LOCK_UN) }
