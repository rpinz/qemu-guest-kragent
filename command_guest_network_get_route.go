package main

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

type guestNetworkRoute struct {
	Iface        string  `json:"iface"`
	Destination  string  `json:"destination"`
	Metric       int     `json:"metric"`
	Gateway      string  `json:"gateway,omitempty"`
	Mask         string  `json:"mask,omitempty"`
	IRTT         *int    `json:"irtt,omitempty"`
	Flags        *uint64 `json:"flags,omitempty"`
	RefCnt       *int    `json:"refcnt,omitempty"`
	Use          *int    `json:"use,omitempty"`
	Window       *int    `json:"window,omitempty"`
	MTU          *int    `json:"mtu,omitempty"`
	DesPrefixLen string  `json:"desprefixlen,omitempty"`
	Source       string  `json:"source,omitempty"`
	SrcPrefixLen string  `json:"srcprefixlen,omitempty"`
	NextHop      string  `json:"nexthop,omitempty"`
	Version      int     `json:"version"`
}

var guestNetworkRoutesProvider = getGuestNetworkRoutes
var guestIPv4RoutePath = "/proc/net/route"
var guestIPv6RoutePath = "/proc/net/ipv6_route"

func guestNetworkGetRouteCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-network-get-route",
		Handle: handleGuestNetworkGetRoute,
	}
}

func handleGuestNetworkGetRoute(_ json.RawMessage, _ *agentState) (commandResult, error) {
	routes, err := guestNetworkRoutesProvider()
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: routes}, nil
}

func getGuestNetworkRoutes() ([]guestNetworkRoute, error) {
	v4, err := readIPv4Routes(guestIPv4RoutePath)
	if err != nil {
		return nil, err
	}
	v6, err := readIPv6Routes(guestIPv6RoutePath)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return append(v4, v6...), nil
}

func readIPv4Routes(path string) ([]guestNetworkRoute, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	out := []guestNetworkRoute{}
	scanner := bufio.NewScanner(f)
	firstLine := true
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if firstLine {
			firstLine = false
			if strings.HasPrefix(line, "Iface") {
				continue
			}
		}
		route, err := parseIPv4RouteLine(line)
		if err != nil {
			return nil, err
		}
		out = append(out, route)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func parseIPv4RouteLine(line string) (guestNetworkRoute, error) {
	fields := strings.Fields(line)
	if len(fields) < 11 {
		return guestNetworkRoute{}, fmt.Errorf("unexpected /proc/net/route format")
	}

	destination, err := decodeIPv4RouteAddress(fields[1])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse destination: %w", err)
	}
	gateway, err := decodeIPv4RouteAddress(fields[2])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse gateway: %w", err)
	}
	mask, err := decodeIPv4RouteAddress(fields[7])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse mask: %w", err)
	}

	flags, err := strconv.ParseUint(fields[3], 16, 64)
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse flags: %w", err)
	}
	refCnt, err := parseFlexibleInt(fields[4])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse refcnt: %w", err)
	}
	useCount, err := parseFlexibleInt(fields[5])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse use: %w", err)
	}
	metric, err := parseFlexibleInt(fields[6])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse metric: %w", err)
	}
	mtu, err := parseFlexibleInt(fields[8])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse mtu: %w", err)
	}
	window, err := parseFlexibleInt(fields[9])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse window: %w", err)
	}
	irtt, err := parseFlexibleInt(fields[10])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse irtt: %w", err)
	}

	route := guestNetworkRoute{
		Iface:       fields[0],
		Destination: destination,
		Metric:      metric,
		Flags:       uint64Ptr(flags),
		RefCnt:      intPtr(refCnt),
		Use:         intPtr(useCount),
		Window:      intPtr(window),
		MTU:         intPtr(mtu),
		IRTT:        intPtr(irtt),
		Version:     4,
	}
	if gateway != "0.0.0.0" {
		route.Gateway = gateway
	}
	if mask != "0.0.0.0" {
		route.Mask = mask
	}
	return route, nil
}

func readIPv6Routes(path string) ([]guestNetworkRoute, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	out := []guestNetworkRoute{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		route, err := parseIPv6RouteLine(line)
		if err != nil {
			return nil, err
		}
		out = append(out, route)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func parseIPv6RouteLine(line string) (guestNetworkRoute, error) {
	fields := strings.Fields(line)
	if len(fields) < 10 {
		return guestNetworkRoute{}, fmt.Errorf("unexpected /proc/net/ipv6_route format")
	}
	destination, err := decodeIPv6Hex(fields[0])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse destination: %w", err)
	}
	desPrefix, err := strconv.ParseUint(fields[1], 16, 8)
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse destination prefix: %w", err)
	}
	source, err := decodeIPv6Hex(fields[2])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse source: %w", err)
	}
	srcPrefix, err := strconv.ParseUint(fields[3], 16, 8)
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse source prefix: %w", err)
	}
	nextHop, err := decodeIPv6Hex(fields[4])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse next hop: %w", err)
	}
	metric, err := parseHexInt(fields[5])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse metric: %w", err)
	}
	refCnt, err := parseHexInt(fields[6])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse refcnt: %w", err)
	}
	useCount, err := parseHexInt(fields[7])
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse use: %w", err)
	}
	flags, err := strconv.ParseUint(fields[8], 16, 64)
	if err != nil {
		return guestNetworkRoute{}, fmt.Errorf("parse flags: %w", err)
	}

	return guestNetworkRoute{
		Iface:        fields[9],
		Destination:  destination,
		Metric:       metric,
		Flags:        uint64Ptr(flags),
		RefCnt:       intPtr(refCnt),
		Use:          intPtr(useCount),
		DesPrefixLen: strconv.FormatUint(desPrefix, 10),
		Source:       source,
		SrcPrefixLen: strconv.FormatUint(srcPrefix, 10),
		NextHop:      nextHop,
		Version:      6,
	}, nil
}

func decodeIPv4RouteAddress(value string) (string, error) {
	v, err := strconv.ParseUint(value, 16, 32)
	if err != nil {
		return "", err
	}
	var address [4]byte
	binary.NativeEndian.PutUint32(address[:], uint32(v))
	return netip.AddrFrom4(address).String(), nil
}

func decodeIPv6Hex(value string) (string, error) {
	if len(value) != 32 {
		return "", fmt.Errorf("invalid IPv6 hex length")
	}
	raw, err := hex.DecodeString(value)
	if err != nil {
		return "", err
	}
	return netip.AddrFrom16([16]byte(raw)).String(), nil
}

func parseFlexibleInt(value string) (int, error) {
	if n, err := strconv.ParseInt(value, 10, 64); err == nil {
		return int(n), nil
	}
	n, err := strconv.ParseInt(value, 16, 64)
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

func parseHexInt(value string) (int, error) {
	n, err := strconv.ParseInt(value, 16, 64)
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

func intPtr(v int) *int {
	return &v
}
