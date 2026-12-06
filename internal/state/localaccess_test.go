package state

import (
	"context"
	"testing"
	"time"
)

func openState(t *testing.T) *State {
	t.Helper()
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestLocalKeys(t *testing.T) {
	st, ctx := openState(t), context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	if err := st.AddLocalKey(ctx, LocalKey{ID: "l_1", Name: "Claude Code", Tool: "claude-code", ReadOnly: true, CreatedAt: now}, "h1"); err != nil {
		t.Fatal(err)
	}
	k, err := st.LocalKeyByHash(ctx, "h1")
	if err != nil || k.ID != "l_1" || !k.ReadOnly || k.Tool != "claude-code" || k.LastUsedAt != nil {
		t.Fatalf("%+v %v", k, err)
	}
	if err := st.RenameLocalKey(ctx, "l_1", "Meu Claude"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetLocalKeyReadOnly(ctx, "l_1", false); err != nil {
		t.Fatal(err)
	}
	_ = st.TouchLocalKey(ctx, "l_1", now)
	if k, _ = st.LocalKey(ctx, "l_1"); k.Name != "Meu Claude" || k.ReadOnly || k.LastUsedAt == nil {
		t.Fatalf("%+v", k)
	}
	if err := st.RevokeLocalKey(ctx, "l_1", now); err != nil {
		t.Fatal(err)
	}
	if keys, _ := st.LocalKeys(ctx); len(keys) != 0 {
		t.Fatalf("a cut key is listed: %+v", keys)
	}
	if err := st.RevokeLocalKey(ctx, "l_1", now); err != ErrNoAccess {
		t.Fatalf("cut twice: %v", err)
	}
	if err := st.SetLocalKeyReadOnly(ctx, "l_1", true); err != ErrNoAccess {
		t.Fatalf("a cut key changed: %v", err)
	}
}

// A key's and a login's level is the read_only 1.9 reads too; a new name
// lives in settings, so 1.9 keeps the one it knows.
func TestServerAccessLevelAndName(t *testing.T) {
	st, ctx := openState(t), context.Background()
	now := time.Now()
	_ = st.AddAPIKey(ctx, APIKey{ID: "k_1", Name: "n8n", CreatedAt: now}, "kh")
	_ = st.AddConnection(ctx, Connection{ID: "c_1", ClientID: "x", ClientName: "Claude", CreatedAt: now})
	if err := st.SetAPIKeyReadOnly(ctx, "k_1", true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetConnectionReadOnly(ctx, "c_1", true); err != nil {
		t.Fatal(err)
	}
	k, _ := st.APIKeyByHash(ctx, "kh")
	c, _ := st.Connection(ctx, "c_1")
	if !k.ReadOnly || !c.ReadOnly || k.Name != "n8n" {
		t.Fatalf("%+v %+v", k, c)
	}
	_ = st.SetAccessLabel(ctx, "key:k_1", "Automação")
	if v, _ := st.AccessLabel(ctx, "key:k_1"); v != "Automação" {
		t.Fatalf("label %q", v)
	}
	_ = st.RevokeConnection(ctx, "c_1", now)
	if err := st.SetConnectionReadOnly(ctx, "c_1", false); err != ErrNoAccess {
		t.Fatalf("a cut login changed: %v", err)
	}
}

func TestClientUses(t *testing.T) {
	st, ctx := openState(t), context.Background()
	t0 := time.Unix(1_800_000_000, 0)
	_ = st.SeeClientUse(ctx, "local:l_1", "claude-code", "2.1", t0)
	_ = st.SeeClientUse(ctx, "local:l_1", "claude-code", "", t0.Add(time.Hour))
	_ = st.SeeClientUse(ctx, "", "cursor", "1", t0)
	uses, _ := st.ClientUses(ctx)
	if len(uses) != 2 || uses[0].Access != "local:l_1" || uses[0].Version != "2.1" || !uses[0].LastSeen.Equal(t0.Add(time.Hour)) || !uses[0].FirstSeen.Equal(t0) {
		t.Fatalf("%+v", uses)
	}
	_ = st.ForgetClientUses(ctx, "local:l_1")
	if uses, _ = st.ClientUses(ctx); len(uses) != 1 || uses[0].Name != "cursor" {
		t.Fatalf("%+v", uses)
	}
}

// On a computer, every tool 1.9 saw becomes a use without a credential; on
// a server, only a name that is an open login's, under that login. Once.
func TestMigrateClientUses(t *testing.T) {
	ctx := context.Background()
	seed := func(st *State) {
		t0 := time.Unix(1_800_000_000, 0)
		_ = st.SeeClient(ctx, "claude-code", "2.1", t0)
		_ = st.SeeClient(ctx, "Claude", "", t0)
		_ = st.SeeClient(ctx, "mcp", "", t0)
		_ = st.AddConnection(ctx, Connection{ID: "c_1", ClientID: "x", ClientName: "Claude", CreatedAt: t0})
		_ = st.AddConnection(ctx, Connection{ID: "c_2", ClientID: "y", ClientName: "mcp", CreatedAt: t0})
		_ = st.RevokeConnection(ctx, "c_2", t0)
	}
	computer := openState(t)
	seed(computer)
	if err := computer.MigrateClientUses(ctx, false); err != nil {
		t.Fatal(err)
	}
	uses, _ := computer.ClientUses(ctx)
	if len(uses) != 3 {
		t.Fatalf("computer: %+v", uses)
	}
	for _, u := range uses {
		if u.Access != "" {
			t.Fatalf("computer: %+v", u)
		}
	}
	server := openState(t)
	seed(server)
	if err := server.MigrateClientUses(ctx, true); err != nil {
		t.Fatal(err)
	}
	uses, _ = server.ClientUses(ctx)
	if len(uses) != 1 || uses[0].Access != "login:c_1" || uses[0].Name != "Claude" {
		t.Fatalf("server: %+v", uses)
	}
	// Once: what is forgotten afterwards does not come back.
	_ = server.ForgetClientUses(ctx, "login:c_1")
	_ = server.MigrateClientUses(ctx, true)
	if uses, _ = server.ClientUses(ctx); len(uses) != 0 {
		t.Fatalf("migrated twice: %+v", uses)
	}
}
