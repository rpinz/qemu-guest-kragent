package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func (s *Service) guestGetTimeCommand() qga.Command {
	return qga.Command{
		Name:   "guest-get-time",
		Handle: s.handleGuestGetTime,
	}
}

func (s *Service) handleGuestGetTime(_ json.RawMessage) (qga.Result, error) {
	return qga.Result{
		Response: s.env.Now().UTC().UnixNano(),
	}, nil
}
