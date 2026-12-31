package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHandleGuestGetLoad(t *testing.T) {
	prev := guestLoadProvider
	t.Cleanup(func() { guestLoadProvider = prev })

	guestLoadProvider = func() (guestLoadAverage, error) {
		return guestLoadAverage{
			Load1m:  1.5,
			Load5m:  0.5,
			Load15m: 0.25,
		}, nil
	}

	result, err := handleGuestGetLoad(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestGetLoad: %v", err)
	}
	load, ok := result.Response.(guestLoadAverage)
	if !ok {
		t.Fatalf("response type = %T, want guestLoadAverage", result.Response)
	}
	if load.Load1m != 1.5 {
		t.Fatalf("load1m = %f, want 1.5", load.Load1m)
	}
}

func TestGetGuestLoadAverageParseFieldErrors(t *testing.T) {
	prevPath := guestLoadavgPath
	prevRead := guestLoadReadFile
	t.Cleanup(func() {
		guestLoadavgPath = prevPath
		guestLoadReadFile = prevRead
	})

	path := filepath.Join(t.TempDir(), "loadavg")
	guestLoadavgPath = path
	guestLoadReadFile = os.ReadFile

	if err := os.WriteFile(path, []byte("1.0 nope 3.0"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := getGuestLoadAverage(); err == nil {
		t.Fatal("expected parse 5m load error")
	}
	if err := os.WriteFile(path, []byte("1.0 2.0 nope"), 0o644); err != nil {
		t.Fatalf("WriteFile second: %v", err)
	}
	if _, err := getGuestLoadAverage(); err == nil {
		t.Fatal("expected parse 15m load error")
	}
}
