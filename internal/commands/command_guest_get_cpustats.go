package commands

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"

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

func (s *Service) guestGetCPUStatsCommand() qga.Command {
	return qga.Command{
		Name:   "guest-get-cpustats",
		Handle: s.handleGuestGetCPUStats,
	}
}

func (s *Service) handleGuestGetCPUStats(_ json.RawMessage) (qga.Result, error) {
	stats, err := s.getGuestCPUStats()
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: stats}, nil
}

func (s *Service) getGuestCPUStats() ([]guestCPUStats, error) {
	f, err := os.Open(s.env.Paths.ProcStat)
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
		out.IOWait = new(values[4])
	}
	if len(values) > 5 {
		out.IRQ = new(values[5])
	}
	if len(values) > 6 {
		out.SoftIRQ = new(values[6])
	}
	if len(values) > 7 {
		out.Steal = new(values[7])
	}
	if len(values) > 8 {
		out.Guest = new(values[8])
	}
	if len(values) > 9 {
		out.GuestNice = new(values[9])
	}
	return out, true, nil
}
