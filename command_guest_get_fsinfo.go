package main

import (
	"encoding/json"
	"log"

	"golang.org/x/sys/unix"
)

type guestFilesystemInfo struct {
	Name                 string           `json:"name"`
	Mountpoint           string           `json:"mountpoint"`
	Type                 string           `json:"type"`
	UsedBytes            *uint64          `json:"used-bytes,omitempty"`
	TotalBytes           *uint64          `json:"total-bytes,omitempty"`
	TotalBytesPrivileged *uint64          `json:"total-bytes-privileged,omitempty"`
	Disk                 []map[string]any `json:"disk"`
}

var guestFSInfoProvider = getGuestFilesystemInfo
var guestFSInfoMountsProvider = getMountPoints
var guestFSInfoStatfs = unix.Statfs

func guestGetFSInfoCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-get-fsinfo",
		Handle: handleGuestGetFSInfo,
	}
}

func handleGuestGetFSInfo(_ json.RawMessage, _ *agentState) (commandResult, error) {
	info, err := guestFSInfoProvider()
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: info}, nil
}

func getGuestFilesystemInfo() ([]guestFilesystemInfo, error) {
	mounts, err := guestFSInfoMountsProvider()
	if err != nil {
		return nil, err
	}
	out := make([]guestFilesystemInfo, 0, len(mounts))
	for _, mp := range mounts {
		var st unix.Statfs_t
		if err := guestFSInfoStatfs(mp.fsFile, &st); err != nil {
			log.Printf("guest-get-fsinfo: skipping mount %q: %v", mp.fsFile, err)
			continue
		}
		blockSize := positiveUint64(st.Frsize)
		if blockSize == 0 {
			blockSize = positiveUint64(st.Bsize)
		}
		usedBytes := (st.Blocks - st.Bfree) * blockSize
		totalBytesPrivileged := st.Blocks * blockSize
		totalBytes := usedBytes + (st.Bavail * blockSize)

		out = append(out, guestFilesystemInfo{
			Name:                 mp.fsSpec,
			Mountpoint:           mp.fsFile,
			Type:                 mp.fsType,
			UsedBytes:            uint64Ptr(usedBytes),
			TotalBytes:           uint64Ptr(totalBytes),
			TotalBytesPrivileged: uint64Ptr(totalBytesPrivileged),
			Disk:                 []map[string]any{},
		})
	}
	return out, nil
}

func uint64Ptr(v uint64) *uint64 {
	return &v
}

// positiveUint64 converts a statfs field, whose width and signedness vary by
// GOARCH, treating non-positive values as unset.
func positiveUint64[T int32 | int64 | uint32 | uint64](v T) uint64 {
	if v <= 0 {
		return 0
	}
	return uint64(v)
}
