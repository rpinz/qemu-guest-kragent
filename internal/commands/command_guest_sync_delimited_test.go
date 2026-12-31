package commands

import "testing"

func TestHandleGuestSyncDelimited(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	result, err := dispatch(s, "guest-sync-delimited", `{"id":7}`)
	if err != nil {
		t.Fatalf("guest-sync-delimited: %v", err)
	}
	if !result.Delimit {
		t.Fatal("Delimit = false, want true")
	}
	if got, want := result.Response, int64(7); got != want {
		t.Fatalf("response = %#v, want %d", got, want)
	}
	if _, err := dispatch(s, "guest-sync-delimited", `{`); err == nil {
		t.Fatal("expected parse error")
	}
}
