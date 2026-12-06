package mcp

import (
	"context"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/localasr"
)

func (s *Server) status(ctx context.Context, _ arguments) map[string]any {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	report := map[string]any{"gateway": map[string]any{"version": Version, "endpoint": s.baseFor(ctx) + "/mcp"}}
	// The number this connection is, with the label the person gave it.
	report["account"] = s.Account(ctx)

	var problems []string
	sync := s.supervisor.Status()
	report["sync"] = sync

	var doctor map[string]any
	if err := s.cli.Decode(ctx, &doctor, "--read-only", "doctor"); err != nil {
		problems = append(problems, "wacli doctor failed: "+err.Error())
	} else {
		report["wacli"] = doctor
		if auth, _ := doctor["authenticated"].(bool); !auth {
			problems = append(problems, "WhatsApp is not paired on this machine: run `wacli auth` in a terminal and scan the QR code from Linked devices on the phone")
		}
	}

	switch sync.State {
	case "logged_out":
		problems = append(problems, "WhatsApp logged this device out; pair again with `wacli auth logout` then `wacli auth`")
	case "exited", "error":
		problems = append(problems, "sync is not running: "+sync.LastError)
	case "paused":
		report["note"] = "sync is paused while an operation that needs the store runs (" + sync.PausedFor + "); it restarts on its own"
	}

	// On an account that receives few messages, a silent day or window is
	// nobody writing, not a stopped sync.
	activity, actErr := s.index.Activity(ctx, time.Now())
	quiet := actErr == nil && QuietAccount(activity)
	if coverage, err := s.index.Coverage(ctx); err == nil {
		report["index"] = coverage
		newest := coverage.Newest
		if r := activity.NewestReceipt; r != nil && (newest == nil || r.After(*newest)) {
			newest = r
		}
		if newest != nil && time.Since(*newest) > 24*time.Hour && sync.State == "connected" && !quiet {
			problems = append(problems, "no message arrived in over a day although sync is connected")
		}
	}
	if gaps, err := s.index.Gaps(ctx, gapThreshold, 30*24*time.Hour, 10); err == nil && len(gaps) > 0 {
		report["unknown_windows"] = gaps
		report["unknown_windows_note"] = "windows of the last 30 days in which no conversation received anything, the shape a stopped sync (a closed laptop) leaves; sync_history cannot fill a window that has no later message in the same chat"
		if quiet {
			report["unknown_windows_note"] = "windows of the last 30 days in which no conversation received anything; this account receives few messages, so most are likely just quiet; sync_history cannot fill a window that has no later message in the same chat"
		}
	}

	if job := s.historyStatus(); job != nil {
		report["history_request"] = job
	}
	transcription := map[string]any{"mode": "on request only: transcribe_audio"}
	if s.asr != nil {
		transcription["local"] = localTranscription(s.asr.Status())
		// mode: local, remote or openai. backend: where voice notes go:
		// remote or openai (with "+local" when this computer stands in
		// when they fail), local or none.
		settings := s.asr.Settings()
		transcription["mode"] = settings.Mode
		transcription["backend"] = s.asr.Backend()
		// context: what of the conversation goes with a voice note to the
		// transcription (none, names or messages), set in Configurações ›
		// Transcrição de áudio › Contexto da conversa.
		level := settings.ContextLevel()
		transcription["context"] = level
		transcription["context_sent"] = contextSent(level)
		if rs := s.asr.RemoteStatus(ctx, false); rs.Configured {
			transcription["remote"] = rs
		}
	}
	if n := s.transcribing.running(); n > 0 {
		transcription["in_progress"] = n
	}
	if total, corrected, err := s.state.TranscriptCount(ctx); err == nil {
		transcription["transcripts"] = total
		transcription["corrected_from_context"] = corrected
	}
	report["transcription"] = transcription
	// Webhooks are how a script hears about messages as they arrive; saying
	// they exist here lets an assistant offer them when the user asks to be
	// told about new messages.
	webhooks := map[string]any{"setup": "in the app, Configurações › Webhooks: " + s.baseFor(ctx) + "/configuracoes#webhooks",
		"documentation": s.baseFor(ctx) + "/webhooks/documentacao",
		"what":          "the app posts every new message, reaction or read receipt to a script of the user's, so it can act as messages arrive, and an online event when WhatsApp is back on this computer (the app started, the computer woke, the internet returned), so a script can run a task that reads the chats then; these tools only answer when asked"}
	if hooks, err := s.state.Webhooks(ctx); err == nil {
		enabled := 0
		for _, h := range hooks {
			if h.Enabled {
				enabled++
			}
		}
		webhooks["configured"], webhooks["enabled"] = len(hooks), enabled
	}
	report["webhooks"] = webhooks
	if problems == nil {
		problems = []string{}
	}
	report["problems"] = problems
	return textResult(report, false)
}

// localTranscription is whatsapp_status's view of this computer's engine.
// unavailable says it is installed but cannot run here; installing again
// fetches it anew.
func localTranscription(st localasr.Status) map[string]any {
	out := map[string]any{"ready": st.Ready, "supported": st.Supported, "missing": st.Missing, "accel": st.Accel, "engine": "whisper.cpp large-v3-turbo"}
	if st.Unavailable != "" {
		out["unavailable"] = st.Unavailable
		out["note"] = "local transcription is not available on this computer: the engine installed here does not start. Installing it again (Configurações › Transcrição de áudio › Instalar a transcrição local, or `whatsapp-mcp transcription install`) downloads it anew. Meanwhile voice notes can go to an OpenAI-compatible server or to OpenAI (Trocar onde transcrever), or download_media gives a voice note as a file to transcribe with your own tools."
	}
	return out
}
