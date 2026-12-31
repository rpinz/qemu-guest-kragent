package commands

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandleGuestNetworkGetRoute(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	writeTestFile(t, s.env.Paths.ProcNetRoute,
		"Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n"+
			"eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n")

	result, err := dispatch(s, "guest-network-get-route", "")
	if err != nil {
		t.Fatalf("handleGuestNetworkGetRoute: %v", err)
	}
	routes, ok := result.Response.([]guestNetworkRoute)
	if !ok {
		t.Fatalf("response type = %T, want []guestNetworkRoute", result.Response)
	}
	if len(routes) != 1 || routes[0].Iface != "eth0" || routes[0].Metric != 100 || routes[0].Version != 4 {
		t.Fatalf("routes = %#v, want eth0 route", routes)
	}
}

func TestParseIPv4RouteLine(t *testing.T) {
	t.Parallel()

	gateway := binary.NativeEndian.Uint32([]byte{192, 168, 1, 1})
	line := fmt.Sprintf("eth0\t00000000\t%08X\t0003\t0\t0\t100\t00000000\t0\t0\t0", gateway)
	route, err := parseIPv4RouteLine(line)
	if err != nil {
		t.Fatalf("parseIPv4RouteLine: %v", err)
	}
	if route.Destination != "0.0.0.0" {
		t.Fatalf("destination = %q, want 0.0.0.0", route.Destination)
	}
	if route.Gateway != "192.168.1.1" {
		t.Fatalf("gateway = %q, want 192.168.1.1", route.Gateway)
	}
	if route.Version != 4 {
		t.Fatalf("version = %d, want 4", route.Version)
	}
}

func TestParseIPv6RouteLine(t *testing.T) {
	t.Parallel()

	line := "00000000000000000000000000000000 00 00000000000000000000000000000000 00 00000000000000000000000000000001 00000064 00000000 00000000 00000001 eth0"
	route, err := parseIPv6RouteLine(line)
	if err != nil {
		t.Fatalf("parseIPv6RouteLine: %v", err)
	}
	if route.Version != 6 {
		t.Fatalf("version = %d, want 6", route.Version)
	}
	if route.NextHop != "::1" {
		t.Fatalf("nexthop = %q, want ::1", route.NextHop)
	}
}

func TestParseRouteLineErrors(t *testing.T) {
	t.Parallel()

	if _, err := parseIPv4RouteLine("too short"); err == nil {
		t.Fatal("expected ipv4 short format error")
	}
	if _, err := parseIPv4RouteLine("eth0 z 0101A8C0 0003 0 0 100 00000000 0 0 0"); err == nil {
		t.Fatal("expected invalid destination parse error")
	}

	if _, err := parseIPv6RouteLine("too short"); err == nil {
		t.Fatal("expected ipv6 short format error")
	}
	if _, err := parseIPv6RouteLine("zzzz 00 00000000000000000000000000000000 00 00000000000000000000000000000001 00000064 00000000 00000000 00000001 eth0"); err == nil {
		t.Fatal("expected invalid ipv6 destination parse error")
	}
}

func TestParseIPv4RouteLineFieldErrors(t *testing.T) {
	t.Parallel()

	tests := []string{
		"eth0 00000000 0101A8C0 nope 0 0 100 00000000 0 0 0",    // flags
		"eth0 00000000 0101A8C0 0003 nope 0 100 00000000 0 0 0", // refcnt
		"eth0 00000000 0101A8C0 0003 0 nope 100 00000000 0 0 0", // use
		"eth0 00000000 0101A8C0 0003 0 0 nope 00000000 0 0 0",   // metric
		"eth0 00000000 0101A8C0 0003 0 0 100 00000000 nope 0 0", // mtu
		"eth0 00000000 0101A8C0 0003 0 0 100 00000000 0 nope 0", // window
		"eth0 00000000 0101A8C0 0003 0 0 100 00000000 0 0 nope", // irtt
	}
	for _, line := range tests {
		if _, err := parseIPv4RouteLine(line); err == nil {
			t.Fatalf("expected parse error for line %q", line)
		}
	}
}

func TestParseIPv6RouteLineFieldErrors(t *testing.T) {
	t.Parallel()

	tests := []string{
		"00000000000000000000000000000000 gg 00000000000000000000000000000000 00 00000000000000000000000000000001 00000064 00000000 00000000 00000001 eth0", // desprefix
		"00000000000000000000000000000000 00 zzz 00 00000000000000000000000000000001 00000064 00000000 00000000 00000001 eth0",                              // source
		"00000000000000000000000000000000 00 00000000000000000000000000000000 gg 00000000000000000000000000000001 00000064 00000000 00000000 00000001 eth0", // srcprefix
		"00000000000000000000000000000000 00 00000000000000000000000000000000 00 zzz 00000064 00000000 00000000 00000001 eth0",                              // nexthop
		"00000000000000000000000000000000 00 00000000000000000000000000000000 00 00000000000000000000000000000001 nope 00000000 00000000 00000001 eth0",     // metric
		"00000000000000000000000000000000 00 00000000000000000000000000000000 00 00000000000000000000000000000001 00000064 nope 00000000 00000001 eth0",     // refcnt
		"00000000000000000000000000000000 00 00000000000000000000000000000000 00 00000000000000000000000000000001 00000064 00000000 nope 00000001 eth0",     // use
		"00000000000000000000000000000000 00 00000000000000000000000000000000 00 00000000000000000000000000000001 00000064 00000000 00000000 nope eth0",     // flags
	}
	for _, line := range tests {
		if _, err := parseIPv6RouteLine(line); err == nil {
			t.Fatalf("expected parse error for line %q", line)
		}
	}

	if _, err := decodeIPv6Hex("zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"); err == nil {
		t.Fatal("expected decodeIPv6Hex hex parse error")
	}
}

func TestGetGuestNetworkRoutesFromFiles(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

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

	s.env.Paths.ProcNetRoute = v4
	s.env.Paths.ProcNetIPv6Route = v6
	routes, err := s.getGuestNetworkRoutes()
	if err != nil {
		t.Fatalf("getGuestNetworkRoutes: %v", err)
	}
	if len(routes) != 2 {
		t.Fatalf("routes len = %d, want 2", len(routes))
	}

	s.env.Paths.ProcNetIPv6Route = filepath.Join(dir, "missing")
	routes, err = s.getGuestNetworkRoutes()
	if err != nil {
		t.Fatalf("getGuestNetworkRoutes missing v6 should pass: %v", err)
	}
	if len(routes) != 1 || routes[0].Version != 4 {
		t.Fatalf("routes without v6 = %#v", routes)
	}

	if err := os.WriteFile(v4, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	routes, err = s.getGuestNetworkRoutes()
	if err != nil || routes == nil || len(routes) != 0 {
		t.Fatalf("routes without entries = %#v, %v; want a non-nil empty array", routes, err)
	}

	s.env.Paths.ProcNetIPv6Route = dir // existing directory, open succeeds, parse fails
	if _, err := s.getGuestNetworkRoutes(); err == nil {
		t.Fatal("expected non-ENOENT ipv6 parse/open error")
	}
}

func TestReadRouteFilesAndNumericParsersErrors(t *testing.T) {
	t.Parallel()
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

func TestParseHexIntErrorPath(t *testing.T) {
	t.Parallel()
	if _, err := parseHexInt("xyz"); err == nil {
		t.Fatal("expected parseHexInt error")
	}
}

func TestReadIPv4RoutesSkipHeaderAndEmptyLines(t *testing.T) {
	t.Parallel()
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
