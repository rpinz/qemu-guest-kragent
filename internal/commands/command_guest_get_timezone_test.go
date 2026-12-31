package commands

import (
	"testing"
	"time"
)

func TestHandleGuestGetTimezone(t *testing.T) {
	t.Parallel()

	fixed := time.FixedZone("RBMG", -4*60*60)
	s := newTestService(t, func(env *Env) {
		env.Now = func() time.Time { return time.Date(2026, time.June, 2, 0, 0, 0, 0, fixed) }
	})
	result, err := dispatch(s, "guest-get-timezone", "")
	if err != nil {
		t.Fatalf("guest-get-timezone: %v", err)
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
