package diag

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The day's totals are counters of rare events that matter over a whole day
// (sync starting, and why; wacli asking the phone for the account's
// settings), so a day can be compared with another, or with the hour a
// notification appeared on the phone. They survive a restart of the app, and
// each change writes a day_totals line: the last one of a day is its total.

func (l *Log) totalsPath() string { return filepath.Join(l.dir, "daily-totals.json") }

func readTotals(path string) map[string]map[string]int {
	days := map[string]map[string]int{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &days)
	}
	if days == nil { // the file held null
		days = map[string]map[string]int{}
	}
	return days
}

// Daily adds one to each of today's counters. The names are fixed words, never
// anything about a person or a conversation.
func (l *Log) Daily(names ...string) {
	if l == nil || len(names) == 0 {
		return
	}
	now := l.now()
	day := now.Format("2006-01-02")
	oldest := now.AddDate(0, 0, -KeepDays).Format("2006-01-02")
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.days[day] == nil {
		l.days[day] = map[string]int{}
	}
	for _, name := range names {
		l.days[day][name]++
	}
	for d := range l.days {
		if d < oldest {
			delete(l.days, d)
		}
	}
	if b, err := json.Marshal(l.days); err == nil {
		tmp := l.totalsPath() + ".tmp"
		if os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, l.totalsPath())
		}
	}
	l.writeLocked(now, now.Format(stamp)+" app day_totals "+totalsLine(day, l.days[day])+"\n")
}

// DailyTotals are the totals of each day from since on, one line a day.
func (l *Log) DailyTotals(since time.Time) []string {
	if l == nil {
		return nil
	}
	first := since.Format("2006-01-02")
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for day, counts := range l.days {
		if day >= first {
			out = append(out, totalsLine(day, counts))
		}
	}
	sort.Strings(out)
	return out
}

func totalsLine(day string, counts map[string]int) string {
	names := make([]string, 0, len(counts))
	for n := range counts {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("day=" + day)
	for _, n := range names {
		fmt.Fprintf(&b, " %s=%d", n, counts[n])
	}
	return b.String()
}
