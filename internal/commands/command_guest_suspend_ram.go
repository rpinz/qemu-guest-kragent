package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func (s *Service) guestSuspendRAMCommand() qga.Command {
	return qga.Command{
		Name:              "guest-suspend-ram",
		Handle:            s.handleGuestSuspendRAM,
		NoSuccessResponse: true,
	}
}

func (s *Service) handleGuestSuspendRAM(_ json.RawMessage) (qga.Result, error) {
	return qga.Result{}, s.guestSuspend(suspendModeRAM)
}
