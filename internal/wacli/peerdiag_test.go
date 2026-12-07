package wacli

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/diag"
)

// The test build runs every wacli without the requests to the phone, and
// only sync with whatsmeow's own lines at INFO.
func TestTestBuildEnvTurnsOffPhoneRequests(t *testing.T) {
	c := &CLI{StoreDir: t.TempDir()}
	env, sync := c.env(), c.syncEnv()
	for _, want := range []string{"WACLI_REREQUEST_FROM_PHONE=0", "WACLI_APPSTATE_RECOVERY_FROM_PHONE=0"} {
		if !slices.Contains(env, want) || !slices.Contains(sync, want) {
			t.Errorf("%s missing", want)
		}
	}
	if slices.Contains(env, "WACLI_WHATSMEOW_LOG_LEVEL=INFO") || !slices.Contains(sync, "WACLI_WHATSMEOW_LOG_LEVEL=INFO") {
		t.Error("INFO must be for sync only")
	}
}

// What wacli says about its exchanges with the phone reaches the support log
// line by line, with the time, anonymised, and with ids that still match.
func TestPeerDiagnosticsReachTheSupportLog(t *testing.T) {
	dir := t.TempDir()
	l, err := diag.Open(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	s := NewSupervisor(&CLI{StoreDir: dir}, nil)
	s.SetDiag(l)
	start := time.Now().Add(-time.Minute)
	in := strings.Join([]string{
		`{"event":"peer_message_sent","data":{"id":"3EB0A1B2C3D4E5F60718","type":"PEER_DATA_OPERATION_REQUEST_MESSAGE","peer_request_type":"COMPANION_SYNCD_SNAPSHOT_FATAL_RECOVERY","caller":"RequestAppStateRecovery/regular_low","source":"wacli"},"ts":1}`,
		`{"event":"peer_protocol_message_received","data":{"id":"A5B6C7D8E9F00112233445","sender_device":0,"type":"PEER_DATA_OPERATION_REQUEST_RESPONSE_MESSAGE","stanza_id":"3EB0A1B2C3D4E5F60718"},"ts":2}`,
		`{"event":"warning","data":{"code":"app_state_recovery_skipped","name":"regular_low","collection":"regular_low","reason":"background"},"ts":3}`,
		`{"event":"history_sync","data":{"conversations":3,"sync_type":"ON_DEMAND","chunk_order":1},"ts":4}`,
		`{"event":"history_sync","data":{"conversations":5,"sync_type":"RECENT","chunk_order":2},"ts":5}`,
		`{"event":"protocol_receipt_sent","data":{"receipt_type":"hist_sync","id":"A5B6C7D8E9F00112233446"},"ts":6}`,
		`02:10:11.123 [Client INFO] Sending key request for app state keys [00ab]`,
		`02:10:12.000 [Client INFO] Got prekey count from server: <iq from="5511987654321@s.whatsapp.net"/>`,
	}, "\n") + "\n"
	s.readEvents(strings.NewReader(in))
	var out bytes.Buffer
	if _, err := l.WriteSince(&out, start); err != nil {
		t.Fatal(err)
	}
	log := out.String()
	for _, want := range []string{
		"wacli peer_message_sent ", "caller=RequestAppStateRecovery/regular_low", "peer_request_type=COMPANION_SYNCD_SNAPSHOT_FATAL_RECOVERY",
		"wacli peer_protocol_message_received ", "collection=regular_low", "reason=background",
		"sync_type=ON_DEMAND", "sync_type=RECENT", "receipt_type=hist_sync",
		"[Client INFO] Sending key request for app state keys [00ab]",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("%q missing from the log:\n%s", want, log)
		}
	}
	for _, leak := range []string{"3EB0A1B2C3D4E5F60718", "A5B6C7D8E9F00112233445", "5511987654321"} {
		if strings.Contains(log, leak) {
			t.Errorf("%q leaked into the log:\n%s", leak, log)
		}
	}
	// The request's id and the answer's stanza id get the same code.
	sent := regexp.MustCompile(`peer_message_sent .*\bid=(\S+)`).FindStringSubmatch(log)
	answer := regexp.MustCompile(`peer_protocol_message_received .*\bstanza_id=(\S+)`).FindStringSubmatch(log)
	if sent == nil || answer == nil || sent[1] != answer[1] {
		t.Errorf("request and answer ids do not match: %v %v\n%s", sent, answer, log)
	}
	// Each history sync batch is its own line, with the time.
	if n := strings.Count(log, "wacli history_sync "); n != 2 {
		t.Errorf("history_sync lines = %d, want 2:\n%s", n, log)
	}
	if !regexp.MustCompile(`(?m)^\d{4}-\d{2}-\d{2}.\d{2}:\d{2}:\d{2}.*wacli peer_message_sent`).MatchString(log) {
		t.Errorf("no timestamp on the lines:\n%s", log)
	}
}
