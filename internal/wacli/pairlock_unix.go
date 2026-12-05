//go:build !windows

package wacli

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func lockPairingStore(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}

// pairingStoreBusy reports whether lockPairingStore failed because another
// process holds the lock, not because the lock could not be taken at all.
func pairingStoreBusy(err error) bool {
	return errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN)
}
