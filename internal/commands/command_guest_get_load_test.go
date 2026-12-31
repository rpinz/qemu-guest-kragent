package commands

import "testing"

func TestHandleGuestGetLoad(t *testing.T) {
	t.Parallel()

	var path string
	s := newTestService(t, func(env *Env) { path = env.Paths.ProcLoadavg })
	if _, err := dispatch(s, "guest-get-load", ""); err == nil {
		t.Fatal("expected missing /proc/loadavg error")
	}

	writeTestFile(t, path, "1.50 0.50 0.25 1/123 456")
	result, err := dispatch(s, "guest-get-load", "")
	if err != nil {
		t.Fatalf("guest-get-load: %v", err)
	}
	load, ok := result.Response.(guestLoadAverage)
	if !ok {
		t.Fatalf("response type = %T, want guestLoadAverage", result.Response)
	}
	if load != (guestLoadAverage{Load1m: 1.5, Load5m: 0.5, Load15m: 0.25}) {
		t.Fatalf("load = %#v", load)
	}

	for _, bad := range []string{"1.00 2.00", "a 2.0 3.0", "1.0 nope 3.0", "1.0 2.0 nope"} {
		writeTestFile(t, path, bad)
		if _, err := dispatch(s, "guest-get-load", ""); err == nil {
			t.Errorf("loadavg %q: expected error", bad)
		}
	}
}
