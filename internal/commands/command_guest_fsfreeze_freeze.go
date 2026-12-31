package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func (s *Service) guestFsfreezeFreezeCommand() qga.Command {
	return qga.Command{
		Name:   "guest-fsfreeze-freeze",
		Handle: s.handleGuestFsfreezeFreeze,
	}
}

func (s *Service) handleGuestFsfreezeFreeze(_ json.RawMessage) (qga.Result, error) {
	count, err := s.fsfreezeFreeze()
	if err != nil {
		return qga.Result{}, err
	}
	if count > 0 {
		s.freezeStatus = guestFsfreezeStatusFrozen
	}
	return qga.Result{Response: count}, nil
}
