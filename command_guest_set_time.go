package main

import (
	"encoding/json"
	"time"

	"golang.org/x/sys/unix"
)

type setTimeArgs struct {
	Time *int64 `json:"time,omitempty"`
}

var guestSetTimeNow = time.Now
var guestSetRealtimeClock = setRealtimeClock
var guestSettimeofday = unix.Settimeofday

func guestSetTimeCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-set-time",
		Handle: handleGuestSetTime,
	}
}

func handleGuestSetTime(raw json.RawMessage, _ *agentState) (commandResult, error) {
	var args setTimeArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}

	target := guestSetTimeNow().UTC().UnixNano()
	if args.Time != nil {
		target = *args.Time
	}
	if err := guestSetRealtimeClock(target); err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: struct{}{}}, nil
}

func setRealtimeClock(nanos int64) error {
	tv := unix.NsecToTimeval(nanos)
	return guestSettimeofday(&tv)
}
