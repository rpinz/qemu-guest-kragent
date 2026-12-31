package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type fileHandleArgs struct {
	Handle int64 `json:"handle"`
}

func (s *Service) guestFileCloseCommand() qga.Command {
	return qga.Command{
		Name:        "guest-file-close",
		Handle:      s.handleGuestFileClose,
		AcceptsArgs: true,
	}
}

func (s *Service) handleGuestFileClose(raw json.RawMessage) (qga.Result, error) {
	var args fileHandleArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	if err := s.files.close(args.Handle); err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: struct{}{}}, nil
}
