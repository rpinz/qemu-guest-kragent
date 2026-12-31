package commands

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestHandleGuestSetTimeUsesProvidedTime(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	var calledWith int64
	now := time.Unix(10, 20).UTC()
	s.env.Now = func() time.Time { return now }
	s.env.Settimeofday = func(tv *unix.Timeval) error {
		calledWith = tv.Nano()
		return nil
	}
	var rtcTime time.Time
	s.env.WriteRTC = func(got time.Time) error {
		rtcTime = got
		return nil
	}

	result, err := s.handleGuestSetTime(json.RawMessage(`{"time":123000}`))
	if err != nil {
		t.Fatalf("handleGuestSetTime: %v", err)
	}
	if _, ok := result.Response.(struct{}); !ok {
		t.Fatalf("response type = %T, want struct{}", result.Response)
	}
	if got, want := calledWith, int64(123000); got != want {
		t.Fatalf("set time argument = %d, want %d", got, want)
	}
	if !rtcTime.Equal(now) {
		t.Fatalf("RTC time = %v, want %v", rtcTime, now)
	}
}

func TestHandleGuestSetTimeUsesRTCWhenMissing(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	rtcTime := time.Unix(77, 66000).UTC()
	s.env.ReadRTC = func() (int64, error) { return rtcTime.UnixNano(), nil }

	var calledWith int64
	s.env.Settimeofday = func(tv *unix.Timeval) error {
		calledWith = tv.Nano()
		return nil
	}

	_, err := s.handleGuestSetTime(json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("handleGuestSetTime: %v", err)
	}
	if got, want := calledWith, rtcTime.UnixNano(); got != want {
		t.Fatalf("set time argument = %d, want %d", got, want)
	}
}

func TestHandleGuestSetTimePropagatesRTCReadError(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	s.env.ReadRTC = func() (int64, error) { return 0, errors.New("RTC unavailable") }
	setCalled := false
	s.env.Settimeofday = func(*unix.Timeval) error {
		setCalled = true
		return nil
	}

	if _, err := s.handleGuestSetTime(json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected RTC read error")
	}
	if setCalled {
		t.Fatal("system time should not be set when RTC read fails")
	}
}

func TestHandleGuestSetTimePropagatesRTCWriteError(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	s.env.Now = func() time.Time { return time.Unix(1, 0).UTC() }
	s.env.Settimeofday = func(*unix.Timeval) error { return nil }
	s.env.WriteRTC = func(time.Time) error { return errors.New("RTC write failed") }

	if _, err := s.handleGuestSetTime(json.RawMessage(`{"time":123000}`)); err == nil {
		t.Fatal("expected RTC write error")
	}
}

func TestHandleGuestSetTimeRejectsInvalidArgs(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	if _, err := s.handleGuestSetTime([]byte(`{`)); err == nil {
		t.Fatal("expected invalid argument error")
	}
}

func TestHandleGuestSetTimeRealtimeClockError(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)

	s.env.Now = func() time.Time { return time.Unix(1, 0).UTC() }
	s.env.Settimeofday = func(*unix.Timeval) error { return errors.New("clock failed") }

	if _, err := s.handleGuestSetTime(json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected realtime clock error")
	}
}

func TestRTCTimeFor(t *testing.T) {
	t.Parallel()

	rtc, err := rtcTimeFor(time.Date(2026, time.December, 31, 23, 59, 58, 0, time.FixedZone("EST", -5*3600)))
	if err != nil {
		t.Fatalf("rtcTimeFor: %v", err)
	}
	if rtc.Year != 127 || rtc.Mon != 0 || rtc.Mday != 1 || rtc.Hour != 4 || rtc.Min != 59 || rtc.Sec != 58 {
		t.Fatalf("rtc = %+v, want 2027-01-01T04:59:58Z in RTC encoding", *rtc)
	}

	if strconv.IntSize == 64 {
		year := int64(math.MaxInt32) + 1900 + 1
		if _, err := rtcTimeFor(time.Date(int(year), time.January, 1, 0, 0, 0, 0, time.UTC)); err == nil {
			t.Fatal("expected out-of-range year error")
		}
	}
}

func TestSetRealtimeClock(t *testing.T) {
	t.Parallel()

	var got unix.Timeval
	s := newTestService(t, func(env *Env) {
		env.Settimeofday = func(tv *unix.Timeval) error {
			got = *tv
			return nil
		}
	})
	if err := s.setRealtimeClock(2_500_000_000); err != nil {
		t.Fatalf("setRealtimeClock: %v", err)
	}
	if got.Sec != 2 || got.Usec != 500000 {
		t.Fatalf("timeval = %+v, want sec=2 usec=500000", got)
	}
}

func TestSetRealtimeClockValidatesRangeBeforeSyscall(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	for _, nanos := range []int64{-1, time.Date(2070, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano(), math.MaxInt64} {
		if err := s.setRealtimeClock(nanos); err == nil {
			t.Errorf("setRealtimeClock(%d) accepted out-of-range time", nanos)
		}
	}
	if strconv.IntSize == 32 {
		if err := s.setRealtimeClock((int64(math.MaxInt32) + 1) * int64(time.Second)); err == nil {
			t.Error("setRealtimeClock accepted seconds that overflow the 32-bit time ABI")
		}
	}
	var got unix.Timeval
	s.env.Settimeofday = func(tv *unix.Timeval) error { got = *tv; return nil }
	if err := s.setRealtimeClock(int64(math.MaxInt32)*int64(time.Second) + 999_999_999); err != nil {
		t.Fatal(err)
	}
	if got.Sec != math.MaxInt32 || got.Usec != 999999 {
		t.Fatalf("timeval = %+v, want last microsecond before the 32-bit limit", got)
	}
}
