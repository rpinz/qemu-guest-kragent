package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func (s *Service) guestPingCommand() qga.Command {
	return qga.Command{
		Name:           "guest-ping",
		Handle:         s.handleGuestPing,
		SafeWhenFrozen: true,
	}
}

func (s *Service) handleGuestPing(_ json.RawMessage) (qga.Result, error) {
	return qga.Result{Response: struct{}{}}, nil
}
