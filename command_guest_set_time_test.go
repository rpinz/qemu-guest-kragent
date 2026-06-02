package main

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestHandleGuestSetTimeUsesProvidedTime(t *testing.T) {
	prevNow := guestSetTimeNow
	prevSet := guestSetRealtimeClock
	t.Cleanup(func() {
		guestSetTimeNow = prevNow
		guestSetRealtimeClock = prevSet
	})

	var calledWith int64
	guestSetTimeNow = func() time.Time { return time.Unix(10, 20).UTC() }
	guestSetRealtimeClock = func(nanos int64) error {
		calledWith = nanos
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
}

func TestHandleGuestSetTimeUsesCurrentTimeWhenMissing(t *testing.T) {
	prevNow := guestSetTimeNow
	prevSet := guestSetRealtimeClock
	t.Cleanup(func() {
		guestSetTimeNow = prevNow
		guestSetRealtimeClock = prevSet
	})

	now := time.Unix(88, 99).UTC()
	guestSetTimeNow = func() time.Time { return now }

	var calledWith int64
	guestSetRealtimeClock = func(nanos int64) error {
		calledWith = nanos
		return nil
	}

	_, err := handleGuestSetTime(json.RawMessage(`{}`), nil)
	if err != nil {
		t.Fatalf("handleGuestSetTime: %v", err)
	}
	if got, want := calledWith, now.UnixNano(); got != want {
		t.Fatalf("set time argument = %d, want %d", got, want)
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
