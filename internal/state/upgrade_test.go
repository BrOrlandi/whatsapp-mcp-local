package state

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// tableSQL is every table's CREATE statement, by name.
func tableSQL(t *testing.T, path string) map[string]string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT name, sql FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, q string
		_ = rows.Scan(&name, &q)
		out[name] = q
	}
	return out
}

// A state.db made by 1.9.7 (testdata/state-1.9.7.db: three tools seen, a
// read-only API key, a login, a tool's custom name), opened by this
// version: every table 1.9 knows keeps its shape and rows, so 1.9 can open
// it again; the tools it saw become uses without a credential, on a
// computer; and nothing that gives access changes.
func TestUpgradeFrom197(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "state-1.9.7.db"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "state.db")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	before := tableSQL(t, path)
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := st.MigrateClientUses(ctx, false); err != nil {
		t.Fatal(err)
	}
	clients, _ := st.Clients(ctx)
	uses, _ := st.ClientUses(ctx)
	if len(clients) != 3 || len(uses) != 3 {
		t.Fatalf("clients %d, uses %d", len(clients), len(uses))
	}
	for _, u := range uses {
		if u.Access != "" {
			t.Fatalf("a 1.9 tool came with a credential: %+v", u)
		}
	}
	keys, _ := st.APIKeys(ctx)
	logins, _ := st.Connections(ctx)
	if len(keys) != 1 || !keys[0].ReadOnly || len(logins) != 1 || logins[0].ReadOnly {
		t.Fatalf("keys %+v, logins %+v", keys, logins)
	}
	if label, _ := st.Setting(ctx, "client_label:Orca"); label != "Meu Orca" {
		t.Fatalf("a tool's name: %q", label)
	}
	if lk, _ := st.LocalKeys(ctx); len(lk) != 0 {
		t.Fatalf("local keys made on upgrade: %+v", lk)
	}
	st.Close()
	after := tableSQL(t, path)
	for name, q := range before {
		if after[name] != q {
			t.Errorf("table %s changed:\n%s\n%s", name, q, after[name])
		}
	}
	for _, name := range []string{"local_keys", "client_uses"} {
		if after[name] == "" {
			t.Errorf("no table %s", name)
		}
	}
}
