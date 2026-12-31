package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type guestHostName struct {
	HostName string `json:"host-name"`
}

func (s *Service) guestGetHostNameCommand() qga.Command {
	return qga.Command{
		Name:   "guest-get-host-name",
		Handle: s.handleGuestGetHostName,
	}
}

func (s *Service) handleGuestGetHostName(_ json.RawMessage) (qga.Result, error) {
	name, err := s.env.Hostname()
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{
		Response: guestHostName{HostName: name},
	}, nil
}
