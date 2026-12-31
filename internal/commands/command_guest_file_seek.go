package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type fileSeekArgs struct {
	Handle int64           `json:"handle"`
	Offset int64           `json:"offset"`
	Whence guestFileWhence `json:"whence"`
}

func (s *Service) guestFileSeekCommand() qga.Command {
	return qga.Command{
		Name:        "guest-file-seek",
		Handle:      s.handleGuestFileSeek,
		AcceptsArgs: true,
	}
}

func (s *Service) handleGuestFileSeek(raw json.RawMessage) (qga.Result, error) {
	var args fileSeekArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	result, err := s.files.seek(args.Handle, args.Offset, args.Whence)
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: result}, nil
}
