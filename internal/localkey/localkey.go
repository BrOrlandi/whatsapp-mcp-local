// Package localkey is the key each AI tool on this computer can have, so the
// local listener knows the tool by more than the name it gives itself and
// can hold it to what the person chose for it ("Completo" or "Só leitura").
//
// The panel makes the key when it connects a tool and writes it into the
// tool's configuration, where the tool sends it as Authorization: Bearer
// (the bridge reads it from WHATSAPP_MCP_TOKEN, as it does the old token).
// A key is valid on the local listener only, never on the public address;
// it does not expire unused, since a tool may only be restarted days later.
// A tool without a key keeps today's rule: full access, past the optional
// token (docs/plano-permissoes-local.md, section 2).
package localkey

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/caller"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/state"
)

// Prefix starts every local key, so one is recognisable in a configuration
// file, and told apart from the old token and the server's keys.
const Prefix = "wamcp_local_"

// touchEvery bounds how often a key's last use is written.
const touchEvery = time.Minute

// ErrName is a key without a name, or with a name too long.
var ErrName = errors.New("a local key needs a name of up to 60 characters")

// Hash is what is stored of a key.
func Hash(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

// Create makes a key for a tool and keeps only its hash; the key itself is
// returned, to be written into the tool's configuration.
func Create(ctx context.Context, st *state.State, name, tool string, readOnly bool, now time.Time) (string, state.LocalKey, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || len([]rune(name)) > 60 {
		return "", state.LocalKey{}, ErrName
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	key := Prefix + base64.RawURLEncoding.EncodeToString(b)
	id := make([]byte, 6)
	_, _ = rand.Read(id)
	k := state.LocalKey{ID: "l_" + hex.EncodeToString(id), Name: name, Tool: tool, ReadOnly: readOnly, CreatedAt: now.UTC().Truncate(time.Second)}
	if err := st.AddLocalKey(ctx, k, Hash(key)); err != nil {
		return "", state.LocalKey{}, err
	}
	return key, k, nil
}

// Caller is the local caller a key stands for.
func Caller(k state.LocalKey) caller.Caller {
	c := caller.Caller{Kind: caller.Local, ConnectionID: k.ID, ConnectionName: k.Name}
	if k.ReadOnly {
		c.Categories = caller.ReadOnlyCategories()
	}
	return c
}

// Checker resolves the keys the local listener receives, and keeps their
// last use.
type Checker struct {
	st      *state.State
	now     func() time.Time
	mu      sync.Mutex
	touched map[string]time.Time
}

// NewChecker is a checker over the given state.
func NewChecker(st *state.State) *Checker {
	return &Checker{st: st, now: time.Now, touched: map[string]time.Time{}}
}

// Check resolves a bearer. found is false for anything that is not shaped
// like a local key (the old token, say), which the listener's usual rules
// then judge; a local key that is unknown or was cut is found but not valid,
// and refused, so cutting a key always ends its access.
func (c *Checker) Check(ctx context.Context, bearer string) (who caller.Caller, found, valid bool) {
	if c == nil || !strings.HasPrefix(bearer, Prefix) {
		return caller.Caller{}, false, false
	}
	k, err := c.st.LocalKeyByHash(ctx, Hash(bearer))
	if err != nil || k.RevokedAt != nil {
		return caller.Caller{}, true, false
	}
	c.touch(k.ID)
	return Caller(k), true, true
}

func (c *Checker) touch(id string) {
	now := c.now()
	c.mu.Lock()
	last, seen := c.touched[id]
	if seen && now.Sub(last) < touchEvery {
		c.mu.Unlock()
		return
	}
	c.touched[id] = now
	c.mu.Unlock()
	_ = c.st.TouchLocalKey(context.Background(), id, now)
}
