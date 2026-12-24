package mcp

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/wacli"
)

// oggPage is one page holding whole packets, each shorter than 255 bytes.
func oggPage(serial uint32, position int64, packets ...[]byte) []byte {
	p := append([]byte("OggS"), 0, 0)
	p = binary.LittleEndian.AppendUint64(p, uint64(position))
	p = binary.LittleEndian.AppendUint32(p, serial)
	p = append(p, make([]byte, 8)...) // sequence and checksum
	p = append(p, byte(len(packets)))
	for _, b := range packets {
		p = append(p, byte(len(b)))
	}
	return append(p, bytes.Join(packets, nil)...)
}

func TestOggOpusSeconds(t *testing.T) {
	const preSkip = 312
	opusHead := append([]byte("OpusHead\x01\x01"), 0x38, 0x01, 0x80, 0xbb, 0, 0, 0, 0, 0)
	head := append(oggPage(7, 0, opusHead), oggPage(7, 0, []byte("OpusTags\x00\x00\x00\x00\x00\x00\x00\x00"))...)
	file := func(pages ...[]byte) []byte { return append(bytes.Clone(head), bytes.Join(pages, nil)...) }
	// A second of audio: 50 packets of one 20 ms frame.
	second := make([][]byte, 50)
	for i := range second {
		second[i] = []byte("\x48audio")
	}
	page := func(position int64) []byte { return oggPage(7, position, second...) }
	// The last page ends the stream before its samples do (RFC 7845, 4.4).
	trimmed := page(24000)
	trimmed[5] = 4
	// Audio whose bytes read as a page of this very stream, much later.
	fake := append([]byte("\x48"), oggPage(7, 480312, []byte("x"))...)
	// A packet over two pages: the first one ends none.
	begun := append(oggPage(7, -1), 0)
	begun[26], begun[27] = 1, 255
	begun = append(begun, append([]byte("\x48"), make([]byte, 254)...)...)

	for name, c := range map[string]struct {
		data []byte
		want int64
	}{
		"rounded up":            {file(page(48000), page(872676)), 19},
		"exact, less pre-skip":  {file(page(48000), page(2*48000+preSkip)), 2},
		"shorter than a second": {file(oggPage(7, 4800, second[:5]...)), 1},
		"end trimmed":           {file(trimmed), 1},
		"no packet ends last":   {file(page(48000), page(3*48000+preSkip), page(-1)), 3},
		"no packet ends first":  {file(begun, oggPage(7, 960, []byte("rest")), page(3*48000+preSkip)), 3},
		"another stream last":   {file(page(48000), page(3*48000+preSkip), oggPage(8, 9*48000, []byte("x"))), 3},
		"page inside the audio": {file(page(48000), oggPage(7, 3*48000+preSkip, fake)), 3},
		"cut from the middle":   {file(page(61*48000), page(62*48000+preSkip)), 2},
		"last page cut short":   {file(page(48000), page(3*48000+preSkip), page(9 * 48000)[:200]), 3},
		"long file":             {file(page(48000), bytes.Repeat(page(2*48000), 1000), page(60*48000+preSkip)), 60},
		"longer than wacli has": {file(page(48000), page((1<<32)*48000+preSkip)), 0},
		"garbage in the middle": {file(page(48000), []byte("not a page, but long enough to be one"), page(3*48000)), 0},
		"no audio":              {head, 0},
		"cut header":            {[]byte("OggS\x00\x02\x00\x00OpusHead"), 0},
		"not Opus":              {oggPage(7, 0, []byte("\x7fFLAC\x01\x00 and the rest")), 0},
		"not Ogg":               {[]byte("RIFF\x10\x00\x00\x00WAVEfmt and the rest of it"), 0},
		"empty":                 {nil, 0},
	} {
		path := filepath.Join(t.TempDir(), "voz.ogg")
		if err := os.WriteFile(path, c.data, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := oggOpusSeconds(path); got != c.want {
			t.Errorf("%s: got %d s, want %d", name, got, c.want)
		}
	}
	if got := oggOpusSeconds(filepath.Join(t.TempDir(), "nenhum.ogg")); got != 0 {
		t.Errorf("missing file: got %d s", got)
	}
}

func TestRefusesSeconds(t *testing.T) {
	for msg, want := range map[string]bool{
		`{"success":false,"data":null,"error":"unknown flag: --seconds"}`: true,
		`unsupported send kind "voice_metadata"`:                          true,
		`unknown flag: --ptt`:                                             false,
		`send timed out after 45s`:                                        false,
	} {
		if got := refusesSeconds(&wacli.Error{Message: msg}); got != want {
			t.Errorf("%s: got %v", msg, got)
		}
	}
	if refusesSeconds(nil) {
		t.Error("no error is not a refusal")
	}
	// It may have gone out, whatever its caption says.
	if refusesSeconds(fmt.Errorf("wacli send file --caption unknown flag: --seconds did not finish in time: %w", context.DeadlineExceeded)) {
		t.Error("a send cut by the time limit is not a refusal")
	}
}
