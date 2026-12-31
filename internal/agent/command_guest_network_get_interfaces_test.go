package agent

import (
	"encoding/json"
	"errors"
	"net"
	"testing"
)

func TestHandleGuestNetworkGetInterfaces(t *testing.T) {
	prevList := listNetworkInterfaces
	prevAddrs := interfaceAddresses
	t.Cleanup(func() {
		listNetworkInterfaces = prevList
		interfaceAddresses = prevAddrs
	})

	listNetworkInterfaces = func() ([]net.Interface, error) {
		return []net.Interface{
			{
				Name:         "eth0",
				HardwareAddr: net.HardwareAddr{0x00, 0x16, 0x3e, 0x12, 0x34, 0x56},
			},
		}, nil
	}
	interfaceAddresses = func(_ net.Interface) ([]net.Addr, error) {
		return []net.Addr{
			&net.IPNet{
				IP:   net.ParseIP("192.0.2.8"),
				Mask: net.CIDRMask(24, 32),
			},
		}, nil
	}

	result, err := handleGuestNetworkGetInterfaces(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestNetworkGetInterfaces: %v", err)
	}
	ifaces, ok := result.Response.([]networkInterface)
	if !ok {
		t.Fatalf("response type = %T, want []networkInterface", result.Response)
	}
	if len(ifaces) != 1 || ifaces[0].Name != "eth0" {
		t.Fatalf("interfaces = %#v, want eth0", ifaces)
	}
	if len(ifaces[0].Addrs) != 1 || ifaces[0].Addrs[0].Prefix != 24 {
		t.Fatalf("addresses = %#v, want prefix 24", ifaces[0].Addrs)
	}
}

func TestHandleGuestNetworkGetInterfacesListError(t *testing.T) {
	prevList := listNetworkInterfaces
	t.Cleanup(func() { listNetworkInterfaces = prevList })

	listNetworkInterfaces = func() ([]net.Interface, error) {
		return nil, errors.New("boom")
	}

	_, err := handleGuestNetworkGetInterfaces(nil, nil)
	if err == nil {
		t.Fatal("expected list interfaces error")
	}
}

func TestHandleGuestNetworkGetInterfacesAddressError(t *testing.T) {
	prevList := listNetworkInterfaces
	prevAddrs := interfaceAddresses
	t.Cleanup(func() {
		listNetworkInterfaces = prevList
		interfaceAddresses = prevAddrs
	})

	listNetworkInterfaces = func() ([]net.Interface, error) {
		return []net.Interface{{Name: "eth0"}}, nil
	}
	interfaceAddresses = func(_ net.Interface) ([]net.Addr, error) {
		return nil, errors.New("boom")
	}

	result, err := handleGuestNetworkGetInterfaces(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestNetworkGetInterfaces: %v", err)
	}
	ifaces, ok := result.Response.([]networkInterface)
	if !ok {
		t.Fatalf("response type = %T, want []networkInterface", result.Response)
	}
	if len(ifaces) != 1 || ifaces[0].Name != "eth0" {
		t.Fatalf("interfaces = %#v, want eth0 entry", ifaces)
	}
	if len(ifaces[0].Addrs) != 0 {
		t.Fatalf("addresses = %#v, want empty list on address lookup error", ifaces[0].Addrs)
	}
	raw, err := json.Marshal(ifaces[0])
	if err != nil || string(raw) != `{"name":"eth0"}` {
		t.Fatalf("interface without addresses = %s, %v", raw, err)
	}
}

func TestWireAddrFromGo(t *testing.T) {
	t.Parallel()

	addr := &net.IPNet{
		IP:   net.ParseIP("192.0.2.8"),
		Mask: net.CIDRMask(24, 32),
	}
	wire, ok := wireAddrFromGo(addr)
	if !ok {
		t.Fatal("valid IPv4 prefix rejected")
	}
	if got, want := wire.Type, "ipv4"; got != want {
		t.Fatalf("type = %q, want %q", got, want)
	}
	if got, want := wire.Prefix, 24; got != want {
		t.Fatalf("prefix = %d, want %d", got, want)
	}
}

type customAddr string

func (a customAddr) Network() string { return "custom" }
func (a customAddr) String() string  { return string(a) }

func TestWireAddrFromGoNonIPAndInvalidMask(t *testing.T) {
	t.Parallel()

	if _, ok := wireAddrFromGo(customAddr("opaque-addr")); ok {
		t.Fatal("unexpected non-IP address")
	}
	bad := &net.IPNet{
		IP:   net.ParseIP("2001:db8::1"),
		Mask: net.IPMask{0xff, 0x0f},
	}
	if _, ok := wireAddrFromGo(bad); ok {
		t.Fatal("unexpected address with invalid mask")
	}
}
