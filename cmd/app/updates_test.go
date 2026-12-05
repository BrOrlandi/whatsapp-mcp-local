package main

import (
	"log/slog"
	"testing"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/brand"
)

// "Baixar a versão nova" opens the site's download page, which offers every
// system's file, never the release on GitHub.
func TestAManualUpdateIsDownloadedFromTheSite(t *testing.T) {
	u := newUpdates(&App{logger: slog.Default(), dataDir: t.TempDir()})
	if u.u.DownloadPage != brand.DownloadURL {
		t.Fatalf("download page %q, want %q", u.u.DownloadPage, brand.DownloadURL)
	}
}
