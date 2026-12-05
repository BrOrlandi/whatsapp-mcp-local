//go:build !windows

package wacli

import (
	"os"

	"golang.org/x/sys/unix"
)

func lockPairingStore(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}
