package agent

import "testing"

func TestHandleGuestGetHostName(t *testing.T) {
	prev := guestHostNameFunc
	t.Cleanup(func() { guestHostNameFunc = prev })
	guestHostNameFunc = func() (string, error) { return "beanops.local", nil }

	result, err := handleGuestGetHostName(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestGetHostName: %v", err)
	}
	got, ok := result.Response.(guestHostName)
	if !ok {
		t.Fatalf("response type = %T, want guestHostName", result.Response)
	}
	if got.HostName != "beanops.local" {
		t.Fatalf("host-name = %q, want %q", got.HostName, "beanops.local")
	}
}
