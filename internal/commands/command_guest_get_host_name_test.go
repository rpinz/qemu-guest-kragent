package commands

import (
	"errors"
	"testing"
)

func TestHandleGuestGetHostName(t *testing.T) {
	t.Parallel()

	s := newTestService(t, func(env *Env) {
		env.Hostname = func() (string, error) { return "beanops.local", nil }
	})
	result, err := dispatch(s, "guest-get-host-name", "")
	if err != nil {
		t.Fatalf("guest-get-host-name: %v", err)
	}
	got, ok := result.Response.(guestHostName)
	if !ok {
		t.Fatalf("response type = %T, want guestHostName", result.Response)
	}
	if got.HostName != "beanops.local" {
		t.Fatalf("host-name = %q, want %q", got.HostName, "beanops.local")
	}
}

func TestHandleGuestGetHostNameError(t *testing.T) {
	t.Parallel()

	s := newTestService(t, func(env *Env) {
		env.Hostname = func() (string, error) { return "", errors.New("boom") }
	})
	if _, err := dispatch(s, "guest-get-host-name", ""); err == nil {
		t.Fatal("expected hostname error")
	}
}
