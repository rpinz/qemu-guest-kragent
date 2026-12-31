package commands

import "testing"

func TestHandleGuestSync(t *testing.T) {
	t.Parallel()

	result, err := dispatch(newTestService(t, nil), "guest-sync", `{"id":12}`)
	if err != nil {
		t.Fatalf("guest-sync: %v", err)
	}
	if result.Delimit {
		t.Fatal("Delimit = true, want false")
	}
	if got, want := result.Response, int64(12); got != want {
		t.Fatalf("response = %#v, want %d", got, want)
	}
}
