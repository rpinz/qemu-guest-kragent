package agent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type guestDiskStats struct {
	ReadSectors    *uint64 `json:"read-sectors,omitempty"`
	ReadIOs        *uint64 `json:"read-ios,omitempty"`
	ReadMerges     *uint64 `json:"read-merges,omitempty"`
	WriteSectors   *uint64 `json:"write-sectors,omitempty"`
	WriteIOs       *uint64 `json:"write-ios,omitempty"`
	WriteMerges    *uint64 `json:"write-merges,omitempty"`
	DiscardSectors *uint64 `json:"discard-sectors,omitempty"`
	DiscardIOs     *uint64 `json:"discard-ios,omitempty"`
	DiscardMerges  *uint64 `json:"discard-merges,omitempty"`
	FlushIOs       *uint64 `json:"flush-ios,omitempty"`
	ReadTicks      *uint64 `json:"read-ticks,omitempty"`
	WriteTicks     *uint64 `json:"write-ticks,omitempty"`
	DiscardTicks   *uint64 `json:"discard-ticks,omitempty"`
	FlushTicks     *uint64 `json:"flush-ticks,omitempty"`
	IOsPgr         *uint64 `json:"ios-pgr,omitempty"`
	TotalTicks     *uint64 `json:"total-ticks,omitempty"`
	WeightTicks    *uint64 `json:"weight-ticks,omitempty"`
}

type guestDiskStatsInfo struct {
	Name  string         `json:"name"`
	Major uint64         `json:"major"`
	Minor uint64         `json:"minor"`
	Stats guestDiskStats `json:"stats"`
}

var guestDiskStatsProvider = getGuestDiskStats
var guestDiskStatsPath = "/proc/diskstats"

func guestGetDiskStatsCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-get-diskstats",
		Handle: handleGuestGetDiskStats,
	}
}

func handleGuestGetDiskStats(_ json.RawMessage, _ *agentState) (commandResult, error) {
	stats, err := guestDiskStatsProvider()
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: stats}, nil
}

func getGuestDiskStats() ([]guestDiskStatsInfo, error) {
	f, err := os.Open(guestDiskStatsPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	out := []guestDiskStatsInfo{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		stat, err := parseDiskStatsLine(line)
		if err != nil {
			return nil, err
		}
		out = append(out, stat)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func parseDiskStatsLine(line string) (guestDiskStatsInfo, error) {
	fields := strings.Fields(line)
	if len(fields) < 14 {
		return guestDiskStatsInfo{}, fmt.Errorf("unexpected /proc/diskstats format")
	}
	major, err := strconv.ParseUint(fields[0], 10, 64)
	if err != nil {
		return guestDiskStatsInfo{}, fmt.Errorf("parse major: %w", err)
	}
	minor, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return guestDiskStatsInfo{}, fmt.Errorf("parse minor: %w", err)
	}
	values := make([]uint64, 0, len(fields)-3)
	for _, field := range fields[3:] {
		v, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return guestDiskStatsInfo{}, fmt.Errorf("parse diskstats value: %w", err)
		}
		values = append(values, v)
	}

	stats := guestDiskStats{
		ReadIOs:      new(values[0]),
		ReadMerges:   new(values[1]),
		ReadSectors:  new(values[2]),
		ReadTicks:    new(values[3]),
		WriteIOs:     new(values[4]),
		WriteMerges:  new(values[5]),
		WriteSectors: new(values[6]),
		WriteTicks:   new(values[7]),
		IOsPgr:       new(values[8]),
		TotalTicks:   new(values[9]),
		WeightTicks:  new(values[10]),
	}
	if len(values) > 14 {
		stats.DiscardIOs = new(values[11])
		stats.DiscardMerges = new(values[12])
		stats.DiscardSectors = new(values[13])
		stats.DiscardTicks = new(values[14])
	}
	if len(values) > 16 {
		stats.FlushIOs = new(values[15])
		stats.FlushTicks = new(values[16])
	}

	return guestDiskStatsInfo{
		Name:  fields[2],
		Major: major,
		Minor: minor,
		Stats: stats,
	}, nil
}
