package commands

import (
	"syscall"
	"testing"
)

func TestHandleGuestFsfreezeFreezeList(t *testing.T) {
	t.Parallel()

	var mounts []string
	var freezer *fakeFreezer
	s := newTestService(t, func(env *Env) {
		mounts = fakeMounts(t, env, 3)
		freezer = newFakeFreezer(t, env)
	})

	result, err := dispatch(s, "guest-fsfreeze-freeze-list",
		`{"mountpoints":["`+mounts[0]+`","`+mounts[2]+`","/not-mounted"]}`)
	if err != nil {
		t.Fatalf("guest-fsfreeze-freeze-list: %v", err)
	}
	if got, want := result.Response, 2; got != want {
		t.Fatalf("response = %#v, want %d", got, want)
	}
	if !freezer.frozen[mounts[0]] || freezer.frozen[mounts[1]] || !freezer.frozen[mounts[2]] {
		t.Fatalf("frozen = %v, want only the listed mounts", freezer.frozen)
	}
	if !s.Frozen() {
		t.Fatal("Frozen() = false, want true")
	}
}

func TestHandleGuestFsfreezeFreezeListOmittedAndEmpty(t *testing.T) {
	t.Parallel()

	s := newTestService(t, func(env *Env) {
		fakeMounts(t, env, 2)
		newFakeFreezer(t, env)
	})

	// An explicit empty list freezes nothing and leaves the status alone.
	result, err := dispatch(s, "guest-fsfreeze-freeze-list", `{"mountpoints":[]}`)
	if err != nil || result.Response != 0 || s.Frozen() {
		t.Fatalf("empty list = (%#v, %v), Frozen() = %v; want (0, nil), false", result.Response, err, s.Frozen())
	}
	// Omitting the list freezes everything.
	result, err = dispatch(s, "guest-fsfreeze-freeze-list", "")
	if err != nil || result.Response != 2 || !s.Frozen() {
		t.Fatalf("omitted list = (%#v, %v), Frozen() = %v; want (2, nil), true", result.Response, err, s.Frozen())
	}
}

func TestHandleGuestFsfreezeFreezeListErrors(t *testing.T) {
	t.Parallel()

	if _, err := dispatch(newTestService(t, nil), "guest-fsfreeze-freeze-list", ""); err == nil {
		t.Fatal("expected missing mount table error")
	}

	s := newTestService(t, func(env *Env) {
		fakeMounts(t, env, 1)
		newFakeFreezer(t, env).fail = func(string, uintptr) error { return syscall.EIO }
	})
	if _, err := dispatch(s, "guest-fsfreeze-freeze-list", `{`); err == nil {
		t.Fatal("expected invalid args error")
	}
	if _, err := dispatch(s, "guest-fsfreeze-freeze-list", ""); err == nil {
		t.Fatal("expected freeze error")
	}
	if s.Frozen() {
		t.Fatal("Frozen() = true after a failed freeze")
	}
}
