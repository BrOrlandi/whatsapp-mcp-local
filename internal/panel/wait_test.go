package panel

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/caller"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/localkey"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/public"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/state"
)

// waitFor is the flow's wait for tool, as the page asks it.
func waitFor(t *testing.T, p *Panel, tool string, since time.Time) (bool, string) {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/wait?tool="+tool+"&since="+strconv.FormatInt(since.Unix(), 10), nil)
	r = r.WithContext(caller.With(r.Context(), caller.Caller{Kind: caller.Panel, Origin: "https://wa.example.com"}))
	out, err := p.apiWait(r)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(out)
	var w struct {
		Connected bool   `json:"connected"`
		ID        string `json:"id"`
	}
	_ = json.Unmarshal(b, &w)
	return w.Connected, w.ID
}

// login is an OAuth login approved at, under the name the tool registered.
func login(t *testing.T, st *state.State, id, name string, at time.Time) {
	t.Helper()
	if err := st.AddConnection(context.Background(), state.Connection{ID: id, ClientID: "client-" + id, ClientName: name, CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
}

// Bruno's case: Antigravity signed in with the panel's password and asked
// for the tools list. Its login goes by "Google Antigravity", the name it
// registered, which no tool's initialize name starts with; the wait ends on
// the login made since the page opened, and the row shows its logo.
func TestWaitEndsOnALoginMadeInTheFlow(t *testing.T) {
	st, ctx := listState(t), context.Background()
	p := &Panel{State: st, PublicURL: "https://wa.example.com"}
	since := time.Now().Add(-time.Minute)
	if ok, _ := waitFor(t, p, "antigravity", since); ok {
		t.Fatal("the wait ended with nothing there")
	}
	login(t, st, "c_ag", "Google Antigravity", since.Add(10*time.Second))
	if ok, _ := waitFor(t, p, "antigravity", since); ok {
		t.Fatal("a login approved but never used ended the wait")
	}
	// The tools list alone: the access marks its use, with no tool call.
	_ = st.TouchConnection(ctx, "c_ag", since.Add(20*time.Second))
	if ok, id := waitFor(t, p, "antigravity", since); !ok || id != "login:c_ag" {
		t.Fatalf("the wait did not end on the login: %v %q", ok, id)
	}
	for _, c := range p.connections(ctx, setup{}) {
		if c.ID == "login:c_ag" && (c.Key != "antigravity" || c.Mark != "antigravity") {
			t.Fatalf("the login's row: %+v", c)
		}
	}
}

// A tool that registers under a name the panel does not know still ends
// its own flow's wait, by the login made in it, and the page after the
// wait shows it connected through that row.
func TestWaitEndsOnALoginOfAnUnknownName(t *testing.T) {
	st, ctx := listState(t), context.Background()
	p := &Panel{State: st, PublicURL: "https://wa.example.com"}
	since := time.Now().Add(-time.Minute)
	login(t, st, "c_x", "mcp-remote", since.Add(time.Second))
	_ = st.SeeClientUse(ctx, "login:c_x", "mcp-remote", "1", since.Add(2*time.Second))
	if ok, id := waitFor(t, p, "cursor", since); !ok || id != "login:c_x" {
		t.Fatalf("the wait did not end on the login: %v %q", ok, id)
	}
	if ok, _ := waitFor(t, p, "outra", since); !ok {
		t.Fatal("the other tool's wait did not end on a new login")
	}
}

// With a key: the one made in the flow's first step ends the wait at its
// first request, whatever name it was given.
func TestWaitEndsOnTheKeyMadeInTheFlow(t *testing.T) {
	st, ctx := listState(t), context.Background()
	p := &Panel{State: st, PublicURL: "https://wa.example.com"}
	since := time.Now().Add(-time.Minute)
	_, k, err := public.CreateKey(ctx, st, "Meu notebook", false, since.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := waitFor(t, p, "codex", since); ok {
		t.Fatal("an unused key ended the wait")
	}
	_ = st.TouchAPIKey(ctx, k.ID, since.Add(5*time.Second))
	if ok, id := waitFor(t, p, "codex", since); !ok || id != "key:"+k.ID {
		t.Fatalf("the wait did not end on the key: %v %q", ok, id)
	}
}

// On a computer: the key the panel wrote into the tool's configuration.
func TestWaitEndsOnTheLocalKeyTheFlowWrote(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	st, ctx := listState(t), context.Background()
	p := &Panel{State: st, Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}
	since := time.Now().Add(-time.Minute)
	_, k, _ := localkey.Create(ctx, st, "Antigravity", "antigravity", false, since.Add(time.Second))
	_ = st.SeeClientUse(ctx, "local:"+k.ID, "antigravity-client", "1.5", since.Add(3*time.Second))
	if ok, id := waitFor(t, p, "antigravity", since); !ok || id != "local:"+k.ID {
		t.Fatalf("the wait did not end on the local key: %v %q", ok, id)
	}
}

// Only what was there before the page opened is left out: an access made
// before and used now, a tool seen before, a login of another tool made
// before. This tool's own old login, used now, is the tool coming back.
func TestWaitIgnoresWhatWasThereBefore(t *testing.T) {
	st, ctx := listState(t), context.Background()
	p := &Panel{State: st, PublicURL: "https://wa.example.com"}
	since := time.Now().Add(-time.Minute)
	_, old, _ := public.CreateKey(ctx, st, "Automação", false, since.Add(-time.Hour))
	_ = st.TouchAPIKey(ctx, old.ID, since.Add(5*time.Second))
	_ = st.SeeClientUse(ctx, "key:"+old.ID, "n8n", "1", since.Add(5*time.Second))
	login(t, st, "c_cc", "Claude Code (whatsapp)", since.Add(-time.Hour))
	_ = st.TouchConnection(ctx, "c_cc", since.Add(5*time.Second))
	login(t, st, "c_old", "Google Antigravity", since.Add(-time.Hour))
	_ = st.SeeClientUse(ctx, "", "windsurf", "1", since.Add(-time.Hour))
	_ = st.SeeClientUse(ctx, "", "windsurf", "1", since.Add(5*time.Second))
	for _, tool := range []string{"antigravity", "outra"} {
		if ok, id := waitFor(t, p, tool, since); ok {
			t.Fatalf("%s's wait ended on %q", tool, id)
		}
	}
	_ = st.TouchConnection(ctx, "c_old", since.Add(6*time.Second))
	if ok, id := waitFor(t, p, "antigravity", since); !ok || id != "login:c_old" {
		t.Fatalf("Antigravity's own login: %v %q", ok, id)
	}
	if ok, id := waitFor(t, p, "outra", since); ok {
		t.Fatalf("the other tool's wait ended on an old login: %q", id)
	}
}

// Any connection that shows up and is used while the page is open ends the
// wait, whatever tool it is: a login another tool registered, or a tool
// without a key.
func TestWaitCountsAnyNewConnection(t *testing.T) {
	st, ctx := listState(t), context.Background()
	p := &Panel{State: st, PublicURL: "https://wa.example.com"}
	since := time.Now().Add(-time.Minute)
	login(t, st, "c_cc", "Claude Code (whatsapp)", since.Add(time.Second))
	_ = st.TouchConnection(ctx, "c_cc", since.Add(5*time.Second))
	for _, tool := range []string{"antigravity", "claude-code", "outra"} {
		if ok, id := waitFor(t, p, tool, since); !ok || id != "login:c_cc" {
			t.Fatalf("%s's wait on a new login: %v %q", tool, ok, id)
		}
	}

	st2 := listState(t)
	p2 := &Panel{State: st2, PublicURL: "https://wa.example.com"}
	_ = st2.SeeClientUse(ctx, "", "mcp-inspector", "1", since.Add(7*time.Second))
	for _, tool := range []string{"antigravity", "outra"} {
		if ok, id := waitFor(t, p2, tool, since); !ok || id != "client:mcp-inspector" {
			t.Fatalf("%s's wait on a newcomer without a key: %v %q", tool, ok, id)
		}
	}
}

// The names the tools register with on the consent page are theirs.
func TestLoginNamesAreTheirTools(t *testing.T) {
	for name, want := range map[string]string{"Google Antigravity": "antigravity", "Antigravity": "antigravity", "Claude Code (whatsapp)": "claude-code",
		"Claude": "claude-desktop", "Codex": "codex", "codex-mcp-client": "codex", "Grok Build": "cursor", "Cursor": "cursor", "ChatGPT": "", "n8n": ""} {
		if got := loginTool(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}
