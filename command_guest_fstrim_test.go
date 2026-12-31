package main

import (
	"errors"
	"testing"
)

func TestHandleGuestFstrim(t *testing.T) {
	prev := guestFstrimFunc
	t.Cleanup(func() { guestFstrimFunc = prev })

	guestFstrimFunc = func(minimum int64) (guestFilesystemTrimResponse, error) {
		return guestFilesystemTrimResponse{
			Paths: []guestFilesystemTrimResult{
				{Path: "/", Minimum: int64Ptr(minimum), Trimmed: int64Ptr(1024)},
			},
		}, nil
	}

	result, err := handleGuestFstrim([]byte(`{"minimum":4096}`), nil)
	if err != nil {
		t.Fatalf("handleGuestFstrim: %v", err)
	}
	resp, ok := result.Response.(guestFilesystemTrimResponse)
	if !ok {
		t.Fatalf("response type = %T, want guestFilesystemTrimResponse", result.Response)
	}
	if len(resp.Paths) != 1 || resp.Paths[0].Path != "/" {
		t.Fatalf("paths = %#v, want root entry", resp.Paths)
	}
	if resp.Paths[0].Minimum == nil || *resp.Paths[0].Minimum != 4096 {
		t.Fatalf("minimum = %#v, want 4096", resp.Paths[0].Minimum)
	}
}

func TestHandleGuestFstrimErrorPaths(t *testing.T) {
	prev := guestFstrimFunc
	t.Cleanup(func() { guestFstrimFunc = prev })

	if _, err := handleGuestFstrim([]byte(`{`), nil); err == nil {
		t.Fatal("expected invalid args error")
	}
	guestFstrimFunc = func(int64) (guestFilesystemTrimResponse, error) {
		return guestFilesystemTrimResponse{}, errors.New("boom")
	}
	if _, err := handleGuestFstrim([]byte(`{"minimum":-1}`), nil); err == nil || err.Error() == "boom" {
		t.Fatalf("negative minimum must be rejected before attempting to trim: %v", err)
	}
	if _, err := handleGuestFstrim([]byte(`{}`), nil); err == nil {
		t.Fatal("expected fstrim function error")
	}
}
