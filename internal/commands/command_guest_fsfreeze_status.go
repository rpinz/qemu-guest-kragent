package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func (s *Service) guestFsfreezeStatusCommand() qga.Command {
	return qga.Command{
		Name:           "guest-fsfreeze-status",
		Handle:         s.handleGuestFsfreezeStatus,
		SafeWhenFrozen: true,
	}
}

func (s *Service) handleGuestFsfreezeStatus(_ json.RawMessage) (qga.Result, error) {
	return qga.Result{Response: s.freezeStatus}, nil
}
