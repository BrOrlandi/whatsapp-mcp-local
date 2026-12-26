package wacli

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func revokedStore(t *testing.T) (*CLI, *sql.DB) {
	t.Helper()
	store, cli := fakeStore(t)
	for _, name := range []string{"LOCK", "SESSION_REVOKED", "DEVICE_REVOKED"} {
		if err := os.WriteFile(filepath.Join(store, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("sqlite", filepath.Join(store, "session.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`CREATE TABLE whatsmeow_device (jid TEXT PRIMARY KEY, registration_id INTEGER);
		CREATE TABLE device_keys (jid TEXT REFERENCES whatsmeow_device(jid) ON DELETE CASCADE);
		INSERT INTO whatsmeow_device VALUES ('test-device', 17);
		INSERT INTO device_keys VALUES ('test-device');`)
	if err != nil {
		t.Fatal(err)
	}
	return cli, db
}

func TestPairingRecoversRevokedDevice(t *testing.T) {
	for _, tc := range []struct {
		name, phone, state string
		marker, device     bool
		auths              int
	}{
		{"QR", "", "qr", true, true, 2},
		{"phone", "15550100000", "code", true, true, 2},
		// Revoked while the app was closed: auth is the one to find out.
		{"no marker yet", "", "qr", false, true, 2},
		// A recovery cancelled at the QR code by an app before 1.10.1.
		{"device already gone", "", "qr", true, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cli, session := revokedStore(t)
			if !tc.marker {
				if err := os.Remove(filepath.Join(cli.StoreDir, "SESSION_REVOKED")); err != nil {
					t.Fatal(err)
				}
			}
			if !tc.device {
				if _, err := session.Exec("PRAGMA foreign_keys = 1; DELETE FROM whatsmeow_device"); err != nil {
					t.Fatal(err)
				}
			}
			index, err := sql.Open("sqlite", filepath.Join(cli.StoreDir, "wacli.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer index.Close()
			if _, err := index.Exec(`CREATE TABLE messages (id TEXT); INSERT INTO messages VALUES ('kept')`); err != nil {
				t.Fatal(err)
			}
			s := NewSupervisor(cli, nil)
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { s.Run(ctx); close(done) }()
			defer func() { cancel(); <-done }()
			waitState(t, s, "not_paired")
			if err := s.StartPairing(tc.phone); err != nil {
				t.Fatal(err)
			}
			defer func() { s.CancelPairing(); s.pairWG.Wait() }()
			deadline := time.Now().Add(15 * time.Second)
			for {
				p := s.Pairing()
				if p.State == tc.state && (p.QR != "" || p.Code != "") {
					break
				}
				if p.State == "error" || time.Now().After(deadline) {
					t.Fatalf("never reached %s: %+v", tc.state, p)
				}
				time.Sleep(10 * time.Millisecond)
			}
			var keys int
			if err := session.QueryRow("SELECT count(*) FROM device_keys").Scan(&keys); err != nil || keys != 0 {
				t.Fatalf("revoked device keys: %d, %v", keys, err)
			}
			var id string
			if err := index.QueryRow("SELECT id FROM messages").Scan(&id); err != nil || id != "kept" {
				t.Fatalf("indexed message: %q, %v", id, err)
			}
			log, err := os.ReadFile(filepath.Join(cli.StoreDir, "args.log"))
			if err != nil || strings.Count(string(log), "auth --events") != tc.auths {
				t.Fatalf("expected %d auth runs, got %s (%v)", tc.auths, log, err)
			}
		})
	}
}

// A second rejection, after the old device is gone, ends the pairing with an
// error instead of clearing and retrying again.
func TestPairingStopsWhenRejectedAgain(t *testing.T) {
	cli, session := revokedStore(t)
	if err := os.WriteFile(filepath.Join(cli.StoreDir, "REJECT_ALWAYS"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewSupervisor(cli, nil)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	waitState(t, s, "not_paired")
	if err := s.StartPairing(""); err != nil {
		t.Fatal(err)
	}
	s.pairWG.Wait()
	if p := s.Pairing(); p.State != "error" || p.QR != "" || p.Code != "" {
		t.Fatalf("pairing after a second rejection: %+v", p)
	}
	log, err := os.ReadFile(filepath.Join(cli.StoreDir, "args.log"))
	if err != nil || strings.Count(string(log), "auth --events") != 2 {
		t.Fatalf("expected exactly one retry, got %s (%v)", log, err)
	}
	var devices int
	if err := session.QueryRow("SELECT count(*) FROM whatsmeow_device").Scan(&devices); err != nil || devices != 0 {
		t.Fatalf("revoked device left after the retry: %d, %v", devices, err)
	}
}

func TestRecoveryKeepsUnconfirmedOrChangedDevice(t *testing.T) {
	for _, scenario := range []string{"marker cleared", "registration changed", "multiple devices", "store locked", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			cli, db := revokedStore(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			device, err := pairingDevice(ctx, cli.StoreDir)
			if err != nil {
				t.Fatal(err)
			}
			wantDevices := 1
			switch scenario {
			case "marker cleared":
				err = os.Remove(filepath.Join(cli.StoreDir, "SESSION_REVOKED"))
			case "registration changed":
				_, err = db.Exec("UPDATE whatsmeow_device SET registration_id = 18")
			case "multiple devices":
				_, err = db.Exec("INSERT INTO whatsmeow_device VALUES ('second-device', 19)")
				wantDevices = 2
			case "store locked":
				f, openErr := os.OpenFile(filepath.Join(cli.StoreDir, "LOCK"), os.O_RDWR, 0)
				if openErr != nil {
					t.Fatal(openErr)
				}
				defer f.Close()
				err = lockPairingStore(f)
			case "cancelled":
				cancel()
			}
			if err != nil {
				t.Fatal(err)
			}
			err = clearRejectedDevice(ctx, cli.StoreDir, device)
			if scenario != "store locked" && scenario != "cancelled" && err != nil {
				t.Fatal(err)
			}
			if scenario == "store locked" && !IsLockError(err) {
				t.Fatalf("expected lock contention that Exclusive retries, got %v", err)
			}
			if scenario == "cancelled" && !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
			var devices int
			if err := db.QueryRow("SELECT count(*) FROM whatsmeow_device").Scan(&devices); err != nil || devices != wantDevices {
				t.Fatalf("remaining devices: %d, %v", devices, err)
			}
		})
	}
}

func TestOnlyLoginRevocationTriggersRecovery(t *testing.T) {
	const rejected = `{"event":"logged_out","data":{"on_connect":true}}`
	for _, tc := range []struct {
		events string
		want   bool
	}{
		{rejected, true},
		{`{"event":"error","data":{"message":"websocket timeout"}}`, false},
		{`{"event":"logged_out","data":{"on_connect":false}}`, false},
		{`{"event":"qr_code","data":{"code":"test"}}` + "\n" + rejected, false},
		{`{"event":"pair_code","data":{"code":"test"}}` + "\n" + rejected, false},
	} {
		s := NewSupervisor(nil, nil)
		if _, got := s.readPairingEvents(0, strings.NewReader(tc.events), func() {}); got != tc.want {
			t.Errorf("recovery for %s: got %t, want %t", tc.events, got, tc.want)
		}
	}
}
