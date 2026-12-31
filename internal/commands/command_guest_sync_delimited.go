package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type syncDelimitedArgs struct {
	ID int64 `json:"id"`
}

func (s *Service) guestSyncDelimitedCommand() qga.Command {
	return qga.Command{
		Name:           "guest-sync-delimited",
		Handle:         s.handleGuestSyncDelimited,
		AcceptsArgs:    true,
		SafeWhenFrozen: true,
	}
}

func (s *Service) handleGuestSyncDelimited(raw json.RawMessage) (qga.Result, error) {
	var args syncDelimitedArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	return qga.Result{
		Response: args.ID,
		Delimit:  true,
	}, nil
}
