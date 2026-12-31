package agent

import (
	"encoding/json"
	"fmt"
	"math"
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
	rtc, err := rtcTimeFor(now)
	if err != nil {
		return err
	}
	f, err := os.OpenFile("/dev/rtc", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return unix.IoctlSetRTCTime(int(f.Fd()), rtc)
}

func rtcTimeFor(now time.Time) (*unix.RTCTime, error) {
	now = now.UTC()
	var rtc unix.RTCTime
	fields := []struct {
		dst *int32
		val int
	}{
		{&rtc.Sec, now.Second()},
		{&rtc.Min, now.Minute()},
		{&rtc.Hour, now.Hour()},
		{&rtc.Mday, now.Day()},
		{&rtc.Mon, int(now.Month()) - 1},
		{&rtc.Year, now.Year() - 1900},
	}
	for _, f := range fields {
		v, err := toInt32(f.val)
		if err != nil {
			return nil, fmt.Errorf("time %s is outside the RTC range: %w", now.Format(time.RFC3339), err)
		}
		*f.dst = v
	}
	return &rtc, nil
}

func toInt32(v int) (int32, error) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, fmt.Errorf("%d overflows int32", v)
	}
	return int32(v), nil
}
