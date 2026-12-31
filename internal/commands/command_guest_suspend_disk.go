package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func (s *Service) guestSuspendDiskCommand() qga.Command {
	return qga.Command{
		Name:              "guest-suspend-disk",
		Handle:            s.handleGuestSuspendDisk,
		NoSuccessResponse: true,
	}
}

func (s *Service) handleGuestSuspendDisk(_ json.RawMessage) (qga.Result, error) {
	return qga.Result{}, s.guestSuspend(suspendModeDisk)
}
