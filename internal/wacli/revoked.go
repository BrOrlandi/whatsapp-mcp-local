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

func clearRejectedDevice(ctx context.Context, store string, device deviceRegistration) error {
	// Exclusive stops our sync. The OS lock also excludes another wacli using
	// this store, including while it saves a new device and clears the marker.
	lock, err := os.OpenFile(filepath.Join(store, "LOCK"), os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer lock.Close() // closing the handle releases the lock on all platforms
	if err := lockPairingStore(lock); err != nil {
		if pairingStoreBusy(err) {
			// Contention reads like wacli's own lock refusal, so Exclusive
			// retries it and says how to free the store.
			return &Error{Message: "cannot lock the wacli store: " + err.Error()}
		}
		return fmt.Errorf("cannot lock the wacli store: %w", err)
	}
	if _, err := os.Stat(filepath.Join(store, "SESSION_REVOKED")); err != nil {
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
