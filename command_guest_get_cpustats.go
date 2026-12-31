package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

type guestCPUStats struct {
	Type      string  `json:"type"`
	CPU       int     `json:"cpu"`
	User      uint64  `json:"user"`
	Nice      uint64  `json:"nice"`
	System    uint64  `json:"system"`
	Idle      uint64  `json:"idle"`
	IOWait    *uint64 `json:"iowait,omitempty"`
	IRQ       *uint64 `json:"irq,omitempty"`
	SoftIRQ   *uint64 `json:"softirq,omitempty"`
	Steal     *uint64 `json:"steal,omitempty"`
	Guest     *uint64 `json:"guest,omitempty"`
	GuestNice *uint64 `json:"guestnice,omitempty"`
}

var guestCPUStatsProvider = getGuestCPUStats
var guestCPUStatsPath = "/proc/stat"

func guestGetCPUStatsCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-get-cpustats",
		Handle: handleGuestGetCPUStats,
	}
}

func handleGuestGetCPUStats(_ json.RawMessage, _ *agentState) (commandResult, error) {
	stats, err := guestCPUStatsProvider()
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: stats}, nil
}

func getGuestCPUStats() ([]guestCPUStats, error) {
	f, err := os.Open(guestCPUStatsPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	out := []guestCPUStats{}
	ticksPerSecond := linuxClockTicks()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "cpu") || strings.HasPrefix(line, "cpu ") {
			continue
		}
		stat, ok, err := parseCPUStatLine(line, ticksPerSecond)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, stat)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func linuxClockTicks() uint64 {
	const atClockTicks = 17 // Linux AT_CLKTCK
	aux, _ := unix.Auxv()
	for _, entry := range aux {
		if entry[0] == atClockTicks && entry[1] > 0 {
			return uint64(entry[1])
		}
	}
	return 100 // Linux USER_HZ on the supported Go architectures.
}

func parseCPUStatLine(line string, ticksPerSecond uint64) (guestCPUStats, bool, error) {
	fields := strings.Fields(line)
	if len(fields) < 5 || len(fields[0]) <= 3 {
		return guestCPUStats{}, false, nil
	}
	cpuIndex, err := strconv.Atoi(strings.TrimPrefix(fields[0], "cpu"))
	if err != nil {
		return guestCPUStats{}, false, nil
	}
	values := make([]uint64, 0, len(fields)-1)
	for i := 1; i < len(fields); i++ {
		v, err := strconv.ParseUint(fields[i], 10, 64)
		if err != nil {
			return guestCPUStats{}, false, fmt.Errorf("parse cpu stat %q: %w", line, err)
		}
		values = append(values, v/ticksPerSecond*1000+v%ticksPerSecond*1000/ticksPerSecond)
	}
	out := guestCPUStats{
		Type:   "linux",
		CPU:    cpuIndex,
		User:   values[0],
		Nice:   values[1],
		System: values[2],
		Idle:   values[3],
	}
	if len(values) > 4 {
		out.IOWait = uint64Ptr(values[4])
	}
	if len(values) > 5 {
		out.IRQ = uint64Ptr(values[5])
	}
	if len(values) > 6 {
		out.SoftIRQ = uint64Ptr(values[6])
	}
	if len(values) > 7 {
		out.Steal = uint64Ptr(values[7])
	}
	if len(values) > 8 {
		out.Guest = uint64Ptr(values[8])
	}
	if len(values) > 9 {
		out.GuestNice = uint64Ptr(values[9])
	}
	return out, true, nil
}
