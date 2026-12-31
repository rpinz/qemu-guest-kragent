package agent

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestRunGuestFstrimMountProviderError(t *testing.T) {
	prevMounts := guestFstrimMountsProvider
	t.Cleanup(func() { guestFstrimMountsProvider = prevMounts })

	guestFstrimMountsProvider = func() ([]mountEntry, error) {
		return nil, errors.New("boom")
	}
	if _, err := runGuestFstrim(0); err == nil {
		t.Fatal("expected runGuestFstrim error")
	}
}

func TestRunGuestFstrimCollectsPerMountResults(t *testing.T) {
	prevMounts := guestFstrimMountsProvider
	prevOnMount := guestFstrimOnMount
	t.Cleanup(func() {
		guestFstrimMountsProvider = prevMounts
		guestFstrimOnMount = prevOnMount
	})

	guestFstrimMountsProvider = func() ([]mountEntry, error) {
		return []mountEntry{{fsFile: "/ok"}, {fsFile: "/bad"}}, nil
	}
	guestFstrimOnMount = func(path string, minimum int64) (int64, int64, error) {
		if path == "/ok" {
			if minimum != 4096 {
				return 0, 0, fmt.Errorf("unexpected minimum %d", minimum)
			}
			return 123, 8192, nil
		}
		return 0, 0, errors.New("trim failed")
	}

	resp, err := runGuestFstrim(4096)
	if err != nil {
		t.Fatalf("runGuestFstrim: %v", err)
	}
	if len(resp.Paths) != 2 {
		t.Fatalf("paths = %d, want 2", len(resp.Paths))
	}
	if resp.Paths[0].Trimmed == nil || *resp.Paths[0].Trimmed != 123 {
		t.Fatalf("trimmed = %#v, want 123", resp.Paths[0].Trimmed)
	}
	if resp.Paths[0].Minimum == nil || *resp.Paths[0].Minimum != 8192 {
		t.Fatalf("minimum = %#v, want effective minimum of 8192", resp.Paths[0].Minimum)
	}
	if resp.Paths[1].Error == "" || resp.Paths[1].Minimum != nil {
		t.Fatalf("failed trim = %#v, want error without effective minimum", resp.Paths[1])
	}
}

func TestRunFstrimOnMountSyscallPaths(t *testing.T) {
	prevOpen := guestFstrimOpen
	prevIoctl := guestFstrimIoctl
	t.Cleanup(func() {
		guestFstrimOpen = prevOpen
		guestFstrimIoctl = prevIoctl
	})

	tmp := filepath.Join(t.TempDir(), "mnt")
	if err := os.WriteFile(tmp, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	guestFstrimOpen = os.Open
	guestFstrimIoctl = func(_ uintptr, r *fstrimRange) syscall.Errno {
		r.Len = 8192
		r.Minlen = 4096
		return 0
	}
	trimmed, minimum, err := runFstrimOnMount(tmp, 512)
	if err != nil {
		t.Fatalf("runFstrimOnMount success path: %v", err)
	}
	if trimmed != 8192 || minimum != 4096 {
		t.Fatalf("trimmed, minimum = %d, %d; want 8192, 4096", trimmed, minimum)
	}

	guestFstrimIoctl = func(_ uintptr, r *fstrimRange) syscall.Errno {
		r.Len = ^uint64(0)
		return 0
	}
	if trimmed, _, err := runFstrimOnMount(tmp, 0); err != nil || trimmed != math.MaxInt64 {
		t.Fatalf("trimmed = %d, %v; want MaxInt64 clamp", trimmed, err)
	}

	if _, _, err := runFstrimOnMount(tmp, -1); err == nil {
		t.Fatal("expected negative minimum error")
	}

	guestFstrimIoctl = func(uintptr, *fstrimRange) syscall.Errno {
		return syscall.EPERM
	}
	if _, _, err := runFstrimOnMount(tmp, 0); err == nil {
		t.Fatal("expected syscall error")
	}
}

func TestGetGuestCPUStatsFromCustomProcFile(t *testing.T) {
	prevPath := guestCPUStatsPath
	t.Cleanup(func() { guestCPUStatsPath = prevPath })

	path := filepath.Join(t.TempDir(), "stat")
	if err := os.WriteFile(path, []byte("cpu 1 2 3 4\ncpu0 10 11 12 13 14 15 16 17 18 19\ncpu1 x 1 2 3 4\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	guestCPUStatsPath = path

	_, err := getGuestCPUStats()
	if err == nil {
		t.Fatal("expected parse error for malformed cpu line")
	}

	if err := os.WriteFile(path, []byte("cpu 1 2 3 4\ncpu0 10 11 12 13 14\n"), 0o644); err != nil {
		t.Fatalf("WriteFile second: %v", err)
	}
	stats, err := getGuestCPUStats()
	if err != nil {
		t.Fatalf("getGuestCPUStats: %v", err)
	}
	if len(stats) != 1 || stats[0].CPU != 0 {
		t.Fatalf("stats = %#v, want cpu0 only", stats)
	}
}

func TestGetGuestDiskStatsFromCustomProcFile(t *testing.T) {
	prevPath := guestDiskStatsPath
	t.Cleanup(func() { guestDiskStatsPath = prevPath })

	path := filepath.Join(t.TempDir(), "diskstats")
	if err := os.WriteFile(path, []byte("8 0 sda 1 2 3 4 5 6 7 8 9 10 11 12\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	guestDiskStatsPath = path

	stats, err := getGuestDiskStats()
	if err != nil {
		t.Fatalf("getGuestDiskStats: %v", err)
	}
	if len(stats) != 1 || stats[0].Name != "sda" {
		t.Fatalf("stats = %#v", stats)
	}

	if err := os.WriteFile(path, []byte("broken line\n"), 0o644); err != nil {
		t.Fatalf("WriteFile broken: %v", err)
	}
	if _, err := getGuestDiskStats(); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestGetGuestDisksAndBlockDeviceSizeBytes(t *testing.T) {
	prevSysBlock := guestSysBlockPath
	prevReadDir := guestReadDir
	prevReadFile := guestReadFile
	t.Cleanup(func() {
		guestSysBlockPath = prevSysBlock
		guestReadDir = prevReadDir
		guestReadFile = prevReadFile
	})

	sysBlock := t.TempDir()
	for _, name := range []string{"sdb", "sda", "sr0"} {
		dir := filepath.Join(sysBlock, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("MkdirAll(%q): %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(sysBlock, "sda", "size"), []byte("8\n"), 0o644); err != nil {
		t.Fatalf("WriteFile sda: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sysBlock, "sdb", "size"), []byte("0\n"), 0o644); err != nil {
		t.Fatalf("WriteFile sdb: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sysBlock, "sr0", "size"), []byte("not-a-number\n"), 0o644); err != nil {
		t.Fatalf("WriteFile sr0: %v", err)
	}
	partition := filepath.Join(sysBlock, "sda", "sda1")
	if err := os.Mkdir(partition, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(partition, "partition"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	guestSysBlockPath = sysBlock
	guestReadDir = os.ReadDir
	guestReadFile = os.ReadFile

	disks, err := getGuestDisks()
	if err != nil {
		t.Fatalf("getGuestDisks: %v", err)
	}
	if len(disks) != 2 || disks[0].Name != "/dev/sda" || disks[0].Partition ||
		disks[1].Name != "/dev/sda1" || !disks[1].Partition ||
		len(disks[1].Dependencies) != 1 || disks[1].Dependencies[0] != "/dev/sda" {
		t.Fatalf("disks = %#v, want /dev/sda and its partition /dev/sda1", disks)
	}

	if got, err := blockDeviceSizeBytes("sda"); err != nil || got != 4096 {
		t.Fatalf("blockDeviceSizeBytes(sda) = (%d, %v), want (4096, nil)", got, err)
	}
	if _, err := blockDeviceSizeBytes("sr0"); err == nil {
		t.Fatal("expected parse error for sr0")
	}

	guestSysBlockPath = filepath.Join(sysBlock, "missing")
	if _, err := getGuestDisks(); err == nil {
		t.Fatal("expected read dir error")
	}
}

func TestGetGuestFilesystemInfoPaths(t *testing.T) {
	prevMounts := guestFSInfoMountsProvider
	prevStatfs := guestFSInfoStatfs
	t.Cleanup(func() {
		guestFSInfoMountsProvider = prevMounts
		guestFSInfoStatfs = prevStatfs
	})

	guestFSInfoMountsProvider = func() ([]mountEntry, error) {
		return []mountEntry{
			{fsSpec: "/dev/vda1", fsFile: "/ok", fsType: "ext4"},
			{fsSpec: "/dev/vdb1", fsFile: "/skip", fsType: "xfs"},
		}, nil
	}
	guestFSInfoStatfs = func(path string, st *unix.Statfs_t) error {
		if path == "/skip" {
			return errors.New("boom")
		}
		st.Bsize = 16
		st.Frsize = 4
		st.Blocks = 10
		st.Bfree = 3
		st.Bavail = 2
		return nil
	}
	info, err := getGuestFilesystemInfo()
	if err != nil {
		t.Fatalf("getGuestFilesystemInfo: %v", err)
	}
	if len(info) != 1 {
		t.Fatalf("info len = %d, want 1", len(info))
	}
	if info[0].UsedBytes == nil || *info[0].UsedBytes != 28 {
		t.Fatalf("used-bytes = %#v, want 28", info[0].UsedBytes)
	}

	guestFSInfoMountsProvider = func() ([]mountEntry, error) { return nil, errors.New("mounts fail") }
	if _, err := getGuestFilesystemInfo(); err == nil {
		t.Fatal("expected mount provider error")
	}
}

func TestGetGuestLoadAverageFromCustomFile(t *testing.T) {
	prevPath := guestLoadavgPath
	prevRead := guestLoadReadFile
	t.Cleanup(func() {
		guestLoadavgPath = prevPath
		guestLoadReadFile = prevRead
	})

	path := filepath.Join(t.TempDir(), "loadavg")
	guestLoadavgPath = path
	guestLoadReadFile = os.ReadFile

	if err := os.WriteFile(path, []byte("1.00 2.00 3.00 1/123 456"), 0o644); err != nil {
		t.Fatalf("WriteFile good: %v", err)
	}
	load, err := getGuestLoadAverage()
	if err != nil {
		t.Fatalf("getGuestLoadAverage good: %v", err)
	}
	if load.Load15m != 3 {
		t.Fatalf("load15m = %f, want 3", load.Load15m)
	}

	if err := os.WriteFile(path, []byte("1.00 2.00"), 0o644); err != nil {
		t.Fatalf("WriteFile short: %v", err)
	}
	if _, err := getGuestLoadAverage(); err == nil {
		t.Fatal("expected short format error")
	}

	if err := os.WriteFile(path, []byte("a b c"), 0o644); err != nil {
		t.Fatalf("WriteFile parse: %v", err)
	}
	if _, err := getGuestLoadAverage(); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestGetGuestNetworkRoutesFromFiles(t *testing.T) {
	prevV4 := guestIPv4RoutePath
	prevV6 := guestIPv6RoutePath
	t.Cleanup(func() {
		guestIPv4RoutePath = prevV4
		guestIPv6RoutePath = prevV6
	})

	dir := t.TempDir()
	v4 := filepath.Join(dir, "route")
	v6 := filepath.Join(dir, "ipv6_route")
	v4Data := "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n" +
		"eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n"
	v6Data := "00000000000000000000000000000000 00 00000000000000000000000000000000 00 00000000000000000000000000000001 00000064 00000000 00000000 00000001 eth0\n"
	if err := os.WriteFile(v4, []byte(v4Data), 0o644); err != nil {
		t.Fatalf("WriteFile v4: %v", err)
	}
	if err := os.WriteFile(v6, []byte(v6Data), 0o644); err != nil {
		t.Fatalf("WriteFile v6: %v", err)
	}

	guestIPv4RoutePath = v4
	guestIPv6RoutePath = v6
	routes, err := getGuestNetworkRoutes()
	if err != nil {
		t.Fatalf("getGuestNetworkRoutes: %v", err)
	}
	if len(routes) != 2 {
		t.Fatalf("routes len = %d, want 2", len(routes))
	}

	guestIPv6RoutePath = filepath.Join(dir, "missing")
	routes, err = getGuestNetworkRoutes()
	if err != nil {
		t.Fatalf("getGuestNetworkRoutes missing v6 should pass: %v", err)
	}
	if len(routes) != 1 || routes[0].Version != 4 {
		t.Fatalf("routes without v6 = %#v", routes)
	}

	if err := os.WriteFile(v4, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	routes, err = getGuestNetworkRoutes()
	if err != nil || routes == nil || len(routes) != 0 {
		t.Fatalf("routes without entries = %#v, %v; want a non-nil empty array", routes, err)
	}

	guestIPv6RoutePath = dir // existing directory, open succeeds, parse fails
	if _, err := getGuestNetworkRoutes(); err == nil {
		t.Fatal("expected non-ENOENT ipv6 parse/open error")
	}
}

func TestReadRouteFilesAndNumericParsersErrors(t *testing.T) {
	v4 := filepath.Join(t.TempDir(), "route")
	if err := os.WriteFile(v4, []byte("bad"), 0o644); err != nil {
		t.Fatalf("WriteFile v4 bad: %v", err)
	}
	if _, err := readIPv4Routes(v4); err == nil {
		t.Fatal("expected ipv4 parse error")
	}

	v6 := filepath.Join(t.TempDir(), "ipv6_route")
	if err := os.WriteFile(v6, []byte("bad"), 0o644); err != nil {
		t.Fatalf("WriteFile v6 bad: %v", err)
	}
	if _, err := readIPv6Routes(v6); err == nil {
		t.Fatal("expected ipv6 parse error")
	}

	if got, err := parseFlexibleInt("a"); err != nil || got != 10 {
		t.Fatalf("parseFlexibleInt hex fallback = (%d, %v), want (10, nil)", got, err)
	}
	if _, err := parseFlexibleInt("zzzz"); err == nil {
		t.Fatal("expected parseFlexibleInt error")
	}
	if _, err := decodeIPv6Hex("abc"); err == nil {
		t.Fatal("expected decodeIPv6Hex length error")
	}
}

func TestSetRealtimeClockUsesInjectedSettimeofday(t *testing.T) {
	prev := guestSettimeofday
	t.Cleanup(func() { guestSettimeofday = prev })

	var got unix.Timeval
	guestSettimeofday = func(tv *unix.Timeval) error {
		got = *tv
		return nil
	}
	if err := setRealtimeClock(2_500_000_000); err != nil {
		t.Fatalf("setRealtimeClock: %v", err)
	}
	if got.Sec != 2 || got.Usec != 500000 {
		t.Fatalf("timeval = %+v, want sec=2 usec=500000", got)
	}

	guestSettimeofday = func(*unix.Timeval) error { return errors.New("boom") }
	if err := setRealtimeClock(1); err == nil {
		t.Fatal("expected settimeofday error")
	}
}

func TestCommandHandlersErrorPaths(t *testing.T) {
	state := &agentState{execs: newExecRegistry()}

	if _, err := handleGuestExec([]byte(`{`), state); err == nil {
		t.Fatal("expected handleGuestExec argument parse error")
	}
	if _, err := handleGuestExecStatus([]byte(`{`), state); err == nil {
		t.Fatal("expected handleGuestExecStatus argument parse error")
	}
	if _, err := handleGuestSync([]byte(`{`), state); err == nil {
		t.Fatal("expected handleGuestSync argument parse error")
	}
	if _, err := handleGuestShutdown([]byte(`{`), state); err == nil {
		t.Fatal("expected handleGuestShutdown argument parse error")
	}
}

func TestRunAgentShutdownBranchInSupportedMetadata(t *testing.T) {
	seen := false
	for _, cmd := range supportedCommands() {
		if cmd.Name == "guest-shutdown" {
			seen = true
			if cmd.SuccessResponse {
				t.Fatal("guest-shutdown success-response should be false")
			}
		}
	}
	if !seen {
		t.Fatal("guest-shutdown command metadata missing")
	}
}

func TestParseHexIntErrorPath(t *testing.T) {
	if _, err := parseHexInt("xyz"); err == nil {
		t.Fatal("expected parseHexInt error")
	}
}

func TestReadIPv4RoutesSkipHeaderAndEmptyLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "route")
	data := strings.Join([]string{
		"Iface Destination Gateway Flags RefCnt Use Metric Mask MTU Window IRTT",
		"",
		"eth0 00000000 0101A8C0 0003 0 0 100 00000000 0 0 0",
	}, "\n")
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	routes, err := readIPv4Routes(path)
	if err != nil {
		t.Fatalf("readIPv4Routes: %v", err)
	}
	if len(routes) != 1 || routes[0].Iface != "eth0" {
		t.Fatalf("routes = %#v", routes)
	}
}
