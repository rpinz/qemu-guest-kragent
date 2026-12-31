package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

func (s *Service) guestExecCommand() qga.Command {
	return qga.Command{
		Name:        "guest-exec",
		Handle:      s.handleGuestExec,
		AcceptsArgs: true,
	}
}

func (s *Service) handleGuestExec(raw json.RawMessage) (qga.Result, error) {
	var args execArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	resp, err := s.execs.start(args)
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: resp}, nil
}
