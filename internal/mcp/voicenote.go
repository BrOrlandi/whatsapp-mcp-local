package mcp

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"strings"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/wacli"
)

// opusRate is what an Ogg Opus position counts in, whatever the audio's own rate.
const opusRate = 48000

// oggOpusSeconds is the length of an Ogg Opus audio in whole seconds, rounded
// up as wacli does, or 0 when the file does not say. wacli measures it with
// ffprobe, which most computers do not have, and without it the voice note
// goes out with no length and shows as 0:00. The file has it: the position its
// last page ends at, less where the first one starts (not zero in a recording
// cut from a longer one) and the samples the decoder skips (RFC 7845, 4).
func oggOpusSeconds(path string) int64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<16)

	var (
		header                 [27]byte
		serial                 []byte
		preSkip, start, end    int64
		packets                int   // begun so far; the first two are headers
		samples, inPacket      int64 // of the audio before the first position
		continued, haveStarted bool
	)
	// Page by page from the start, by the sizes each one declares: the bytes
	// "OggS" can also turn up inside the audio. A page cut short is the end.
	for {
		if _, err := io.ReadFull(r, header[:]); err != nil {
			break
		}
		if !bytes.HasPrefix(header[:], []byte("OggS")) || header[4] != 0 {
			return 0
		}
		table := make([]byte, header[26])
		if _, err := io.ReadFull(r, table); err != nil {
			break
		}
		size := 0
		for _, n := range table {
			size += int(n)
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(r, body); err != nil {
			break
		}

		if serial == nil {
			if !bytes.HasPrefix(body, []byte("OpusHead")) || len(body) < 12 {
				return 0
			}
			serial = bytes.Clone(header[14:18])
			preSkip = int64(binary.LittleEndian.Uint16(body[10:]))
		} else if !bytes.Equal(header[14:18], serial) {
			if haveStarted && header[5]&2 != 0 {
				return 0 // another audio joined to this one: its length is not here
			}
			continue
		}
		position := int64(binary.LittleEndian.Uint64(header[6:]))
		if haveStarted {
			if position != -1 { // -1 is a page where no packet ends
				end = position
			}
			continue
		}

		// Until the first position, count the samples that lead to it.
		at := 0
		for _, n := range table {
			if !continued {
				packets++
				inPacket = opusSamples(body[at : at+int(n)])
			}
			at += int(n)
			continued = n == 255
			if !continued && packets > 2 {
				samples += inPacket
			}
		}
		if packets > 2 && position != -1 {
			start, end, haveStarted = max(0, position-samples), position, true
		}
	}

	length := end - start - preSkip
	if !haveStarted || length <= 0 {
		return 0
	}
	seconds := (length-1)/opusRate + 1
	if seconds > math.MaxUint32 { // more than wacli takes
		return 0
	}
	return seconds
}

// opusSamples is how long an Opus packet plays, from its first bytes (RFC 6716, 3.1).
func opusSamples(packet []byte) int64 {
	if len(packet) == 0 {
		return 0
	}
	var frame int64
	switch config := packet[0] >> 3; {
	case config < 12:
		frame = [...]int64{480, 960, 1920, 2880}[config&3]
	case config < 16:
		frame = [...]int64{480, 960}[config&1]
	default:
		frame = [...]int64{120, 240, 480, 960}[config&3]
	}
	switch packet[0] & 3 {
	case 0:
		return frame
	case 1, 2:
		return 2 * frame
	}
	if len(packet) < 2 {
		return 0
	}
	return frame * int64(packet[1]&63)
}

// refusesSeconds reports whether a send failed only because the wacli it
// reached is older than 0.28 and takes no length: the program itself, which an
// installation by the command line may have kept, or a sync left running
// from before an update. Both refuse before anything is sent. Only wacli's own
// words count: a send cut by the time limit may have gone out, and its error
// repeats the arguments, whose caption could say the same.
func refusesSeconds(err error) bool {
	var e *wacli.Error
	if !errors.As(err, &e) {
		return false
	}
	return strings.Contains(e.Message, "unknown flag: --seconds") ||
		strings.Contains(e.Message, "unsupported send kind") && strings.Contains(e.Message, "voice_metadata")
}
