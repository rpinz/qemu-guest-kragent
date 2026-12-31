package agent

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const linuxRebootCmdRestart = unix.LINUX_REBOOT_CMD_RESTART

// runGoldenTranscript feeds input to one agent session and returns everything
// the agent wrote. It is the only part of the golden test that depends on how
// the agent is wired internally.
func runGoldenTranscript(t *testing.T, input string, f goldenFakes) string {
	t.Helper()
	prevReader, prevMax := guestReadAgentReader, maxRequestBytes
	prevFreeze, prevThaw := fsfreezeFreezeFunc, fsfreezeThawFunc
	prevDelay, prevReboot := guestShutdownDelay, guestShutdownReboot
	t.Cleanup(func() {
		guestReadAgentReader, maxRequestBytes = prevReader, prevMax
		fsfreezeFreezeFunc, fsfreezeThawFunc = prevFreeze, prevThaw
		guestShutdownDelay, guestShutdownReboot = prevDelay, prevReboot
	})
	guestReadAgentReader = func(int) io.Reader { return strings.NewReader(input) }
	maxRequestBytes = f.maxRequestBytes
	fsfreezeFreezeFunc = func() (int, error) { return f.freezeCount, nil }
	fsfreezeThawFunc = func() (int, error) { return f.thawCount, nil }
	guestShutdownDelay = 0
	guestShutdownReboot = func(cmd int) error { f.reboots <- cmd; return nil }

	dev := filepath.Join(t.TempDir(), "device")
	if err := os.WriteFile(dev, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	state := &agentState{
		freezeStatus: guestFsfreezeStatusThawed,
		execs:        newExecRegistry(),
		files:        newFileRegistry(),
	}
	t.Cleanup(state.files.closeAll)
	if err := runAgentSession(dev, state); !errors.Is(err, io.EOF) {
		t.Fatalf("session ended with %v, want EOF", err)
	}
	out, err := os.ReadFile(dev)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
