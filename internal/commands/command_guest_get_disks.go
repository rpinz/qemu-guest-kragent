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
	Name         string   `json:"name"`
	Partition    bool     `json:"partition"`
	Dependencies []string `json:"dependencies,omitempty"`
	Alias        string   `json:"alias,omitempty"`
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
		device := "/dev/" + name
		diskDir := filepath.Join(s.env.Paths.SysBlock, name)
		out = append(out, guestDiskInfo{Name: device})
		children, _ := s.env.ReadDir(diskDir)
		for _, child := range children {
			if !child.IsDir() {
				continue
			}
			if _, err := s.env.ReadFile(filepath.Join(diskDir, child.Name(), "partition")); err != nil {
				continue
			}
			out = append(out, guestDiskInfo{
				Name:         "/dev/" + child.Name(),
				Partition:    true,
				Dependencies: []string{device},
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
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
