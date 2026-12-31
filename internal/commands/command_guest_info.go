package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type guestInfo struct {
	Version           string         `json:"version"`
	SupportedCommands []qga.Metadata `json:"supported_commands"`
}

func (s *Service) guestInfoCommand() qga.Command {
	return qga.Command{
		Name:           "guest-info",
		Handle:         s.handleGuestInfo,
		SafeWhenFrozen: true,
	}
}

func (s *Service) handleGuestInfo(_ json.RawMessage) (qga.Result, error) {
	commands := qga.Describe(s.Commands(), s.Frozen())
	return qga.Result{
		Response: guestInfo{
			Version:           s.cfg.Version,
			SupportedCommands: commands,
		},
	}, nil
}
