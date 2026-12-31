package main

import (
	"encoding/json"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

type setTimeArgs struct {
	Time *int64 `json:"time,omitempty"`
}

var guestSetTimeNow = time.Now
var guestSetRealtimeClock = setRealtimeClock
var guestSettimeofday = unix.Settimeofday
var guestReadRTC = readHardwareClock
var guestWriteRTC = writeHardwareClock

func guestSetTimeCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-set-time",
		Handle:      handleGuestSetTime,
		AcceptsArgs: true,
	}
}

func handleGuestSetTime(raw json.RawMessage, _ *agentState) (commandResult, error) {
	var args setTimeArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}

	var target int64
	if args.Time == nil {
		var err error
		target, err = guestReadRTC()
		if err != nil {
			return commandResult{}, err
		}
	} else {
		target = *args.Time
	}
	if err := guestSetRealtimeClock(target); err != nil {
		return commandResult{}, err
	}
	if err := guestWriteRTC(guestSetTimeNow().UTC()); err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: struct{}{}}, nil
}

func setRealtimeClock(nanos int64) error {
	tv := unix.NsecToTimeval(nanos)
	return guestSettimeofday(&tv)
}

func readHardwareClock() (int64, error) {
	f, err := os.Open("/dev/rtc")
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()

	rtc, err := unix.IoctlGetRTCTime(int(f.Fd()))
	if err != nil {
		return 0, err
	}
	return time.Date(
		int(rtc.Year)+1900,
		time.Month(rtc.Mon)+1,
		int(rtc.Mday),
		int(rtc.Hour),
		int(rtc.Min),
		int(rtc.Sec),
		0,
		time.UTC,
	).UnixNano(), nil
}

func writeHardwareClock(now time.Time) error {
	f, err := os.OpenFile("/dev/rtc", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	now = now.UTC()
	return unix.IoctlSetRTCTime(int(f.Fd()), &unix.RTCTime{
		Sec:  int32(now.Second()),
		Min:  int32(now.Minute()),
		Hour: int32(now.Hour()),
		Mday: int32(now.Day()),
		Mon:  int32(now.Month()) - 1,
		Year: int32(now.Year()) - 1900,
	})
}
