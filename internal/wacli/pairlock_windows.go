package wacli

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// Match the first-byte lock used by the bundled wacli.
func lockPairingStore(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
}

// pairingStoreBusy reports whether lockPairingStore failed because another
// process holds the lock, not because the lock could not be taken at all.
func pairingStoreBusy(err error) bool {
	return errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
