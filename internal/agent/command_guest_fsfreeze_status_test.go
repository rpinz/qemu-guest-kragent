package agent

import "testing"

func TestHandleGuestFsfreezeStatus(t *testing.T) {
	t.Parallel()

	state := &agentState{freezeStatus: guestFsfreezeStatusFrozen}
	result, err := handleGuestFsfreezeStatus(nil, state)
	if err != nil {
		t.Fatalf("handleGuestFsfreezeStatus: %v", err)
	}
	if got, want := result.Response, guestFsfreezeStatusFrozen; got != want {
		t.Fatalf("response = %#v, want %q", got, want)
	}
}
