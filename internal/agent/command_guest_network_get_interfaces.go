package agent

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/netip"
)

type networkInterface struct {
	Name            string      `json:"name"`
	HardwareAddress string      `json:"hardware-address,omitempty"`
	Addrs           []ipAddress `json:"ip-addresses,omitempty"`
}

type ipAddress struct {
	Type   string `json:"ip-address-type"`
	Addr   string `json:"ip-address"`
	Prefix int    `json:"prefix"`
}

var listNetworkInterfaces = net.Interfaces
var interfaceAddresses = func(iface net.Interface) ([]net.Addr, error) {
	return iface.Addrs()
}

func guestNetworkGetInterfacesCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-network-get-interfaces",
		Handle: handleGuestNetworkGetInterfaces,
	}
}

func handleGuestNetworkGetInterfaces(_ json.RawMessage, _ *agentState) (commandResult, error) {
	ifaces, err := networkInterfaces()
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: ifaces}, nil
}

func networkInterfaces() ([]networkInterface, error) {
	ifaces, err := listNetworkInterfaces()
	if err != nil {
		return nil, fmt.Errorf("list interfaces: %w", err)
	}
	out := make([]networkInterface, 0, len(ifaces))
	for _, goIf := range ifaces {
		nif := networkInterface{
			Name:            goIf.Name,
			HardwareAddress: goIf.HardwareAddr.String(),
		}
		addrs, err := interfaceAddresses(goIf)
		if err != nil {
			log.Printf("guest-network-get-interfaces: skipping addresses for %q: %v", goIf.Name, err)
			out = append(out, nif)
			continue
		}
		for _, addr := range addrs {
			if wire, ok := wireAddrFromGo(addr); ok {
				nif.Addrs = append(nif.Addrs, wire)
			}
		}
		out = append(out, nif)
	}
	return out, nil
}

func wireAddrFromGo(addr net.Addr) (w ipAddress, valid bool) {
	ipNet, ok := addr.(*net.IPNet)
	if !ok || ipNet == nil {
		return w, false
	}
	w.Addr = ipNet.IP.String()
	ones, bits := ipNet.Mask.Size()
	switch {
	case ipNet.IP.To4() != nil && bits == 32:
		w.Type = "ipv4"
	case ipNet.IP.To16() != nil && bits == 128:
		w.Type = "ipv6"
		w.Addr = netip.AddrFrom16([16]byte(ipNet.IP.To16())).String()
	default:
		return w, false
	}
	w.Prefix = ones
	return w, true
}
