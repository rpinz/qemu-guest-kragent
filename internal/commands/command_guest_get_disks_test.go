package commands

import (
	"path/filepath"
	"testing"
)

func TestHandleGuestGetDisks(t *testing.T) {
	t.Parallel()

	var sysBlock string
	s := newTestService(t, func(env *Env) { sysBlock = env.Paths.SysBlock })
	if _, err := dispatch(s, "guest-get-disks", ""); err == nil {
		t.Fatal("expected missing /sys/block error")
	}

	writeTestFile(t, filepath.Join(sysBlock, "sda", "size"), "8\n")
	writeTestFile(t, filepath.Join(sysBlock, "sda", "sda1", "partition"), "1\n")
	writeTestFile(t, filepath.Join(sysBlock, "sda", "queue", "rotational"), "0\n")
	writeTestFile(t, filepath.Join(sysBlock, "sdb", "size"), "0\n")
	writeTestFile(t, filepath.Join(sysBlock, "sr0", "size"), "not-a-number\n")

	result, err := dispatch(s, "guest-get-disks", "")
	if err != nil {
		t.Fatalf("guest-get-disks: %v", err)
	}
	disks, ok := result.Response.([]guestDiskInfo)
	if !ok {
		t.Fatalf("response type = %T, want []guestDiskInfo", result.Response)
	}
	if len(disks) != 2 || disks[0].Name != "/dev/sda" || disks[0].Partition ||
		disks[1].Name != "/dev/sda1" || !disks[1].Partition ||
		len(disks[1].Dependencies) != 1 || disks[1].Dependencies[0] != "/dev/sda" {
		t.Fatalf("disks = %#v, want /dev/sda and its partition /dev/sda1", disks)
	}

	if got, err := s.blockDeviceSizeBytes("sda"); err != nil || got != 4096 {
		t.Fatalf("blockDeviceSizeBytes(sda) = (%d, %v), want (4096, nil)", got, err)
	}
	if _, err := s.blockDeviceSizeBytes("sr0"); err == nil {
		t.Fatal("expected parse error for sr0")
	}
	if _, err := s.blockDeviceSizeBytes("missing"); err == nil {
		t.Fatal("expected read error for a missing device")
	}
}
