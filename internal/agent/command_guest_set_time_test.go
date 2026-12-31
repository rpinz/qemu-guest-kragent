package agent

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"testing"
	"time"
)

func TestHandleGuestSetTimeUsesProvidedTime(t *testing.T) {
	prevNow := guestSetTimeNow
	prevSet := guestSetRealtimeClock
	prevWriteRTC := guestWriteRTC
	t.Cleanup(func() {
		guestSetTimeNow = prevNow
		guestSetRealtimeClock = prevSet
		guestWriteRTC = prevWriteRTC
	})

	var calledWith int64
	now := time.Unix(10, 20).UTC()
	guestSetTimeNow = func() time.Time { return now }
	guestSetRealtimeClock = func(nanos int64) error {
		calledWith = nanos
		return nil
	}
	var rtcTime time.Time
	guestWriteRTC = func(got time.Time) error {
		rtcTime = got
		return nil
	}

	result, err := handleGuestSetTime(json.RawMessage(`{"time":123}`), nil)
	if err != nil {
		t.Fatalf("handleGuestSetTime: %v", err)
	}
	if _, ok := result.Response.(struct{}); !ok {
		t.Fatalf("response type = %T, want struct{}", result.Response)
	}
	if got, want := calledWith, int64(123); got != want {
		t.Fatalf("set time argument = %d, want %d", got, want)
	}
	if !rtcTime.Equal(now) {
		t.Fatalf("RTC time = %v, want %v", rtcTime, now)
	}
}

func TestHandleGuestSetTimeUsesRTCWhenMissing(t *testing.T) {
	prevNow := guestSetTimeNow
	prevSet := guestSetRealtimeClock
	prevReadRTC := guestReadRTC
	prevWriteRTC := guestWriteRTC
	t.Cleanup(func() {
		guestSetTimeNow = prevNow
		guestSetRealtimeClock = prevSet
		guestReadRTC = prevReadRTC
		guestWriteRTC = prevWriteRTC
	})

	now := time.Unix(88, 99).UTC()
	rtcTime := time.Unix(77, 66).UTC()
	guestSetTimeNow = func() time.Time { return now }
	guestReadRTC = func() (int64, error) { return rtcTime.UnixNano(), nil }

	var calledWith int64
	guestSetRealtimeClock = func(nanos int64) error {
		calledWith = nanos
		return nil
	}
	var writtenRTC time.Time
	guestWriteRTC = func(got time.Time) error {
		writtenRTC = got
		return nil
	}

	_, err := handleGuestSetTime(json.RawMessage(`{}`), nil)
	if err != nil {
		t.Fatalf("handleGuestSetTime: %v", err)
	}
	if got, want := calledWith, rtcTime.UnixNano(); got != want {
		t.Fatalf("set time argument = %d, want %d", got, want)
	}
	if !writtenRTC.Equal(now) {
		t.Fatalf("RTC time = %v, want %v", writtenRTC, now)
	}
}

func TestHandleGuestSetTimePropagatesRTCReadError(t *testing.T) {
	prevReadRTC := guestReadRTC
	prevSet := guestSetRealtimeClock
	t.Cleanup(func() {
		guestReadRTC = prevReadRTC
		guestSetRealtimeClock = prevSet
	})

	guestReadRTC = func() (int64, error) { return 0, errors.New("RTC unavailable") }
	setCalled := false
	guestSetRealtimeClock = func(int64) error {
		setCalled = true
		return nil
	}

	if _, err := handleGuestSetTime(json.RawMessage(`{}`), nil); err == nil {
		t.Fatal("expected RTC read error")
	}
	if setCalled {
		t.Fatal("system time should not be set when RTC read fails")
	}
}

func TestHandleGuestSetTimePropagatesRTCWriteError(t *testing.T) {
	prevNow := guestSetTimeNow
	prevSet := guestSetRealtimeClock
	prevWriteRTC := guestWriteRTC
	t.Cleanup(func() {
		guestSetTimeNow = prevNow
		guestSetRealtimeClock = prevSet
		guestWriteRTC = prevWriteRTC
	})

	guestSetTimeNow = func() time.Time { return time.Unix(1, 0).UTC() }
	guestSetRealtimeClock = func(int64) error { return nil }
	guestWriteRTC = func(time.Time) error { return errors.New("RTC write failed") }

	if _, err := handleGuestSetTime(json.RawMessage(`{"time":123}`), nil); err == nil {
		t.Fatal("expected RTC write error")
	}
}

func TestHandleGuestSetTimeRejectsInvalidArgs(t *testing.T) {
	if _, err := handleGuestSetTime([]byte(`{`), nil); err == nil {
		t.Fatal("expected invalid argument error")
	}
}

func TestHandleGuestSetTimeRealtimeClockError(t *testing.T) {
	prevNow := guestSetTimeNow
	prevSet := guestSetRealtimeClock
	t.Cleanup(func() {
		guestSetTimeNow = prevNow
		guestSetRealtimeClock = prevSet
	})

	guestSetTimeNow = func() time.Time { return time.Unix(1, 0).UTC() }
	guestSetRealtimeClock = func(int64) error { return errors.New("clock failed") }

	if _, err := handleGuestSetTime(json.RawMessage(`{}`), nil); err == nil {
		t.Fatal("expected realtime clock error")
	}
}

func TestRTCTimeFor(t *testing.T) {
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
