package diag

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDailyTotalsSurviveARestartAndStartOverEachDay(t *testing.T) {
	dir := t.TempDir()
	var mu sync.Mutex
	clock := time.Date(2026, 12, 26, 22, 0, 0, 0, time.Local)
	now := func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	advance := func(d time.Duration) { mu.Lock(); clock = clock.Add(d); mu.Unlock() }
	start := func() *Log {
		l, err := open(filepath.Join(dir, "diag"), dir, now)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := start()
	l.Daily("sync_starts", "sync_starts_app_started")
	l.Close()
	l = start()
	defer func() { l.Close() }()
	l.Daily("sync_starts", "sync_starts_exited")
	first := "day=2026-12-26 sync_starts=2 sync_starts_app_started=1 sync_starts_exited=1"
	if got := strings.Join(l.DailyTotals(now()), "\n"); got != first {
		t.Errorf("totals after a restart = %q", got)
	}
	advance(4 * time.Hour)
	l.Daily("sync_starts")
	if got := strings.Join(l.DailyTotals(now().AddDate(0, 0, -1)), "\n"); got != first+"\nday=2026-12-27 sync_starts=1" {
		t.Errorf("totals of two days = %q", got)
	}
	var out strings.Builder
	if _, err := l.WriteSince(&out, now().AddDate(0, 0, -1)); err != nil || !strings.Contains(out.String(), "app day_totals "+first+"\n") {
		t.Errorf("the log lacks the day's total: %v\n%s", err, out.String())
	}
	advance((KeepDays + 2) * 24 * time.Hour)
	l.Daily("sync_starts")
	if got := l.DailyTotals(time.Time{}); len(got) != 1 {
		t.Errorf("old days kept: %q", got)
	}
	var none *Log
	none.Daily("x")
	if none.DailyTotals(now()) != nil {
		t.Error("a nil log has totals")
	}
}
