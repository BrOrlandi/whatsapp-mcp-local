package mcp

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
)

const (
	oggPageHeader = 27               // the fixed part of an Ogg page header
	oggMaxPage    = 27 + 255 + 65025 // the largest page there can be
	opusRate      = 48000            // an Ogg Opus position always counts at 48 kHz
)

// oggOpusSeconds is the length of an Ogg Opus audio in whole seconds, rounded
// up as wacli does, or 0 when the file does not say. wacli measures it with
// ffprobe, which most computers do not have, and without it the voice note
// goes out with no length and shows as 0:00. The file has it: the position of
// its last page, less the samples the decoder skips at the start (RFC 7845).
func oggOpusSeconds(path string) int64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0
	}

	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	at := bytes.Index(head, []byte("OpusHead"))
	if at < oggPageHeader || len(head) < at+12 || !bytes.HasPrefix(head, []byte("OggS")) {
		return 0
	}
	serial := head[14:18]
	preSkip := int64(binary.LittleEndian.Uint16(head[at+10:]))

	// The last page starts within one page's size of the end.
	tail := make([]byte, min(info.Size(), oggMaxPage))
	if _, err := f.ReadAt(tail, info.Size()-int64(len(tail))); err != nil && err != io.EOF {
		return 0
	}
	for end := len(tail); ; {
		i := bytes.LastIndex(tail[:end], []byte("OggS"))
		if i < 0 {
			return 0
		}
		end = i
		page := tail[i:]
		// "OggS" can also turn up inside the audio: a page has version 0 and
		// this stream's serial. Position -1 is a page where no packet ends.
		if len(page) < oggPageHeader || page[4] != 0 || !bytes.Equal(page[14:18], serial) {
			continue
		}
		position := int64(binary.LittleEndian.Uint64(page[6:]))
		if position == -1 {
			continue
		}
		samples := position - preSkip
		if samples <= 0 {
			return 0
		}
		return (samples-1)/opusRate + 1
	}
}
