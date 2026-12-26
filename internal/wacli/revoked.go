package wacli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

var errDeviceRevoked = errors.New("WhatsApp rejected this linked device")

type deviceRegistration struct {
	jid string
	id  int64
}

// revokedMarker is the file wacli leaves in the store when WhatsApp revokes
// the device.
const revokedMarker = "SESSION_REVOKED"

// pairDevice gives wacli the first chance to reconnect or to clean up a revoked
// device itself. A timeout, a stale marker or a failed QR scan cannot trigger
// cleanup. Retry once, with the same pairing method, after a live rejection.
func (s *Supervisor) pairDevice(ctx context.Context, gen int, phone string) error {
	store := s.cli.StoreDir
	device, lookupErr := pairingDevice(ctx, store)
	// A device left from before tells whose the stored history is, on an
	// install that never recorded it.
	if g := s.historyGuard(); g != nil && device.jid != "" {
		g.Adopt(ctx, phoneOf(device.jid))
	}
	// Since 0.31, wacli auth refuses to start while the marker is there, and
	// asks for an auth logout first. Without it, auth tries the saved device
	// as before, and a device WhatsApp still rejects gets the marker again.
	if err := dropRevokedMarker(store); err != nil {
		return fmt.Errorf("preparing to pair again: %w", err)
	}
	if err := s.runAuth(ctx, gen, phone); !errors.Is(err, errDeviceRevoked) {
		return err
	}
	if lookupErr != nil {
		return fmt.Errorf("identifying the rejected device: %w", lookupErr)
	}
	if device.jid != "" {
		if err := clearRejectedDevice(ctx, store, device); err != nil {
			return fmt.Errorf("recovering the revoked session: %w", err)
		}
	}
	if err := dropRevokedMarker(store); err != nil {
		return fmt.Errorf("recovering the revoked session: %w", err)
	}
	return s.runAuth(ctx, gen, phone)
}

// Keep the identity from before auth so a different registration that appeared
// between processes can never be cleared. Do not create a DB on first use.
func pairingDevice(ctx context.Context, store string) (d deviceRegistration, err error) {
	path := filepath.Join(store, "session.db")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return d, nil
	} else if err != nil {
		return d, err
	}
	db, err := sql.Open("sqlite", sessionURI(path)+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return d, err
	}
	defer db.Close()
	err = db.QueryRowContext(ctx, `SELECT jid, registration_id FROM whatsmeow_device
		WHERE (SELECT count(*) FROM whatsmeow_device) = 1`).Scan(&d.jid, &d.id)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return d, err
}

func sessionURI(path string) string {
	return "file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()
}

// lockStore takes the store's lock. Exclusive stops our sync; the OS lock also
// excludes another wacli using this store, including while it saves a new
// device and clears the marker.
func lockStore(store string) (*os.File, error) {
	lock, err := os.OpenFile(filepath.Join(store, "LOCK"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockPairingStore(lock); err != nil {
		lock.Close()
		if pairingStoreBusy(err) {
			// Contention reads like wacli's own lock refusal, so Exclusive
			// retries it and says how to free the store.
			return nil, &Error{Message: "cannot lock the wacli store: " + err.Error()}
		}
		return nil, fmt.Errorf("cannot lock the wacli store: %w", err)
	}
	return lock, nil
}

// dropRevokedMarker removes the marker of a revoked device, if there is one.
// It never touches the session itself.
func dropRevokedMarker(store string) error {
	marker := filepath.Join(store, revokedMarker)
	if _, err := os.Stat(marker); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	lock, err := lockStore(store)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func clearRejectedDevice(ctx context.Context, store string, device deviceRegistration) error {
	lock, err := lockStore(store)
	if err != nil {
		return err
	}
	defer lock.Close() // closing the handle releases the lock on all platforms
	if _, err := os.Stat(filepath.Join(store, revokedMarker)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil // another login already cleared the marker
		}
		return err
	}
	db, err := sql.Open("sqlite", sessionURI(filepath.Join(store, "session.db"))+"?mode=rw&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer db.Close()
	// Finish the same cascading delete as whatsmeow's DeleteDevice. Keeping
	// the database in place also keeps the panel's open readers valid. The
	// message index is a separate file and is never opened here.
	_, err = db.ExecContext(ctx, `DELETE FROM whatsmeow_device WHERE jid = ? AND registration_id = ?
		AND (SELECT count(*) FROM whatsmeow_device) = 1`, device.jid, device.id)
	return err
}
