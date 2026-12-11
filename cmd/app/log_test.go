package main

import (
	"log"
	"log/slog"
	"os"
	"strings"
	"testing"
)

// What a package logs with the standard log package or slog's default, as
// the transcription does, must land in whatsapp-mcp.log: the desktop app's
// stderr is seen by no one.
func TestDefaultLoggersWriteToTheLogFile(t *testing.T) {
	prevSlog, prevFlags, prevOut := slog.Default(), log.Flags(), log.Writer()
	t.Cleanup(func() {
		slog.SetDefault(prevSlog)
		log.SetFlags(prevFlags)
		log.SetOutput(prevOut)
	})

	logger, f, err := openLog(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	useAsDefault(logger)

	log.Printf("transcription: replacing the programs failed: %v", "boom")
	slog.Warn("from slog's default", "k", "v")

	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"transcription: replacing the programs failed: boom", "from slog's default"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("whatsapp-mcp.log lacks %q; it has:\n%s", want, data)
		}
	}
}
