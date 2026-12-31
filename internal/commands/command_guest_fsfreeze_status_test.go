package commands

import "testing"

func TestHandleGuestFsfreezeStatus(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	for _, want := range []string{guestFsfreezeStatusThawed, guestFsfreezeStatusFrozen} {
		s.freezeStatus = want
		result, err := dispatch(s, "guest-fsfreeze-status", "")
		if err != nil {
			t.Fatalf("guest-fsfreeze-status: %v", err)
		}
		if got := result.Response; got != want {
			t.Fatalf("response = %#v, want %q", got, want)
		}
	}
}
