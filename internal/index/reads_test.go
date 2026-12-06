package index

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// schema is the part of wacli's store these queries read.
const schema = `
CREATE TABLE chats (jid TEXT PRIMARY KEY, kind TEXT NOT NULL, name TEXT, last_message_ts INTEGER, archived INTEGER NOT NULL DEFAULT 0,
	pinned INTEGER NOT NULL DEFAULT 0, muted_until INTEGER NOT NULL DEFAULT 0, unread INTEGER NOT NULL DEFAULT 0, unread_count INTEGER NOT NULL DEFAULT 0);
CREATE TABLE contacts (jid TEXT PRIMARY KEY, phone TEXT, push_name TEXT, full_name TEXT, first_name TEXT, business_name TEXT, system_name TEXT, updated_at INTEGER NOT NULL);
CREATE TABLE groups (jid TEXT PRIMARY KEY, name TEXT, owner_jid TEXT, created_ts INTEGER, is_parent INTEGER NOT NULL DEFAULT 0, linked_parent_jid TEXT, left_at INTEGER, updated_at INTEGER NOT NULL);
CREATE TABLE group_participants (group_jid TEXT NOT NULL, user_jid TEXT NOT NULL, role TEXT, updated_at INTEGER NOT NULL, PRIMARY KEY (group_jid, user_jid));
CREATE TABLE contact_aliases (jid TEXT PRIMARY KEY, alias TEXT NOT NULL, notes TEXT, updated_at INTEGER NOT NULL);
CREATE TABLE messages (rowid INTEGER PRIMARY KEY AUTOINCREMENT, chat_jid TEXT NOT NULL, chat_name TEXT, msg_id TEXT NOT NULL, sender_jid TEXT, sender_name TEXT,
	ts INTEGER NOT NULL, from_me INTEGER NOT NULL, text TEXT, display_text TEXT, quoted_msg_id TEXT, quoted_sender_jid TEXT,
	is_forwarded INTEGER NOT NULL DEFAULT 0, forwarding_score INTEGER NOT NULL DEFAULT 0, reaction_to_id TEXT, reaction_emoji TEXT,
	media_type TEXT, media_caption TEXT, filename TEXT, mime_type TEXT, direct_path TEXT, local_path TEXT, revoked INTEGER NOT NULL DEFAULT 0,
	deleted_for_me INTEGER NOT NULL DEFAULT 0, deleted_at INTEGER, edited INTEGER NOT NULL DEFAULT 0, buttons TEXT, UNIQUE(chat_jid, msg_id));
CREATE TABLE polls (chat_jid TEXT NOT NULL, msg_id TEXT NOT NULL, sender_jid TEXT, question TEXT NOT NULL, options_json TEXT NOT NULL,
	selectable_count INTEGER NOT NULL DEFAULT 1, created_ts INTEGER NOT NULL, PRIMARY KEY (chat_jid, msg_id));
CREATE TABLE message_locations (chat_jid TEXT NOT NULL, msg_id TEXT NOT NULL, latitude REAL NOT NULL, longitude REAL NOT NULL, name TEXT, address TEXT,
	is_live INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (chat_jid, msg_id));`

const (
	mae     = "5511900000001@s.whatsapp.net"
	lucas   = "5511900000002@s.whatsapp.net"
	familia = "120363000000000001@g.us"
	me      = "5511999999999"
)

// store builds a wacli store in a temporary folder and opens it the way the
// daemon does, read-only.
func store(t *testing.T, now time.Time) *Index {
	t.Helper()
	x, _ := storeAt(t, now)
	return x
}

// storeAt is store that also says where the file is, for a test that adds
// rows of its own.
func storeAt(t *testing.T, now time.Time) (*Index, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "wacli.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	ago := func(d time.Duration) int64 { return now.Add(-d).Unix() }
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO chats (jid, kind, name, last_message_ts, unread_count) VALUES (?, 'dm', 'Mãe', ?, 2), (?, 'dm', 'Lucas', ?, 0), (?, 'group', 'Família', ?, 3)`,
		mae, ago(time.Hour), lucas, ago(2*time.Hour), familia, ago(30*time.Minute))
	msg := func(chat, id, sender string, d time.Duration, fromMe bool, text, media, reactionTo string) {
		exec(`INSERT INTO messages (chat_jid, msg_id, sender_jid, ts, from_me, text, media_type, reaction_to_id) VALUES (?, ?, ?, ?, ?, ?, NULLIF(?,''), NULLIF(?,''))`,
			chat, id, sender, ago(d), fromMe, text, media, reactionTo)
	}
	// Mãe asked, I answered, she wrote twice more: waiting.
	msg(mae, "M1", mae, 5*time.Hour, false, "Vem almoçar domingo?", "", "")
	msg(mae, "M2", me+"@s.whatsapp.net", 4*time.Hour, true, "Vou sim", "", "")
	msg(mae, "M3", mae, 2*time.Hour, false, "Traz a sobremesa", "", "")
	msg(mae, "M4", mae, time.Hour, false, "E o refri", "", "")
	msg(mae, "R1", mae, 50*time.Minute, false, "", "", "M2") // a reaction: not a message
	// Lucas ended it with a thanks: not waiting once closings are ignored.
	msg(lucas, "L1", me+"@s.whatsapp.net", 3*time.Hour, true, "Te mandei o arquivo", "", "")
	msg(lucas, "L2", lucas, 2*time.Hour, false, "obrigado!", "", "")
	// Família: someone mentions me after my last message.
	msg(familia, "F1", me+"@s.whatsapp.net", 3*time.Hour, true, "Bom dia", "", "")
	msg(familia, "F2", lucas, 2*time.Hour, false, "Foto", "image", "")
	msg(familia, "F3", mae, 30*time.Minute, false, fmt.Sprintf("@%s você vem?", me), "", "")
	x, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close() })
	return x, path
}

func TestStatsAndCounts(t *testing.T) {
	now := time.Now()
	x := store(t, now)
	ctx := context.Background()
	n, err := x.CountMessages(ctx, Filter{ChatJID: mae})
	if err != nil || n != 4 {
		t.Fatalf("count = %d, %v; want 4 (the reaction left out)", n, err)
	}
	if n, _ := x.CountMessages(ctx, Filter{Direction: "out"}); n != 3 {
		t.Errorf("sent = %d, want 3", n)
	}
	if n, _ := x.CountMessages(ctx, Filter{MediaType: "image"}); n != 1 {
		t.Errorf("images = %d, want 1", n)
	}
	if n, _ := x.CountMessages(ctx, Filter{ExcludeGroups: true}); n != 6 {
		t.Errorf("outside groups = %d, want 6", n)
	}
	if n, _ := x.CountMessages(ctx, Filter{Since: now.Add(-150 * time.Minute)}); n != 5 {
		t.Errorf("since 2h30 = %d, want 5", n)
	}
	buckets, total, groups, err := x.Stats(ctx, Filter{}, "chat", 2)
	if err != nil {
		t.Fatal(err)
	}
	if total != 9 || groups != 3 || len(buckets) != 2 || buckets[0].Key != mae || buckets[0].Count != 4 {
		t.Errorf("by chat: %+v total %d groups %d", buckets, total, groups)
	}
	buckets, _, _, err = x.Stats(ctx, Filter{}, "sender", 10)
	if err != nil || buckets[0].Key != mae {
		t.Errorf("by sender: %+v %v", buckets, err)
	}
	if _, _, _, err := x.Stats(ctx, Filter{}, "day", 10); err != nil {
		t.Errorf("by day: %v", err)
	}
	if _, _, _, err := x.Stats(ctx, Filter{}, "week", 10); err == nil {
		t.Error("an unknown grouping should be refused")
	}
	var ids []string
	_ = x.EachMessage(ctx, Filter{ChatJID: mae}, func(r Row) error { ids = append(ids, r.ID); return nil })
	if fmt.Sprint(ids) != "[M1 M2 M3 M4]" {
		t.Errorf("export order = %v", ids)
	}
}

func TestTriageQueries(t *testing.T) {
	now := time.Now()
	x := store(t, now)
	ctx := context.Background()
	last, err := x.LastMessages(ctx, now.Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	byChat := map[string]Row{}
	for _, r := range last {
		byChat[r.ChatJID] = r
	}
	if byChat[mae].ID != "M4" || byChat[lucas].ID != "L2" || byChat[familia].ID != "F3" {
		t.Errorf("latest per chat: %+v", byChat)
	}
	count, since, err := x.Waiting(ctx, mae)
	if err != nil || count != 2 || since.Unix() != now.Add(-2*time.Hour).Unix() {
		t.Errorf("waiting = %d since %v, %v", count, since, err)
	}
	mentions, err := x.Mentions(ctx, []string{me, "123456789012345"}, "", now.Add(-24*time.Hour), 10)
	if err != nil || len(mentions) != 1 || mentions[0].ID != "F3" {
		t.Errorf("mentions = %+v, %v", mentions, err)
	}
	if got := x.LastSent(ctx, familia); got.Unix() != now.Add(-3*time.Hour).Unix() {
		t.Errorf("last sent = %v", got)
	}
	unread, err := x.UnreadChats(ctx, false, 10)
	if err != nil || len(unread) != 2 || unread[0].JID != familia || unread[0].Unread != 3 {
		t.Errorf("unread = %+v, %v", unread, err)
	}
	in, err := x.Incoming(ctx, mae, 2)
	if err != nil || len(in) != 2 || in[0].ID != "M4" {
		t.Errorf("incoming = %+v, %v", in, err)
	}
	if !x.ChatKnown(ctx, mae) || x.ChatKnown(ctx, "5511000000000@s.whatsapp.net") {
		t.Error("ChatKnown is wrong")
	}
}

// TestStatusCountsOnlyVisibleMessages is the "phantom newest message": right
// after pairing, wacli stores protocol messages between the account's own
// devices as content-free "(message)" rows, newer than anything real. The
// status read them as the newest message, one no conversation or search could
// show. Reactions, statuses and channels are not messages either.
func TestStatusCountsOnlyVisibleMessages(t *testing.T) {
	now := time.Now()
	x, path := storeAt(t, now)
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	self := me + "@s.whatsapp.net"
	ago := func(d time.Duration) int64 { return now.Add(-d).Unix() }
	for _, q := range []struct {
		sql  string
		args []any
	}{
		// Placeholders, outgoing and incoming, newer than every real message.
		{`INSERT INTO messages (chat_jid, msg_id, sender_jid, ts, from_me, text, display_text) VALUES (?, 'X1', ?, ?, 1, '', '(message)'), (?, 'X2', ?, ?, 0, NULL, '(message)'), (?, 'X3', ?, ?, 0, '', '> Vou sim' || char(10) || '(message)')`,
			[]any{self, self, ago(time.Minute), lucas, lucas, ago(2 * time.Minute), mae, mae, ago(3 * time.Minute)}},
		// A status and a channel post, newer still.
		{`INSERT INTO messages (chat_jid, msg_id, sender_jid, ts, from_me, text, display_text) VALUES ('status@broadcast', 'S1', ?, ?, 0, 'meu status', 'meu status'), ('120363000000000009@newsletter', 'N1', '', ?, 0, 'novidade', 'novidade')`,
			[]any{lucas, ago(30 * time.Second), ago(20 * time.Second)}},
		// A location carries no text but is a real message: 10 minutes ago.
		{`INSERT INTO messages (chat_jid, msg_id, sender_jid, ts, from_me, text, display_text) VALUES (?, 'LOC', ?, ?, 0, '', '(message)')`,
			[]any{lucas, lucas, ago(10 * time.Minute)}},
		{`INSERT INTO message_locations (chat_jid, msg_id, latitude, longitude) VALUES (?, 'LOC', -23.5, -46.6)`, []any{lucas}},
	} {
		if _, err := db.Exec(q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	ctx := context.Background()
	want := now.Add(-10 * time.Minute).Unix()

	c, err := x.Coverage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c.Newest == nil || c.Newest.Unix() != want {
		t.Errorf("coverage newest = %v, want the location 10 minutes ago", c.Newest)
	}
	if c.Messages != 10 || c.Chats != 3 {
		t.Errorf("coverage = %d messages in %d chats, want 10 in 3 (the 9 real ones and the location)", c.Messages, c.Chats)
	}

	a, err := x.Activity(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if a.NewestIncoming == nil || a.NewestIncoming.Unix() != want || a.NewestAny == nil || a.NewestAny.Unix() != want {
		t.Errorf("activity newest = %v / %v, want the location", a.NewestIncoming, a.NewestAny)
	}
	if a.LastHour != 3 {
		t.Errorf("last hour = %d, want 3 (F3, M4 and the location; not the reaction, placeholders, status or channel)", a.LastHour)
	}

	chats, err := x.RecentChats(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range chats {
		if p.JID == self {
			t.Errorf("chat list shows a placeholder: %+v", p)
		}
	}
	if n, _ := x.CountMessages(ctx, Filter{ChatJID: mae}); n != 4 {
		t.Errorf("Mãe = %d messages, want 4 (the placeholder reply left out)", n)
	}
}

// TestPlaceholdersInTheChatWithOneself: wacli stores the protocol messages the
// account's own devices exchange as content-free "(message)" rows in the chat
// with oneself. The readers that go through wacli drop them by asking which
// rows are placeholders, and size their request by how many a period holds; a
// location, which also has no text, is a real message.
func TestPlaceholdersInTheChatWithOneself(t *testing.T) {
	now := time.Now()
	x, path := storeAt(t, now)
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	self := me + "@s.whatsapp.net"
	ago := func(d time.Duration) int64 { return now.Add(-d).Unix() }
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO messages (chat_jid, msg_id, sender_jid, ts, from_me, text, display_text) VALUES
			(?, 'P1', ?, ?, 1, '', '(message)'), (?, 'P2', ?, ?, 1, NULL, '(message)'),
			(?, 'REAL', ?, ?, 1, 'Ola teste 123', 'Ola teste 123'), (?, 'LOC', ?, ?, 1, '', '(message)')`,
			[]any{self, self, ago(time.Minute), self, self, ago(3 * time.Hour), self, self, ago(2 * time.Minute), self, self, ago(4 * time.Minute)}},
		{`INSERT INTO message_locations (chat_jid, msg_id, latitude, longitude) VALUES (?, 'LOC', -23.5, -46.6)`, []any{self}},
	} {
		if _, err := db.Exec(q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	ctx := context.Background()

	got, err := x.WhichPlaceholders(ctx, []MessageKey{{self, "P1"}, {self, "P2"}, {self, "REAL"}, {self, "LOC"}, {lucas, "P1"}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[MessageKey]bool{{self, "P1"}: true, {self, "P2"}: true}
	if len(got) != len(want) || !got[MessageKey{self, "P1"}] || !got[MessageKey{self, "P2"}] {
		t.Errorf("WhichPlaceholders = %v, want %v", got, want)
	}

	if n, err := x.Placeholders(ctx, self, time.Time{}, time.Time{}); err != nil || n != 2 {
		t.Errorf("Placeholders over all time = %d, %v; want 2", n, err)
	}
	if n, err := x.Placeholders(ctx, self, now.Add(-time.Hour), now); err != nil || n != 1 {
		t.Errorf("Placeholders over the last hour = %d, %v; want 1", n, err)
	}
}

// TestActivityCountsTheMonthAndReceipts: the month's incoming messages say
// how much the account normally receives, and the newest delivery or read
// receipt proves the device receives on an account nobody writes to; a store
// without the receipts table still answers.
func TestActivityCountsTheMonthAndReceipts(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	x, path := storeAt(t, now)
	a, err := x.Activity(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if a.NewestReceipt != nil {
		t.Errorf("receipt %v from a store without receipts", a.NewestReceipt)
	}
	before := a.IncomingMonth
	if before == 0 {
		t.Fatal("no incoming message counted in the month")
	}

	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := now.Add(-5 * time.Minute).Unix()
	for _, q := range []string{
		`CREATE TABLE message_receipts (chat_jid TEXT NOT NULL, msg_id TEXT NOT NULL, recipient_jid TEXT NOT NULL, status TEXT NOT NULL, ts INTEGER NOT NULL, PRIMARY KEY (chat_jid, msg_id, recipient_jid))`,
		fmt.Sprintf(`INSERT INTO message_receipts VALUES ('%s', 'M2', '%s', 'read', %d), ('%s', 'L1', '%s', 'delivered', %d)`, mae, mae, at, lucas, lucas, at-600),
		// Older than 30 days: not this month's.
		fmt.Sprintf(`INSERT INTO messages (chat_jid, msg_id, sender_jid, ts, from_me, text) VALUES ('%s', 'OLD', '%s', %d, 0, 'antiga')`, mae, mae, now.Add(-40*24*time.Hour).Unix()),
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	a, err = x.Activity(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if a.NewestReceipt == nil || a.NewestReceipt.Unix() != at {
		t.Errorf("newest receipt = %v, want 5 minutes ago", a.NewestReceipt)
	}
	if a.IncomingMonth != before {
		t.Errorf("incoming in 30 days = %d, want %d (a 40-day-old message is not this month's)", a.IncomingMonth, before)
	}
}
