package commands

import (
	"encoding/json"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type fileOpenArgs struct {
	Path string  `json:"path"`
	Mode *string `json:"mode,omitempty"`
}

func (s *Service) guestFileOpenCommand() qga.Command {
	return qga.Command{
		Name:        "guest-file-open",
		Handle:      s.handleGuestFileOpen,
		AcceptsArgs: true,
	}
}

func (s *Service) handleGuestFileOpen(raw json.RawMessage) (qga.Result, error) {
	var args fileOpenArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	mode := fileDefaultMode
	if args.Mode != nil {
		mode = *args.Mode
	}
	handle, err := s.files.open(args.Path, mode)
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: handle}, nil
}
