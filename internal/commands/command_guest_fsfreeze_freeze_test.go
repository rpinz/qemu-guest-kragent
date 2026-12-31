package commands

import (
	"syscall"
	"testing"
)

func TestHandleGuestFsfreezeFreeze(t *testing.T) {
	t.Parallel()

	var freezer *fakeFreezer
	s := newTestService(t, func(env *Env) {
		fakeMounts(t, env, 3)
		freezer = newFakeFreezer(t, env)
	})

	result, err := dispatch(s, "guest-fsfreeze-freeze", "")
	if err != nil {
		t.Fatalf("guest-fsfreeze-freeze: %v", err)
	}
	if got, want := result.Response, 3; got != want {
		t.Fatalf("response = %#v, want %d", got, want)
	}
	if !s.Frozen() || freezer.frozenCount() != 3 {
		t.Fatalf("Frozen() = %v with %d frozen mounts, want true with 3", s.Frozen(), freezer.frozenCount())
	}
}

func TestHandleGuestFsfreezeFreezeError(t *testing.T) {
	t.Parallel()

	var freezer *fakeFreezer
	s := newTestService(t, func(env *Env) {
		mounts := fakeMounts(t, env, 2)
		freezer = newFakeFreezer(t, env)
		freezer.fail = func(path string, req uintptr) error {
			if path == mounts[0] && req == ioctlFIFREEZE {
				return syscall.EIO
			}
			return nil
		}
	})

	if _, err := dispatch(s, "guest-fsfreeze-freeze", ""); err == nil {
		t.Fatal("expected freeze error")
	}
	if s.Frozen() || freezer.frozenCount() != 0 {
		t.Fatalf("Frozen() = %v with %d frozen mounts, want a full rollback", s.Frozen(), freezer.frozenCount())
	}
}

func TestHandleGuestFsfreezeFreezeZeroCountKeepsStatus(t *testing.T) {
	t.Parallel()

	s := newTestService(t, func(env *Env) { writeMountTable(t, env.Paths.Mounts) })
	for _, status := range []string{guestFsfreezeStatusThawed, guestFsfreezeStatusFrozen} {
		s.freezeStatus = status
		// Call the handler directly: the dispatcher refuses it while frozen.
		result, err := s.handleGuestFsfreezeFreeze(nil)
		if err != nil {
			t.Fatalf("guest-fsfreeze-freeze: %v", err)
		}
		if got := result.Response; got != 0 {
			t.Fatalf("response = %#v, want 0", got)
		}
		if s.freezeStatus != status {
			t.Fatalf("freezeStatus = %q, want %q", s.freezeStatus, status)
		}
	}
}
