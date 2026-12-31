package agent

import (
	"encoding/binary"
	"fmt"
	"testing"
)

func TestHandleGuestNetworkGetRoute(t *testing.T) {
	prev := guestNetworkRoutesProvider
	t.Cleanup(func() { guestNetworkRoutesProvider = prev })

	guestNetworkRoutesProvider = func() ([]guestNetworkRoute, error) {
		return []guestNetworkRoute{{
			Iface:       "eth0",
			Destination: "0.0.0.0",
			Metric:      100,
			Version:     4,
		}}, nil
	}

	result, err := handleGuestNetworkGetRoute(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestNetworkGetRoute: %v", err)
	}
	routes, ok := result.Response.([]guestNetworkRoute)
	if !ok {
		t.Fatalf("response type = %T, want []guestNetworkRoute", result.Response)
	}
	if len(routes) != 1 || routes[0].Iface != "eth0" {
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
