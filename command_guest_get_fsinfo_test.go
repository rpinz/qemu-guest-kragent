package main

import "testing"

func TestHandleGuestGetFSInfo(t *testing.T) {
	prev := guestFSInfoProvider
	t.Cleanup(func() { guestFSInfoProvider = prev })

	guestFSInfoProvider = func() ([]guestFilesystemInfo, error) {
		return []guestFilesystemInfo{
			{
				Name:       "/dev/vda1",
				Mountpoint: "/",
				Type:       "ext4",
				Disk:       []map[string]any{},
			},
		}, nil
	}

	result, err := handleGuestGetFSInfo(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestGetFSInfo: %v", err)
	}
	info, ok := result.Response.([]guestFilesystemInfo)
	if !ok {
		t.Fatalf("response type = %T, want []guestFilesystemInfo", result.Response)
	}
	if len(info) != 1 || info[0].Mountpoint != "/" {
		t.Fatalf("fsinfo = %#v, want root mount", info)
	}
}
