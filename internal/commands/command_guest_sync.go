package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func (s *Service) guestSyncCommand() qga.Command {
	return qga.Command{
		Name:           "guest-sync",
		Handle:         s.handleGuestSync,
		AcceptsArgs:    true,
		SafeWhenFrozen: true,
	}
}

func (s *Service) handleGuestSync(raw json.RawMessage) (qga.Result, error) {
	var args syncDelimitedArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: args.ID}, nil
}
