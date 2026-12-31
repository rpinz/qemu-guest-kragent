package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type fsfreezeFreezeListArgs struct {
	Mountpoints []string `json:"mountpoints,omitempty"`
}

func (s *Service) guestFsfreezeFreezeListCommand() qga.Command {
	return qga.Command{
		Name:        "guest-fsfreeze-freeze-list",
		Handle:      s.handleGuestFsfreezeFreezeList,
		AcceptsArgs: true,
	}
}

func (s *Service) handleGuestFsfreezeFreezeList(raw json.RawMessage) (qga.Result, error) {
	var args fsfreezeFreezeListArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	count, err := s.fsfreezeFreezeList(args.Mountpoints)
	if err != nil {
		return qga.Result{}, err
	}
	if count > 0 {
		s.freezeStatus = guestFsfreezeStatusFrozen
	}
	return qga.Result{Response: count}, nil
}
