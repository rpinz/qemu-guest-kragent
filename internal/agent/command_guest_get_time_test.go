package agent

import (
	"testing"
	"time"
)

func TestHandleGuestGetTime(t *testing.T) {
	prev := guestGetTimeNow
	t.Cleanup(func() { guestGetTimeNow = prev })
	want := time.Unix(1700000000, 123456789).UTC()
	guestGetTimeNow = func() time.Time { return want }

	result, err := handleGuestGetTime(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestGetTime: %v", err)
	}
	if got, ok := result.Response.(int64); !ok || got != want.UnixNano() {
		t.Fatalf("response = %#v, want %d", result.Response, want.UnixNano())
	}
}
