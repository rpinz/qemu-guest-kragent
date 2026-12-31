package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type guestLoadAverage struct {
	Load1m  float64 `json:"load1m"`
	Load5m  float64 `json:"load5m"`
	Load15m float64 `json:"load15m"`
}

var guestLoadProvider = getGuestLoadAverage
var guestLoadavgPath = "/proc/loadavg"
var guestLoadReadFile = os.ReadFile

func guestGetLoadCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-get-load",
		Handle: handleGuestGetLoad,
	}
}

func handleGuestGetLoad(_ json.RawMessage, _ *agentState) (commandResult, error) {
	load, err := guestLoadProvider()
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: load}, nil
}

func getGuestLoadAverage() (guestLoadAverage, error) {
	b, err := guestLoadReadFile(guestLoadavgPath)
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
