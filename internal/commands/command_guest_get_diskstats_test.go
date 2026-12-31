package commands

import (
	"strings"
	"testing"
)

func TestHandleGuestGetDiskStats(t *testing.T) {
	t.Parallel()

	var path string
	s := newTestService(t, func(env *Env) { path = env.Paths.ProcDiskstats })
	if _, err := dispatch(s, "guest-get-diskstats", ""); err == nil {
		t.Fatal("expected missing /proc/diskstats error")
	}

	writeTestFile(t, path, "8 0 sda 1 2 3 4 5 6 7 8 9 10 11 12\n")
	result, err := dispatch(s, "guest-get-diskstats", "")
	if err != nil {
		t.Fatalf("guest-get-diskstats: %v", err)
	}
	stats, ok := result.Response.([]guestDiskStatsInfo)
	if !ok {
		t.Fatalf("response type = %T, want []guestDiskStatsInfo", result.Response)
	}
	if len(stats) != 1 || stats[0].Name != "sda" || stats[0].Major != 8 {
		t.Fatalf("stats = %#v, want sda", stats)
	}

	writeTestFile(t, path, "broken line\n")
	if _, err := dispatch(s, "guest-get-diskstats", ""); err == nil {
		t.Fatal("expected parse error")
	}
	writeTestFile(t, path, strings.Repeat("1", 70*1024))
	if _, err := dispatch(s, "guest-get-diskstats", ""); err == nil {
		t.Fatal("expected scanner token-too-long error")
	}
}

func TestParseDiskStatsLine(t *testing.T) {
	t.Parallel()

	line := "8 0 sda 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17"
	got, err := parseDiskStatsLine(line)
	if err != nil {
		t.Fatalf("parseDiskStatsLine: %v", err)
	}
	if got.Name != "sda" || got.Major != 8 || got.Minor != 0 {
		t.Fatalf("diskstats header = %#v", got)
	}
	if got.Stats.ReadSectors == nil || *got.Stats.ReadSectors != 3 {
		t.Fatalf("read-sectors = %#v, want 3", got.Stats.ReadSectors)
	}
	if got.Stats.FlushTicks == nil || *got.Stats.FlushTicks != 17 {
		t.Fatalf("flush-ticks = %#v, want 17", got.Stats.FlushTicks)
	}
}

func TestParseDiskStatsLineErrorBranches(t *testing.T) {
	t.Parallel()

	if _, err := parseDiskStatsLine("x 0 sda 1 2 3 4 5 6 7 8 9 10 11 12 13 14"); err == nil {
		t.Fatal("expected major parse error")
	}
	if _, err := parseDiskStatsLine("8 x sda 1 2 3 4 5 6 7 8 9 10 11 12 13 14"); err == nil {
		t.Fatal("expected minor parse error")
	}
	if _, err := parseDiskStatsLine("8 0 sda 1 2 nope 4 5 6 7 8 9 10 11 12 13 14"); err == nil {
		t.Fatal("expected value parse error")
	}
	// Discard stats present, flush stats absent.
	got, err := parseDiskStatsLine("8 0 sda 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15")
	if err != nil {
		t.Fatalf("parseDiskStatsLine discard-only: %v", err)
	}
	if got.Stats.DiscardTicks == nil || got.Stats.FlushTicks != nil {
		t.Fatalf("discard-only branch stats = %#v", got.Stats)
	}
}
