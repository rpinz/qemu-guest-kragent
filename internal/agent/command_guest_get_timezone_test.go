package agent

import (
	"testing"
	"time"
)

func TestHandleGuestGetTimezone(t *testing.T) {
	prev := guestTimezoneNow
	t.Cleanup(func() { guestTimezoneNow = prev })
	fixed := time.FixedZone("RBMG", -4*60*60)
	guestTimezoneNow = func() time.Time {
		return time.Date(2026, time.June, 2, 0, 0, 0, 0, fixed)
	}

	result, err := handleGuestGetTimezone(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestGetTimezone: %v", err)
	}
	got, ok := result.Response.(guestTimezone)
	if !ok {
		t.Fatalf("response type = %T, want guestTimezone", result.Response)
	}
	if got.Zone != "RBMG" {
		t.Fatalf("zone = %q, want %q", got.Zone, "RBMG")
	}
	if got.Offset != -4*60*60 {
		t.Fatalf("offset = %d, want %d", got.Offset, -4*60*60)
	}
}
