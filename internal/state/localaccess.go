package state

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// What 1.10 adds to give each AI tool its own access, on this computer and
// on the server, and to list the connections by access rather than by the
// name a tool gives itself (docs/plano-permissoes-local.md). Everything here
// lives in new tables, or in settings: the tables 1.9 reads keep their shape,
// so a 1.9 that opens this database again finds what it knows.

// LocalKey is the key of one AI tool on this computer: the panel writes it
// into the tool's configuration, and the local listener knows the tool by
// it. Only the SHA-256 of the key is kept.
type LocalKey struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Tool is the connect flow's key of the tool the panel configured with
	// it (claude-desktop, claude-code, codex, cursor), or empty for a key
	// pasted by hand.
	Tool       string     `json:"tool,omitempty"`
	ReadOnly   bool       `json:"read_only"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

// ClientUse is one AI tool's use of one access: which access (a key, a
// login, a local key, or none), and under which name the tool came.
type ClientUse struct {
	// Access is "key:<id>", "login:<id>", "local:<id>", or empty for a
	// tool that came without a credential of its own.
	Access    string    `json:"access"`
	Name      string    `json:"name"`
	Version   string    `json:"version,omitempty"`
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
}

func (s *State) migrateLocalAccess() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS local_keys (
			id TEXT PRIMARY KEY,
			hash TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			tool TEXT NOT NULL DEFAULT '',
			read_only INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			last_used_at INTEGER NOT NULL DEFAULT 0,
			revoked_at INTEGER NOT NULL DEFAULT 0);
		CREATE TABLE IF NOT EXISTS client_uses (
			access TEXT NOT NULL,
			name TEXT NOT NULL,
			version TEXT NOT NULL DEFAULT '',
			first_seen INTEGER NOT NULL,
			last_seen INTEGER NOT NULL,
			PRIMARY KEY (access, name));`)
	return err
}

// ---- local keys ----

// AddLocalKey keeps a new local key, by the hash of its secret.
func (s *State) AddLocalKey(ctx context.Context, k LocalKey, hash string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO local_keys (id, hash, name, tool, read_only, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		k.ID, hash, k.Name, k.Tool, k.ReadOnly, unix(k.CreatedAt))
	return err
}

const localKeyColumns = `id, name, tool, read_only, created_at, last_used_at, revoked_at`

func scanLocalKey(row interface{ Scan(...any) error }) (LocalKey, error) {
	var k LocalKey
	var created, used, revoked int64
	if err := row.Scan(&k.ID, &k.Name, &k.Tool, &k.ReadOnly, &created, &used, &revoked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return k, ErrNoAccess
		}
		return k, err
	}
	k.CreatedAt, k.LastUsedAt, k.RevokedAt = time.Unix(created, 0).UTC(), unixPtr(used), unixPtr(revoked)
	return k, nil
}

// LocalKeyByHash is the local key whose secret has this hash, revoked or not.
func (s *State) LocalKeyByHash(ctx context.Context, hash string) (LocalKey, error) {
	return scanLocalKey(s.db.QueryRowContext(ctx, `SELECT `+localKeyColumns+` FROM local_keys WHERE hash = ?`, hash))
}

// LocalKey is a local key by its id, revoked or not.
func (s *State) LocalKey(ctx context.Context, id string) (LocalKey, error) {
	return scanLocalKey(s.db.QueryRowContext(ctx, `SELECT `+localKeyColumns+` FROM local_keys WHERE id = ?`, id))
}

// LocalKeys are the local keys not revoked, newest first.
func (s *State) LocalKeys(ctx context.Context) ([]LocalKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+localKeyColumns+` FROM local_keys WHERE revoked_at = 0 ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LocalKey{}
	for rows.Next() {
		k, err := scanLocalKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// RevokeLocalKey stops a local key at once.
func (s *State) RevokeLocalKey(ctx context.Context, id string, at time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE local_keys SET revoked_at = ? WHERE id = ? AND revoked_at = 0`, unix(at), id)
	return affected(res, err)
}

// TouchLocalKey records a local key's use.
func (s *State) TouchLocalKey(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE local_keys SET last_used_at = ? WHERE id = ?`, unix(at), id)
	return err
}

// RenameLocalKey changes the name a local key is listed under.
func (s *State) RenameLocalKey(ctx context.Context, id, name string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE local_keys SET name = ? WHERE id = ? AND revoked_at = 0`, name, id)
	return affected(res, err)
}

// SetLocalKeyReadOnly changes what a local key may do, from its next request.
func (s *State) SetLocalKeyReadOnly(ctx context.Context, id string, readOnly bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE local_keys SET read_only = ? WHERE id = ? AND revoked_at = 0`, readOnly, id)
	return affected(res, err)
}

// ---- what the server's keys and logins may do ----

// SetAPIKeyReadOnly changes what a key may do, from its next request. It is
// the column 1.9 reads too, so a 1.9 opened again keeps the change.
func (s *State) SetAPIKeyReadOnly(ctx context.Context, id string, readOnly bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE api_keys SET read_only = ? WHERE id = ? AND revoked_at = 0`, readOnly, id)
	return affected(res, err)
}

// SetConnectionReadOnly changes what a login may do, from its next request.
func (s *State) SetConnectionReadOnly(ctx context.Context, id string, readOnly bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE oauth_connections SET read_only = ? WHERE id = ? AND revoked_at = 0`, readOnly, id)
	return affected(res, err)
}

// accessLabel keys the name a person gave a key or a login of the server, in
// settings: the tables 1.9 reads keep the name it was created with.
const accessLabel = "access_label:"

// AccessLabel is the name a person gave an access ("key:<id>",
// "login:<id>"), or "" for none.
func (s *State) AccessLabel(ctx context.Context, access string) (string, error) {
	return s.Setting(ctx, accessLabel+access)
}

// SetAccessLabel names an access; "" brings back the name it came with.
func (s *State) SetAccessLabel(ctx context.Context, access, name string) error {
	return s.SetSetting(ctx, accessLabel+access, name)
}

// ---- uses ----

// SeeClientUse records that a tool used an access.
func (s *State) SeeClientUse(ctx context.Context, access, name, version string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO client_uses (access, name, version, first_seen, last_seen) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (access, name) DO UPDATE SET last_seen = MAX(client_uses.last_seen, excluded.last_seen),
			version = CASE WHEN excluded.version != '' THEN excluded.version ELSE client_uses.version END`,
		access, name, version, at.Unix(), at.Unix())
	return err
}

// ClientUses are every tool's use of every access, the latest first.
func (s *State) ClientUses(ctx context.Context) ([]ClientUse, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT access, name, version, first_seen, last_seen FROM client_uses ORDER BY last_seen DESC, access, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClientUse{}
	for rows.Next() {
		var u ClientUse
		var first, last int64
		if err := rows.Scan(&u.Access, &u.Name, &u.Version, &first, &last); err != nil {
			return nil, err
		}
		u.FirstSeen, u.LastSeen = time.Unix(first, 0), time.Unix(last, 0)
		out = append(out, u)
	}
	return out, rows.Err()
}

// ForgetClientUses drops every use of an access.
func (s *State) ForgetClientUses(ctx context.Context, access string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM client_uses WHERE access = ?`, access)
	return err
}

// ForgetClientUse drops one tool's use of an access.
func (s *State) ForgetClientUse(ctx context.Context, access, name string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM client_uses WHERE access = ? AND name = ?`, access, name)
	return err
}

// clientUsesMigrated marks the one-time copy of 1.9's clients into
// client_uses as done.
const clientUsesMigrated = "client_uses_migrated"

// MigrateClientUses copies, once, the tools 1.9 saw (the clients table,
// one row per name) into client_uses. On a computer, which never had a
// public address, each becomes a use without a credential. On a server, a
// name that matches an open login's goes to that login, since 1.9 records
// a login's use under its name; the others are not copied, because nothing
// says whether they came from outside or from the server itself, and they
// come back with their next use.
func (s *State) MigrateClientUses(ctx context.Context, server bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var done int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM settings WHERE key = ?`, clientUsesMigrated).Scan(&done); err != nil {
		return err
	}
	if done > 0 {
		return nil
	}
	if server {
		_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO client_uses (access, name, version, first_seen, last_seen)
			SELECT 'login:' || o.id, c.name, c.version, c.first_seen, c.last_seen
			FROM clients c JOIN oauth_connections o ON o.client_name = c.name AND o.revoked_at = 0`)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO client_uses (access, name, version, first_seen, last_seen)
			SELECT '', name, version, first_seen, last_seen FROM clients`)
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, '1')`, clientUsesMigrated); err != nil {
		return err
	}
	return tx.Commit()
}
