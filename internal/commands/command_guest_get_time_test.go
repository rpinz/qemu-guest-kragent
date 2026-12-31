package commands

import (
	"testing"
	"time"
)

func TestHandleGuestGetTime(t *testing.T) {
	t.Parallel()

	want := time.Unix(1700000000, 123456789).UTC()
	s := newTestService(t, func(env *Env) { env.Now = func() time.Time { return want } })
	result, err := dispatch(s, "guest-get-time", "")
	if err != nil {
		t.Fatalf("guest-get-time: %v", err)
	}
	if got, ok := result.Response.(int64); !ok || got != want.UnixNano() {
		t.Fatalf("response = %#v, want %d", result.Response, want.UnixNano())
	}
}
