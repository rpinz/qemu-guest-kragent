package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func (s *Service) guestFileFlushCommand() qga.Command {
	return qga.Command{
		Name:        "guest-file-flush",
		Handle:      s.handleGuestFileFlush,
		AcceptsArgs: true,
	}
}

func (s *Service) handleGuestFileFlush(raw json.RawMessage) (qga.Result, error) {
	var args fileHandleArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	if err := s.files.flush(args.Handle); err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: struct{}{}}, nil
}
