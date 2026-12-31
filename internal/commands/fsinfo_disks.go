package commands

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

type guestPCIAddress struct {
	Domain   int `json:"domain"`
	Bus      int `json:"bus"`
	Slot     int `json:"slot"`
	Function int `json:"function"`
}

type guestDiskAddress struct {
	PCIController guestPCIAddress `json:"pci-controller"`
	BusType       string          `json:"bus-type"`
	Bus           int             `json:"bus"`
	Target        int             `json:"target"`
	Unit          int             `json:"unit"`
	Dev           string          `json:"dev,omitempty"`
}

func (s *Service) filesystemBlockPath(mp mountEntry) string {
	if unix.Major(mp.device) == 0 {
		return ""
	}
	path, _ := s.env.EvalSymlinks(filepath.Join(s.env.Paths.SysDevBlock,
		fmt.Sprintf("%d:%d", unix.Major(mp.device), unix.Minor(mp.device))))
	return path
}

func isVirtualBlockDevice(path string) bool {
	return strings.Contains(path, "/devices/virtual/block/")
}

func (s *Service) appendDiskAddresses(out []guestDiskAddress, path string, seen map[string]bool) []guestDiskAddress {
	if seen[path] {
		return out
	}
	seen[path] = true
	if isVirtualBlockDevice(path) {
		dir := filepath.Join(path, "slaves")
		entries, _ := s.env.ReadDir(dir)
		for _, entry := range entries {
			if slave, err := s.env.EvalSymlinks(filepath.Join(dir, entry.Name())); err == nil {
				out = s.appendDiskAddresses(out, slave, seen)
			}
		}
		return out
	}
	if address, ok := s.diskAddress(path); ok {
		return append(out, address)
	}
	return out
}

func (s *Service) blockDeviceNode(path string) string {
	if data, err := s.env.ReadFile(filepath.Join(path, "uevent")); err == nil {
		for line := range strings.SplitSeq(string(data), "\n") {
			if dev, ok := strings.CutPrefix(line, "DEVNAME="); ok && dev != "" {
				return filepath.Join("/dev", dev)
			}
		}
	}
	return ""
}

func (s *Service) diskAddress(path string) (guestDiskAddress, bool) {
	addr := guestDiskAddress{
		PCIController: guestPCIAddress{-1, -1, -1, -1},
		BusType:       "unknown",
		Dev:           s.blockDeviceNode(path),
	}
	var scsi [4]int
	var hasSCSI, virtio bool
	var ataPort, hostPort string
	for parent := filepath.Dir(path); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
		name := filepath.Base(parent)
		if !hasSCSI {
			scsi, hasSCSI = parseDiskTuple(name, ":", 10)
		}
		virtio = virtio || strings.HasPrefix(name, "virtio")
		if strings.HasPrefix(name, "ata") {
			ataPort = name
		}
		if strings.HasPrefix(name, "host") {
			hostPort = name
		}
		pci, ok := parseDiskTuple(strings.ReplaceAll(name, ".", ":"), ":", 16)
		if !ok || !strings.Contains(name, ".") {
			continue
		}
		driver, _ := s.env.Readlink(filepath.Join(parent, "driver"))
		switch filepath.Base(driver) {
		case "virtio-pci":
			addr.BusType = "virtio"
			if hasSCSI {
				addr.BusType, addr.Unit = "scsi", scsi[3]
			}
		case "sym53c8xx":
			if !hasSCSI {
				continue
			}
			addr.BusType, addr.Unit = "scsi", scsi[2]
		case "ahci", "ata_piix":
			if !hasSCSI {
				continue
			}
			index, ok := s.diskHostIndex(parent, ataPort, hostPort)
			if !ok {
				continue
			}
			addr.BusType, addr.Unit = "sata", index
			if filepath.Base(driver) == "ata_piix" {
				addr.BusType, addr.Bus, addr.Unit = "ide", index, scsi[2]
			}
		case "nvme":
			addr.BusType = "nvme"
		case "xhci_hcd", "ehci-pci":
			addr.BusType = "usb"
		default:
			continue
		}
		addr.PCIController = guestPCIAddress{pci[0], pci[1], pci[2], pci[3]}
		return addr, true
	}
	if virtio {
		addr.BusType = "virtio"
		if hasSCSI {
			addr.BusType, addr.Bus, addr.Target, addr.Unit = "scsi", scsi[1], scsi[2], scsi[3]
		}
	}
	return addr, virtio || addr.Dev != ""
}

func parseDiskTuple(name, sep string, base int) ([4]int, bool) {
	var values [4]int
	parts := strings.Split(name, sep)
	if len(parts) != len(values) {
		return values, false
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, base, 31)
		if err != nil {
			return values, false
		}
		values[i] = int(n)
	}
	return values, true
}

func (s *Service) diskHostIndex(controller, ataPort, hostPort string) (int, bool) {
	prefix, port := "ata", ataPort
	if port == "" {
		prefix, port = "host", hostPort
	}
	selected, err := strconv.Atoi(strings.TrimPrefix(port, prefix))
	if err != nil {
		return 0, false
	}
	ports, _ := s.env.ReadDir(controller)
	rank, found := 0, false
	for _, entry := range ports {
		id, ok := strings.CutPrefix(entry.Name(), prefix)
		n, err := strconv.Atoi(id)
		if !ok || err != nil {
			continue
		}
		if n < selected {
			rank++
		}
		found = found || n == selected
	}
	return rank, found
}
