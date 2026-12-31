package agent

import (
	"errors"
	"testing"
)

func TestHandleGuestFsfreezeFreezeList(t *testing.T) {
	prev := fsfreezeFreezeListFunc
	t.Cleanup(func() { fsfreezeFreezeListFunc = prev })

	var gotMounts []string
	fsfreezeFreezeListFunc = func(mountpoints []string) (int, error) {
		gotMounts = append([]string(nil), mountpoints...)
		return 1, nil
	}
	state := &agentState{freezeStatus: guestFsfreezeStatusThawed}

	result, err := handleGuestFsfreezeFreezeList([]byte(`{"mountpoints":["/","/var"]}`), state)
	if err != nil {
		t.Fatalf("handleGuestFsfreezeFreezeList: %v", err)
	}
	if got, want := result.Response, 1; got != want {
		t.Fatalf("response = %#v, want %d", got, want)
	}
	if len(gotMounts) != 2 || gotMounts[0] != "/" || gotMounts[1] != "/var" {
		t.Fatalf("mountpoints = %#v, want [/, /var]", gotMounts)
	}
	if state.freezeStatus != guestFsfreezeStatusFrozen {
		t.Fatalf("freezeStatus = %q, want %q", state.freezeStatus, guestFsfreezeStatusFrozen)
	}
}

func TestHandleGuestFsfreezeFreezeListError(t *testing.T) {
	prev := fsfreezeFreezeListFunc
	t.Cleanup(func() { fsfreezeFreezeListFunc = prev })

	fsfreezeFreezeListFunc = func(_ []string) (int, error) { return 0, errors.New("boom") }
	state := &agentState{freezeStatus: guestFsfreezeStatusThawed}

	_, err := handleGuestFsfreezeFreezeList(nil, state)
	if err == nil {
		t.Fatal("expected freeze-list error")
	}
}

func TestHandleGuestFsfreezeFreezeListInvalidArgs(t *testing.T) {
	state := &agentState{freezeStatus: guestFsfreezeStatusThawed}
	if _, err := handleGuestFsfreezeFreezeList([]byte(`{`), state); err == nil {
		t.Fatal("expected invalid args error")
	}
}

func TestHandleGuestFsfreezeFreezeListZeroCountKeepsStatus(t *testing.T) {
	prev := fsfreezeFreezeListFunc
	t.Cleanup(func() { fsfreezeFreezeListFunc = prev })

	fsfreezeFreezeListFunc = func(_ []string) (int, error) { return 0, nil }
	state := &agentState{freezeStatus: guestFsfreezeStatusFrozen}

	result, err := handleGuestFsfreezeFreezeList([]byte(`{"mountpoints":[]}`), state)
	if err != nil {
		t.Fatalf("handleGuestFsfreezeFreezeList: %v", err)
	}
	if got := result.Response; got != 0 {
		t.Fatalf("response = %#v, want 0", got)
	}
	if got, want := state.freezeStatus, guestFsfreezeStatusFrozen; got != want {
		t.Fatalf("freezeStatus = %q, want %q", got, want)
	}
}

func TestHandleGuestFsfreezeFreezeListNilState(t *testing.T) {
	prev := fsfreezeFreezeListFunc
	t.Cleanup(func() { fsfreezeFreezeListFunc = prev })

	fsfreezeFreezeListFunc = func(_ []string) (int, error) { return 1, nil }
	result, err := handleGuestFsfreezeFreezeList([]byte(`{"mountpoints":["/"]}`), nil)
	if err != nil {
		t.Fatalf("handleGuestFsfreezeFreezeList: %v", err)
	}
	if got := result.Response; got != 1 {
		t.Fatalf("response = %#v, want 1", got)
	}
}
