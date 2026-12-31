package commands

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type guestLoadAverage struct {
	Load1m  float64 `json:"load1m"`
	Load5m  float64 `json:"load5m"`
	Load15m float64 `json:"load15m"`
}

func (s *Service) guestGetLoadCommand() qga.Command {
	return qga.Command{
		Name:   "guest-get-load",
		Handle: s.handleGuestGetLoad,
	}
}

func (s *Service) handleGuestGetLoad(_ json.RawMessage) (qga.Result, error) {
	load, err := s.getGuestLoadAverage()
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: load}, nil
}

func (s *Service) getGuestLoadAverage() (guestLoadAverage, error) {
	b, err := s.env.ReadFile(s.env.Paths.ProcLoadavg)
	if err != nil {
		return guestLoadAverage{}, err
	}
	fields := strings.Fields(string(b))
	if len(fields) < 3 {
		return guestLoadAverage{}, fmt.Errorf("unexpected /proc/loadavg format")
	}
	load1m, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return guestLoadAverage{}, fmt.Errorf("parse 1m load: %w", err)
	}
	load5m, err := strconv.ParseFloat(fields[1], 64)
	if err != nil {
		return guestLoadAverage{}, fmt.Errorf("parse 5m load: %w", err)
	}
	load15m, err := strconv.ParseFloat(fields[2], 64)
	if err != nil {
		return guestLoadAverage{}, fmt.Errorf("parse 15m load: %w", err)
	}
	return guestLoadAverage{
		Load1m:  load1m,
		Load5m:  load5m,
		Load15m: load15m,
	}, nil
}
