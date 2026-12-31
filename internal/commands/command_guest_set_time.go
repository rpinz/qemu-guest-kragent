package commands

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"

	"golang.org/x/sys/unix"
)

type setTimeArgs struct {
	Time *int64 `json:"time,omitempty"`
}

func (s *Service) guestSetTimeCommand() qga.Command {
	return qga.Command{
		Name:        "guest-set-time",
		Handle:      s.handleGuestSetTime,
		AcceptsArgs: true,
	}
}

func (s *Service) handleGuestSetTime(raw json.RawMessage) (qga.Result, error) {
	var args setTimeArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}

	var target int64
	if args.Time == nil {
		var err error
		target, err = s.env.ReadRTC()
		if err != nil {
			return qga.Result{}, err
		}
	} else {
		target = *args.Time
	}
	if err := s.setRealtimeClock(target); err != nil {
		return qga.Result{}, err
	}
	if args.Time != nil {
		if err := s.env.WriteRTC(s.env.Now().UTC()); err != nil {
			return qga.Result{}, err
		}
	}
	return qga.Result{Response: struct{}{}}, nil
}

func (s *Service) setRealtimeClock(nanos int64) error {
	if nanos < 0 || nanos >= time.Date(2070, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano() {
		return fmt.Errorf("time %d is outside the supported range", nanos)
	}
	// Truncate to microseconds, as QEMU does, without carrying into the next second.
	nanos -= nanos % int64(time.Microsecond)
	tv := unix.NsecToTimeval(nanos)
	if sec, _ := tv.Unix(); sec != nanos/int64(time.Second) {
		return fmt.Errorf("time %d cannot be represented on this guest", nanos)
	}
	return s.env.Settimeofday(&tv)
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
