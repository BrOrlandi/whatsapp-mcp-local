package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

// openLog writes the app's log to a file in the system's log folder, keeping
// the previous run's beside it once the file passes 10 MB.
func openLog(dir string) (*slog.Logger, *os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	path := filepath.Join(dir, "whatsapp-mcp.log")
	if info, err := os.Stat(path); err == nil && info.Size() > 10<<20 {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, nil, err
	}
	var out io.Writer = f
	if version == "dev" {
		out = io.MultiWriter(f, os.Stderr)
	}
	return slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: slog.LevelInfo})), f, nil
}

// useAsDefault makes logger the process's default, for slog and for the
// standard log package, so what the packages log without being handed a
// logger (the transcription, for one) reaches whatsapp-mcp.log too: the
// desktop app has no terminal, and its stderr is seen by no one.
func useAsDefault(logger *slog.Logger) {
	slog.SetDefault(logger)
}
