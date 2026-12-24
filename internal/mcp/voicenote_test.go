package mcp

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func oggPage(serial uint32, position int64, body []byte) []byte {
	p := append([]byte("OggS"), 0, 0)
	p = binary.LittleEndian.AppendUint64(p, uint64(position))
	p = binary.LittleEndian.AppendUint32(p, serial)
	p = append(p, make([]byte, 8)...) // sequence and checksum
	p = append(p, 1, byte(len(body)))
	return append(p, body...)
}

func TestOggOpusSeconds(t *testing.T) {
	const preSkip = 312
	opusHead := append([]byte("OpusHead\x01\x01"), 0x38, 0x01, 0x80, 0xbb, 0, 0, 0, 0, 0)
	start := oggPage(7, 0, opusHead)
	file := func(pages ...[]byte) []byte { return append(bytes.Clone(start), bytes.Join(pages, nil)...) }
	audio := []byte("audio")

	for name, c := range map[string]struct {
		data []byte
		want int64
	}{
		"rounded up":            {file(oggPage(7, 48000, audio), oggPage(7, 872676, audio)), 19},
		"exact, less pre-skip":  {file(oggPage(7, 2*48000+preSkip, audio)), 2},
		"shorter than a second": {file(oggPage(7, 4800, audio)), 1},
		"no packet ends last":   {file(oggPage(7, 3*48000+preSkip, audio), oggPage(7, -1, audio)), 3},
		"another stream last":   {file(oggPage(7, 3*48000+preSkip, audio), oggPage(8, 9*48000, audio)), 3},
		"OggS inside the audio": {file(oggPage(7, 3*48000+preSkip, []byte("xxOggSxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"))), 3},
		"long file":             {file(bytes.Repeat(oggPage(7, 48000, make([]byte, 250)), 1000), oggPage(7, 60*48000+preSkip, audio)), 60},
		"no audio":              {start, 0},
		"cut header":            {[]byte("OggS\x00\x02\x00\x00OpusHead"), 0},
		"not Ogg":               {[]byte("RIFF\x10\x00\x00\x00WAVEfmt "), 0},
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
