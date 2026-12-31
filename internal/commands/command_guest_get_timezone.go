package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type guestTimezone struct {
	Zone   string `json:"zone,omitempty"`
	Offset int    `json:"offset"`
}

func (s *Service) guestGetTimezoneCommand() qga.Command {
	return qga.Command{
		Name:   "guest-get-timezone",
		Handle: s.handleGuestGetTimezone,
	}
}

func (s *Service) handleGuestGetTimezone(_ json.RawMessage) (qga.Result, error) {
	zoneName, offset := s.env.Now().Zone()
	return qga.Result{
		Response: guestTimezone{
			Zone:   zoneName,
			Offset: offset,
		},
	}, nil
}
