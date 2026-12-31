package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type fileReadArgs struct {
	Handle int64  `json:"handle"`
	Count  *int64 `json:"count,omitempty"`
}

func (s *Service) guestFileReadCommand() qga.Command {
	return qga.Command{
		Name:        "guest-file-read",
		Handle:      s.handleGuestFileRead,
		AcceptsArgs: true,
	}
}

func (s *Service) handleGuestFileRead(raw json.RawMessage) (qga.Result, error) {
	var args fileReadArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	count := int64(fileReadDefault)
	if args.Count != nil {
		count = *args.Count
	}
	result, err := s.files.read(args.Handle, count)
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: result}, nil
}
