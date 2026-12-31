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

	sys := filepath.Dir(sysBlock)
	controller := filepath.Join(sys, "devices", "pci0000:00", "0000:00:06.0")
	physical := filepath.Join(controller, "virtio0", "block", "sda")
	mapper := filepath.Join(sys, "devices", "virtual", "block", "dm-0")
	writeTestFile(t, filepath.Join(physical, "size"), "8\n")
	writeTestFile(t, filepath.Join(physical, "uevent"), "DEVNAME=sda\n")
	writeTestFile(t, filepath.Join(physical, "sda1", "partition"), "1\n")
	writeTestFile(t, filepath.Join(physical, "sda1", "uevent"), "DEVNAME=sda1\n")
	writeTestFile(t, filepath.Join(physical, "queue", "rotational"), "0\n")
	writeTestFile(t, filepath.Join(mapper, "size"), "8\n")
	writeTestFile(t, filepath.Join(mapper, "dm", "name"), "crypt-data\n")
	symlinkForFSInfo(t, "/sys/bus/pci/drivers/virtio-pci", filepath.Join(controller, "driver"))
	symlinkForFSInfo(t, physical, filepath.Join(sysBlock, "sda"))
	symlinkForFSInfo(t, mapper, filepath.Join(sysBlock, "dm-0"))
	symlinkForFSInfo(t, filepath.Join(physical, "sda1"), filepath.Join(mapper, "slaves", "sda1"))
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
	if len(disks) != 3 {
		t.Fatalf("disks = %#v, want mapper, physical disk and partition", disks)
	}
	dm, disk, partition := disks[0], disks[1], disks[2]
	if dm.Name != "/dev/dm-0" || dm.Partition || dm.Alias != "crypt-data" || dm.Address != nil ||
		len(dm.Dependencies) != 1 || dm.Dependencies[0] != "/dev/sda1" {
		t.Fatalf("device mapper topology = %#v", dm)
	}
	want := guestDiskAddress{PCIController: guestPCIAddress{Slot: 6}, BusType: "virtio", Dev: "/dev/sda"}
	if disk.Name != "/dev/sda" || disk.Partition || disk.Address == nil || *disk.Address != want {
		t.Fatalf("physical disk = %#v; address = %+v, want %+v", disk, disk.Address, want)
	}
	if partition.Name != "/dev/sda1" || !partition.Partition ||
		len(partition.Dependencies) != 1 || partition.Dependencies[0] != "/dev/sda" {
		t.Fatalf("partition = %#v", partition)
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
