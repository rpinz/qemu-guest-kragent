package commands

import (
	"syscall"
	"testing"
)

func TestHandleGuestFsfreezeThaw(t *testing.T) {
	t.Parallel()

	var freezer *fakeFreezer
	s := newTestService(t, func(env *Env) {
		fakeMounts(t, env, 2)
		freezer = newFakeFreezer(t, env)
	})
	if _, err := dispatch(s, "guest-fsfreeze-freeze", ""); err != nil {
		t.Fatal(err)
	}

	result, err := dispatch(s, "guest-fsfreeze-thaw", "")
	if err != nil {
		t.Fatalf("guest-fsfreeze-thaw: %v", err)
	}
	if got, want := result.Response, 2; got != want {
		t.Fatalf("response = %#v, want %d", got, want)
	}
	if s.Frozen() || freezer.frozenCount() != 0 {
		t.Fatalf("Frozen() = %v with %d frozen mounts, want everything thawed", s.Frozen(), freezer.frozenCount())
	}

	// Thawing again finds nothing to thaw.
	if result, err := dispatch(s, "guest-fsfreeze-thaw", ""); err != nil || result.Response != 0 {
		t.Fatalf("second thaw = (%#v, %v), want (0, nil)", result.Response, err)
	}
}

func TestHandleGuestFsfreezeThawError(t *testing.T) {
	t.Parallel()

	var freezer *fakeFreezer
	s := newTestService(t, func(env *Env) {
		fakeMounts(t, env, 1)
		freezer = newFakeFreezer(t, env)
	})
	if _, err := dispatch(s, "guest-fsfreeze-freeze", ""); err != nil {
		t.Fatal(err)
	}
	freezer.fail = func(string, uintptr) error { return syscall.EIO }

	if _, err := dispatch(s, "guest-fsfreeze-thaw", ""); err == nil {
		t.Fatal("expected thaw error")
	}
	if !s.Frozen() {
		t.Fatal("Frozen() = false after a failed thaw, want true")
	}
}
