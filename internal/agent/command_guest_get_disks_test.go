package agent

import (
	"testing"
)

func TestHandleGuestGetDisks(t *testing.T) {
	prev := guestDisksProvider
	t.Cleanup(func() { guestDisksProvider = prev })

	guestDisksProvider = func() ([]guestDiskInfo, error) {
		return []guestDiskInfo{{Name: "/dev/vda", Partition: false}}, nil
	}

	result, err := handleGuestGetDisks(nil, nil)
	if err != nil {
		t.Fatalf("handleGuestGetDisks: %v", err)
	}
	disks, ok := result.Response.([]guestDiskInfo)
	if !ok {
		t.Fatalf("response type = %T, want []guestDiskInfo", result.Response)
	}
	if len(disks) != 1 || disks[0].Name != "/dev/vda" {
		t.Fatalf("disks = %#v, want /dev/vda", disks)
	}
}

func TestBlockDeviceSizeBytesReadError(t *testing.T) {
	prevPath := guestSysBlockPath
	t.Cleanup(func() { guestSysBlockPath = prevPath })

	guestSysBlockPath = "/definitely/missing"
	if _, err := blockDeviceSizeBytes("sda"); err == nil {
		t.Fatal("expected blockDeviceSizeBytes read error")
	}
}
