package agent

import (
	"errors"
	"testing"
)

func TestHandleGuestFsfreezeFreeze(t *testing.T) {
	prev := fsfreezeFreezeFunc
	t.Cleanup(func() { fsfreezeFreezeFunc = prev })

	fsfreezeFreezeFunc = func() (int, error) { return 3, nil }
	state := &agentState{freezeStatus: guestFsfreezeStatusThawed}

	result, err := handleGuestFsfreezeFreeze(nil, state)
	if err != nil {
		t.Fatalf("handleGuestFsfreezeFreeze: %v", err)
	}
	if got, want := result.Response, 3; got != want {
		t.Fatalf("response = %#v, want %d", got, want)
	}
	if got, want := state.freezeStatus, guestFsfreezeStatusFrozen; got != want {
		t.Fatalf("freezeStatus = %q, want %q", got, want)
	}
}

func TestHandleGuestFsfreezeFreezeError(t *testing.T) {
	prev := fsfreezeFreezeFunc
	t.Cleanup(func() { fsfreezeFreezeFunc = prev })

	fsfreezeFreezeFunc = func() (int, error) { return 0, errors.New("boom") }
	state := &agentState{freezeStatus: guestFsfreezeStatusThawed}

	_, err := handleGuestFsfreezeFreeze(nil, state)
	if err == nil {
		t.Fatal("expected freeze error")
	}
	if got, want := state.freezeStatus, guestFsfreezeStatusThawed; got != want {
		t.Fatalf("freezeStatus = %q, want %q", got, want)
	}
}

func TestHandleGuestFsfreezeFreezeZeroCountKeepsStatus(t *testing.T) {
	prev := fsfreezeFreezeFunc
	t.Cleanup(func() { fsfreezeFreezeFunc = prev })

	fsfreezeFreezeFunc = func() (int, error) { return 0, nil }
	state := &agentState{freezeStatus: guestFsfreezeStatusFrozen}

	result, err := handleGuestFsfreezeFreeze(nil, state)
	if err != nil {
		t.Fatalf("handleGuestFsfreezeFreeze: %v", err)
	}
	if got := result.Response; got != 0 {
		t.Fatalf("response = %#v, want 0", got)
	}
	if got, want := state.freezeStatus, guestFsfreezeStatusFrozen; got != want {
		t.Fatalf("freezeStatus = %q, want %q", got, want)
	}
}

func TestHandleGuestFsfreezeFreezeNilState(t *testing.T) {
	prev := fsfreezeFreezeFunc
	t.Cleanup(func() { fsfreezeFreezeFunc = prev })

	fsfreezeFreezeFunc = func() (int, error) { return 1, nil }
	result, err := handleGuestFsfreezeFreeze(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestFsfreezeFreeze: %v", err)
	}
	if got := result.Response; got != 1 {
		t.Fatalf("response = %#v, want 1", got)
	}
}
