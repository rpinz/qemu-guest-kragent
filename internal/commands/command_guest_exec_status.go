package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type execStatusArgs struct {
	PID int `json:"pid"`
}

func (s *Service) guestExecStatusCommand() qga.Command {
	return qga.Command{
		Name:        "guest-exec-status",
		Handle:      s.handleGuestExecStatus,
		AcceptsArgs: true,
	}
}

func (s *Service) handleGuestExecStatus(raw json.RawMessage) (qga.Result, error) {
	var args execStatusArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	resp, err := s.execs.status(args.PID)
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: resp}, nil
}
