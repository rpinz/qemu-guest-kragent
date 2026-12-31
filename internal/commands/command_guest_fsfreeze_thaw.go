package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func (s *Service) guestFsfreezeThawCommand() qga.Command {
	return qga.Command{
		Name:           "guest-fsfreeze-thaw",
		Handle:         s.handleGuestFsfreezeThaw,
		SafeWhenFrozen: true,
	}
}

func (s *Service) handleGuestFsfreezeThaw(_ json.RawMessage) (qga.Result, error) {
	count, err := s.fsfreezeThaw()
	if err != nil {
		return qga.Result{}, err
	}
	s.freezeStatus = guestFsfreezeStatusThawed
	return qga.Result{Response: count}, nil
}
