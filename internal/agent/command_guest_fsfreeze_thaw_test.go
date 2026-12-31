package agent

import (
	"errors"
	"testing"
)

func TestHandleGuestFsfreezeThaw(t *testing.T) {
	prev := fsfreezeThawFunc
	t.Cleanup(func() { fsfreezeThawFunc = prev })

	fsfreezeThawFunc = func() (int, error) { return 2, nil }
	state := &agentState{freezeStatus: guestFsfreezeStatusFrozen}

	result, err := handleGuestFsfreezeThaw(nil, state)
	if err != nil {
		t.Fatalf("handleGuestFsfreezeThaw: %v", err)
	}
	if got, want := result.Response, 2; got != want {
		t.Fatalf("response = %#v, want %d", got, want)
	}
	if got, want := state.freezeStatus, guestFsfreezeStatusThawed; got != want {
		t.Fatalf("freezeStatus = %q, want %q", got, want)
	}
}

func TestHandleGuestFsfreezeThawError(t *testing.T) {
	prev := fsfreezeThawFunc
	t.Cleanup(func() { fsfreezeThawFunc = prev })

	fsfreezeThawFunc = func() (int, error) { return 0, errors.New("boom") }
	state := &agentState{freezeStatus: guestFsfreezeStatusFrozen}

	_, err := handleGuestFsfreezeThaw(nil, state)
	if err == nil {
		t.Fatal("expected thaw error")
	}
	if got, want := state.freezeStatus, guestFsfreezeStatusFrozen; got != want {
		t.Fatalf("freezeStatus = %q, want %q", got, want)
	}
}
