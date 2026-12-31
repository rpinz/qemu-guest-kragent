package commands

import (
	"strings"
	"testing"
)

func TestHandleGuestGetCPUStats(t *testing.T) {
	t.Parallel()

	var env Env
	s := newTestService(t, func(e *Env) { env = *e })
	if _, err := dispatch(s, "guest-get-cpustats", ""); err == nil {
		t.Fatal("expected missing /proc/stat error")
	}

	writeTestFile(t, env.Paths.ProcStat, "cpu 1 2 3 4\ncpu0 10 11 12 13 14\nintr 5\n")
	result, err := dispatch(s, "guest-get-cpustats", "")
	if err != nil {
		t.Fatalf("guest-get-cpustats: %v", err)
	}
	stats, ok := result.Response.([]guestCPUStats)
	if !ok {
		t.Fatalf("response type = %T, want []guestCPUStats", result.Response)
	}
	if len(stats) != 1 || stats[0].CPU != 0 {
		t.Fatalf("stats = %#v, want cpu0 only", stats)
	}

	writeTestFile(t, env.Paths.ProcStat, "cpu0 10 11 12 13 14\ncpu1 x 1 2 3 4\n")
	if _, err := dispatch(s, "guest-get-cpustats", ""); err == nil {
		t.Fatal("expected parse error for malformed cpu line")
	}

	writeTestFile(t, env.Paths.ProcStat, "cpu0 "+strings.Repeat("1", 70*1024)+"\n")
	if _, err := dispatch(s, "guest-get-cpustats", ""); err == nil {
		t.Fatal("expected scanner token-too-long error")
	}
}

func TestParseCPUStatLine(t *testing.T) {
	t.Parallel()

	got, ok, err := parseCPUStatLine("cpu2 10 11 12 13 14 15 16 17 18 19", 100)
	if err != nil {
		t.Fatalf("parseCPUStatLine: %v", err)
	}
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if got.CPU != 2 || got.User != 100 || got.Idle != 130 {
		t.Fatalf("parsed stats = %#v", got)
	}
	if got.GuestNice == nil || *got.GuestNice != 190 {
		t.Fatalf("guestnice = %#v, want 19", got.GuestNice)
	}
}

func TestParseCPUStatLineSkipCases(t *testing.T) {
	t.Parallel()

	if _, ok, err := parseCPUStatLine("cpu 1 2 3 4", 100); err != nil || ok {
		t.Fatalf("aggregate cpu should be skipped: ok=%v err=%v", ok, err)
	}
	if _, ok, err := parseCPUStatLine("cpuX 1 2 3 4", 100); err != nil || ok {
		t.Fatalf("invalid cpu index should be skipped: ok=%v err=%v", ok, err)
	}
}
