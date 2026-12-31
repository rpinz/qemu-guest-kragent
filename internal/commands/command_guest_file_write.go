package commands

import (
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/rpinz/qemu-guest-kragent/internal/qga"
)

type fileWriteArgs struct {
	Handle int64  `json:"handle"`
	BufB64 string `json:"buf-b64"`
	Count  *int64 `json:"count,omitempty"`
}

func (s *Service) guestFileWriteCommand() qga.Command {
	return qga.Command{
		Name:        "guest-file-write",
		Handle:      s.handleGuestFileWrite,
		AcceptsArgs: true,
	}
}

func (s *Service) handleGuestFileWrite(raw json.RawMessage) (qga.Result, error) {
	var args fileWriteArgs
	if err := qga.ParseArgs(raw, &args); err != nil {
		return qga.Result{}, err
	}
	if _, err := s.files.get(args.Handle); err != nil {
		return qga.Result{}, err
	}
	if int64(len(args.BufB64)) > s.cfg.MaxRequestBytes {
		return qga.Result{}, fmt.Errorf("buf-b64 exceeds the %d-byte request limit", s.cfg.MaxRequestBytes)
	}
	data, err := base64.StdEncoding.DecodeString(args.BufB64)
	if err != nil {
		return qga.Result{}, fmt.Errorf("invalid buf-b64: %w", err)
	}
	if args.Count != nil {
		if *args.Count < 0 || *args.Count > int64(len(data)) {
			return qga.Result{}, fmt.Errorf("value '%d' is invalid for argument count", *args.Count)
		}
		data = data[:*args.Count]
	}
	result, err := s.files.write(args.Handle, data)
	if err != nil {
		return qga.Result{}, err
	}
	return qga.Result{Response: result}, nil
}
