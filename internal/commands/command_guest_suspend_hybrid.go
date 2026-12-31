package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func (s *Service) guestSuspendHybridCommand() qga.Command {
	return qga.Command{
		Name:              "guest-suspend-hybrid",
		Handle:            s.handleGuestSuspendHybrid,
		NoSuccessResponse: true,
	}
}

func (s *Service) handleGuestSuspendHybrid(_ json.RawMessage) (qga.Result, error) {
	return qga.Result{}, s.guestSuspend(suspendModeHybrid)
}
