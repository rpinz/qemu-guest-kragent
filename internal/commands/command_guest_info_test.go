package commands

import "testing"

func TestHandleGuestInfo(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	result, err := s.handleGuestInfo(nil)
	if err != nil {
		t.Fatalf("handleGuestInfo: %v", err)
	}

	info, ok := result.Response.(guestInfo)
	if !ok {
		t.Fatalf("response type = %T, want guestInfo", result.Response)
	}
	if got, want := info.Version, testVersion; got != want {
		t.Fatalf("version = %q, want %q", got, want)
	}
	if len(info.SupportedCommands) == 0 {
		t.Fatal("supported commands must not be empty")
	}
}
