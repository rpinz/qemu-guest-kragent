package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type guestDiskInfo struct {
	Name         string   `json:"name"`
	Partition    bool     `json:"partition"`
	Dependencies []string `json:"dependencies,omitempty"`
	Alias        string   `json:"alias,omitempty"`
}

var guestDisksProvider = getGuestDisks
var guestSysBlockPath = "/sys/block"
var guestReadDir = os.ReadDir
var guestReadFile = os.ReadFile

func guestGetDisksCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-get-disks",
		Handle: handleGuestGetDisks,
	}
}

func handleGuestGetDisks(_ json.RawMessage, _ *agentState) (commandResult, error) {
	disks, err := guestDisksProvider()
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: disks}, nil
}

func getGuestDisks() ([]guestDiskInfo, error) {
	entries, err := guestReadDir(guestSysBlockPath)
	if err != nil {
		return nil, err
	}
	out := make([]guestDiskInfo, 0, len(entries))
	for _, entry := range entries {
		name := strings.TrimSpace(entry.Name())
		if name == "" {
			continue
		}
		sizeBytes, err := blockDeviceSizeBytes(name)
		if err != nil || sizeBytes == 0 {
			continue
		}
		device := "/dev/" + name
		diskDir := filepath.Join(guestSysBlockPath, name)
		out = append(out, guestDiskInfo{Name: device})
		children, _ := guestReadDir(diskDir)
		for _, child := range children {
			if !child.IsDir() {
				continue
			}
			if _, err := guestReadFile(filepath.Join(diskDir, child.Name(), "partition")); err != nil {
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

func blockDeviceSizeBytes(name string) (uint64, error) {
	b, err := guestReadFile(filepath.Join(guestSysBlockPath, name, "size"))
	if err != nil {
		return 0, err
	}
	sectors, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return 0, err
	}
	return sectors * 512, nil
}
