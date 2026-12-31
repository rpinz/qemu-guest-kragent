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

func TestFreezeRollbackFailureLeavesCommandsGatedUntilThaw(t *testing.T) {
	t.Parallel()

	for _, command := range []string{"guest-fsfreeze-freeze", "guest-fsfreeze-freeze-list"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			var freezer *fakeFreezer
			s := newTestService(t, func(env *Env) {
				mounts := fakeMounts(t, env, 2)
				freezer = newFakeFreezer(t, env)
				freezer.fail = func(path string, req uintptr) error {
					if path == mounts[0] && req == ioctlFIFREEZE || path == mounts[1] && req == ioctlFITHAW {
						return syscall.EIO
					}
					return nil
				}
			})
			if _, err := dispatch(s, command, ""); err == nil || freezer.frozenCount() != 1 {
				t.Fatalf("%s = %v, still-frozen mounts = %d", command, err, freezer.frozenCount())
			}
			status, err := dispatch(s, "guest-fsfreeze-status", "")
			if err != nil || status.Response != "frozen" {
				t.Fatalf("freeze status = %v, %v; want frozen", status.Response, err)
			}
			if _, err := dispatch(s, "guest-get-time", ""); err == nil {
				t.Fatal("guest-get-time remained enabled")
			}
			if _, err := dispatch(s, "guest-fsfreeze-thaw", ""); err == nil || !s.Frozen() {
				t.Fatalf("failed thaw = %v, frozen = %v", err, s.Frozen())
			}
			freezer.fail = nil
			result, err := dispatch(s, "guest-fsfreeze-thaw", "")
			if err != nil || result.Response != 1 || s.Frozen() {
				t.Fatalf("retry thaw = %v, %v; frozen = %v", result.Response, err, s.Frozen())
			}
		})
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
