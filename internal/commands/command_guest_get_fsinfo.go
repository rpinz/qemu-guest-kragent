package commands

import (
	"encoding/json"
	"path/filepath"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"

	"golang.org/x/sys/unix"
)

type guestFilesystemInfo struct {
	Name                 string             `json:"name"`
	Mountpoint           string             `json:"mountpoint"`
	Type                 string             `json:"type"`
	UsedBytes            *uint64            `json:"used-bytes,omitempty"`
	TotalBytes           *uint64            `json:"total-bytes,omitempty"`
	TotalBytesPrivileged *uint64            `json:"total-bytes-privileged,omitempty"`
	Disk                 []guestDiskAddress `json:"disk"`
}

func (s *Service) guestGetFSInfoCommand() qga.Command {
	return qga.Command{
		Name:   "guest-get-fsinfo",
		Handle: s.handleGuestGetFSInfo,
	}
}

func (s *Service) handleGuestGetFSInfo(_ json.RawMessage) (qga.Result, error) {
	info, err := s.getGuestFilesystemInfo()
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: info}, nil
}

func (s *Service) getGuestFilesystemInfo() ([]guestFilesystemInfo, error) {
	mounts, err := s.getMountPoints()
	if err != nil {
		return nil, err
	}
	out := make([]guestFilesystemInfo, 0, len(mounts))
	for _, mp := range mounts {
		info := guestFilesystemInfo{
			Name:       mp.fsSpec,
			Mountpoint: mp.fsFile,
			Type:       mp.fsType,
			Disk:       []guestDiskAddress{},
		}
		if path := s.filesystemBlockPath(mp); path != "" {
			info.Name = filepath.Base(path)
			info.Disk = s.appendDiskAddresses(info.Disk, path, make(map[string]bool))
		}
		var st unix.Statfs_t
		if err := s.env.Statfs(mp.fsFile, &st); err == nil {
			blockSize := positiveUint64(st.Frsize)
			if blockSize == 0 {
				blockSize = positiveUint64(st.Bsize)
			}
			usedBytes := (st.Blocks - st.Bfree) * blockSize
			totalBytes := usedBytes + st.Bavail*blockSize
			totalBytesPrivileged := st.Blocks * blockSize
			info.UsedBytes = new(usedBytes)
			info.TotalBytes = new(totalBytes)
			info.TotalBytesPrivileged = new(totalBytesPrivileged)
		}
		out = append(out, info)
	}
	return out, nil
}

// positiveUint64 converts a statfs field, whose width and signedness vary by
// GOARCH, treating non-positive values as unset.
func positiveUint64[T int32 | int64 | uint32 | uint64](v T) uint64 {
	if v <= 0 {
		return 0
	}
	return uint64(v)
}
