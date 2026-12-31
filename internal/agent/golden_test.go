package agent

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var updateGolden = flag.Bool("update-golden", false, "rewrite testdata/golden_protocol.txt")

// goldenCommands lists every registered command, in the order the transcript
// sends malformed arguments to them.
var goldenCommands = []string{
	"guest-exec", "guest-exec-status",
	"guest-file-close", "guest-file-flush", "guest-file-open", "guest-file-read",
	"guest-file-seek", "guest-file-write",
	"guest-fsfreeze-freeze", "guest-fsfreeze-freeze-list", "guest-fsfreeze-status",
	"guest-fsfreeze-thaw", "guest-fstrim",
	"guest-get-cpustats", "guest-get-disks", "guest-get-diskstats", "guest-get-fsinfo",
	"guest-get-host-name", "guest-get-load", "guest-get-osinfo", "guest-get-time",
	"guest-get-timezone", "guest-get-users", "guest-info",
	"guest-network-get-interfaces", "guest-network-get-route",
	"guest-ping", "guest-set-time", "guest-shutdown",
	"guest-suspend-disk", "guest-suspend-hybrid", "guest-suspend-ram",
	"guest-sync", "guest-sync-delimited",
}

// goldenTranscript is fixed QGA traffic covering framing, resync, error
// classes, argument validation for every command, file I/O, frozen-state
// gating, and commands that send no success response. {{DIR}} is replaced
// with a per-test temporary directory.
func goldenTranscript() string {
	var b strings.Builder
	line := func(s string) { b.WriteString(s + "\n") }

	// A stale partial request, then a parser reset.
	b.WriteString(`{"execute":"guest-sync","arguments":{"id":98,"ignored":"stale` + "\xff")
	line(`{"execute":"guest-sync-delimited","arguments":{"id":7},"id":"delimited"}`)
	line(`{"execute":"guest-sync","arguments":{"id":1},"id":1}`)
	line(`{"execute":"guest-ping"}`)
	line(`{"execute":"guest-ping","id":"ping"}`)
	line(`{"execute":"guest-info","id":"info"}`)
	line(`{"execute":"guest-get-devices","id":"not-found"}`)

	// Malformed and invalid requests, each followed by a ping to show recovery.
	line(`{"execute":"guest-ping",bad}`)
	line(`{"execute":"guest-ping","id":"after-malformed"}`)
	line(`[1]`)
	line(`{"arguments":{},"id":"no-execute"}`)
	line(`{"execute":"guest-ping","extra":1,"id":"extra-member"}`)
	line(`{"execute":"guest-ping","arguments":[],"id":"array-args"}`)
	b.WriteString(`{"execute":"guest-pi` + "\xff")
	line(`{"execute":"guest-ping","id":"after-reset"}`)
	line(`{"execute":"guest-ping","id":"` + strings.Repeat("x", 600) + `"}`)
	line(`{"execute":"guest-ping","id":"after-oversized"}`)

	for _, name := range goldenCommands {
		line(`{"execute":"` + name + `","arguments":{"zz-unexpected":1},"id":"args:` + name + `"}`)
	}

	// File handles: aGVsbG8= is "hello".
	line(`{"execute":"guest-file-open","arguments":{"path":"{{DIR}}/f","mode":"w+"},"id":"open"}`)
	line(`{"execute":"guest-file-write","arguments":{"handle":1,"buf-b64":"aGVsbG8="},"id":"write"}`)
	line(`{"execute":"guest-file-seek","arguments":{"handle":1,"offset":0,"whence":"set"},"id":"seek"}`)
	line(`{"execute":"guest-file-read","arguments":{"handle":1,"count":16},"id":"read"}`)
	line(`{"execute":"guest-file-flush","arguments":{"handle":1},"id":"flush"}`)
	line(`{"execute":"guest-file-close","arguments":{"handle":1},"id":"close"}`)
	line(`{"execute":"guest-file-read","arguments":{"handle":1},"id":"read-closed"}`)
	line(`{"execute":"guest-file-open","arguments":{"path":"{{DIR}}/missing/f"},"id":"open-missing"}`)

	// Frozen-state gating (freeze and thaw are faked).
	line(`{"execute":"guest-fsfreeze-freeze","id":"freeze"}`)
	line(`{"execute":"guest-fsfreeze-status","id":"status-frozen"}`)
	line(`{"execute":"guest-ping","id":"ping-frozen"}`)
	line(`{"execute":"guest-get-time","id":"time-frozen"}`)
	line(`{"execute":"guest-file-open","arguments":{"path":"{{DIR}}/g"},"id":"open-frozen"}`)
	line(`{"execute":"guest-info","id":"info-frozen"}`)
	line(`{"execute":"guest-fsfreeze-thaw","id":"thaw"}`)
	line(`{"execute":"guest-fsfreeze-status","id":"status-thawed"}`)

	// No success response (reboot is faked); the ping shows the session continues.
	line(`{"execute":"guest-shutdown","arguments":{"mode":"reboot"},"id":"shutdown"}`)
	line(`{"execute":"guest-shutdown","arguments":{"mode":"bogus"},"id":"shutdown-bad"}`)
	line(`{"execute":"guest-ping","id":"after-shutdown"}`)
	return b.String()
}

// goldenFakes are the side effects the transcript must not perform for real.
type goldenFakes struct {
	freezeCount int
	thawCount   int
	reboots     chan int
	// maxRequestBytes bounds each request, so the transcript can exercise the
	// oversized-request path cheaply.
	maxRequestBytes int64
}

func TestGoldenProtocolTranscript(t *testing.T) {
	dir := t.TempDir()
	fakes := goldenFakes{freezeCount: 2, thawCount: 2, reboots: make(chan int, 4), maxRequestBytes: 512}
	input := strings.ReplaceAll(goldenTranscript(), "{{DIR}}", dir)
	got := strings.ReplaceAll(runGoldenTranscript(t, input, fakes), dir, "{{DIR}}")

	path := filepath.Join("testdata", "golden_protocol.txt")
	if *updateGolden {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		gotLines, wantLines := strings.Split(got, "\r\n"), strings.Split(string(want), "\r\n")
		for i := range max(len(gotLines), len(wantLines)) {
			var g, w string
			if i < len(gotLines) {
				g = gotLines[i]
			}
			if i < len(wantLines) {
				w = wantLines[i]
			}
			if g != w {
				t.Fatalf("reply %d differs:\n got: %q\nwant: %q", i, g, w)
			}
		}
		t.Fatal("transcript differs")
	}

	select {
	case cmd := <-fakes.reboots:
		if cmd != linuxRebootCmdRestart {
			t.Fatalf("reboot cmd = %#x, want restart", cmd)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("guest-shutdown did not reboot")
	}
	if len(fakes.reboots) != 0 {
		t.Fatal("invalid guest-shutdown mode rebooted")
	}

	// Every reply must be a single JSON value, optionally after one 0xFF.
	for i, l := range strings.Split(strings.TrimSuffix(got, "\r\n"), "\r\n") {
		if !json.Valid([]byte(strings.TrimPrefix(l, "\xff"))) {
			t.Fatalf("reply %d is not JSON: %q", i, l)
		}
	}
}
