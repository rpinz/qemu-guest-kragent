package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHandleGuestGetDiskStats(t *testing.T) {
	prev := guestDiskStatsProvider
	t.Cleanup(func() { guestDiskStatsProvider = prev })

	guestDiskStatsProvider = func() ([]guestDiskStatsInfo, error) {
		return []guestDiskStatsInfo{{Name: "sda", Major: 8, Minor: 0}}, nil
	}

	result, err := handleGuestGetDiskStats(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestGetDiskStats: %v", err)
	}
	stats, ok := result.Response.([]guestDiskStatsInfo)
	if !ok {
		t.Fatalf("response type = %T, want []guestDiskStatsInfo", result.Response)
	}
	if len(stats) != 1 || stats[0].Name != "sda" {
		t.Fatalf("stats = %#v, want sda", stats)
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
	// Covers branch where discard stats are present but flush stats are not.
	got, err := parseDiskStatsLine("8 0 sda 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15")
	if err != nil {
		t.Fatalf("parseDiskStatsLine discard-only: %v", err)
	}
	if got.Stats.DiscardTicks == nil || got.Stats.FlushTicks != nil {
		t.Fatalf("discard-only branch stats = %#v", got.Stats)
	}
}

func TestGetGuestDiskStatsScannerError(t *testing.T) {
	prevPath := guestDiskStatsPath
	t.Cleanup(func() { guestDiskStatsPath = prevPath })

	path := filepath.Join(t.TempDir(), "diskstats")
	guestDiskStatsPath = path
	tooLong := make([]byte, 70*1024)
	for i := range tooLong {
		tooLong[i] = '1'
	}
	if err := os.WriteFile(path, tooLong, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := getGuestDiskStats(); err == nil {
		t.Fatal("expected scanner token-too-long error")
	}
}
