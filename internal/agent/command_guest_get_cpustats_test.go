package agent

import "testing"

func TestHandleGuestGetCPUStats(t *testing.T) {
	prev := guestCPUStatsProvider
	t.Cleanup(func() { guestCPUStatsProvider = prev })

	guestCPUStatsProvider = func() ([]guestCPUStats, error) {
		return []guestCPUStats{{Type: "linux", CPU: 0, User: 1, Nice: 2, System: 3, Idle: 4}}, nil
	}

	result, err := handleGuestGetCPUStats(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestGetCPUStats: %v", err)
	}
	stats, ok := result.Response.([]guestCPUStats)
	if !ok {
		t.Fatalf("response type = %T, want []guestCPUStats", result.Response)
	}
	if len(stats) != 1 || stats[0].CPU != 0 {
		t.Fatalf("stats = %#v, want cpu0", stats)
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
