package commands

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type guestDiskInfo struct {
	Name         string            `json:"name"`
	Partition    bool              `json:"partition"`
	Dependencies []string          `json:"dependencies,omitempty"`
	Alias        string            `json:"alias,omitempty"`
	Address      *guestDiskAddress `json:"address,omitempty"`
}

func (s *Service) guestGetDisksCommand() qga.Command {
	return qga.Command{
		Name:   "guest-get-disks",
		Handle: s.handleGuestGetDisks,
	}
}

func (s *Service) handleGuestGetDisks(_ json.RawMessage) (qga.Result, error) {
	disks, err := s.getGuestDisks()
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: disks}, nil
}

func (s *Service) getGuestDisks() ([]guestDiskInfo, error) {
	entries, err := s.env.ReadDir(s.env.Paths.SysBlock)
	if err != nil {
		return nil, err
	}
	out := make([]guestDiskInfo, 0, len(entries))
	for _, entry := range entries {
		name := strings.TrimSpace(entry.Name())
		if name == "" {
			continue
		}
		sizeBytes, err := s.blockDeviceSizeBytes(name)
		if err != nil || sizeBytes == 0 {
			continue
		}
		diskDir := filepath.Join(s.env.Paths.SysBlock, name)
		device := s.diskNodeOrBasename(diskDir)
		disk := guestDiskInfo{Name: device, Dependencies: s.diskDependencies(diskDir)}
		if alias, err := s.env.ReadFile(filepath.Join(diskDir, "dm", "name")); err == nil {
			disk.Alias = strings.TrimSuffix(string(alias), "\n")
		}
		if path, err := s.env.EvalSymlinks(diskDir); err == nil && !isVirtualBlockDevice(path) {
			if address, ok := s.diskAddress(path); ok {
				disk.Address = new(address)
			}
		}
		out = append(out, disk)
		children, _ := s.env.ReadDir(diskDir)
		for _, child := range children {
			if !child.IsDir() {
				continue
			}
			if _, err := s.env.ReadFile(filepath.Join(diskDir, child.Name(), "partition")); err != nil {
				continue
			}
			out = append(out, guestDiskInfo{
				Name:         s.diskNodeOrBasename(filepath.Join(diskDir, child.Name())),
				Partition:    true,
				Dependencies: []string{device},
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *Service) diskNodeOrBasename(path string) string {
	if node := s.blockDeviceNode(path); node != "" {
		return node
	}
	return "/dev/" + filepath.Base(path)
}

func (s *Service) diskDependencies(path string) []string {
	dir := filepath.Join(path, "slaves")
	entries, _ := s.env.ReadDir(dir)
	var deps []string
	for _, entry := range entries {
		deps = append(deps, s.diskNodeOrBasename(filepath.Join(dir, entry.Name())))
	}
	return deps
}

func (s *Service) blockDeviceSizeBytes(name string) (uint64, error) {
	b, err := s.env.ReadFile(filepath.Join(s.env.Paths.SysBlock, name, "size"))
	if err != nil {
		return 0, err
	}
	sectors, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return 0, err
	}
	return sectors * 512, nil
}
