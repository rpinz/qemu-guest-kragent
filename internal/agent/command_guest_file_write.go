package agent

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
)

type fileWriteArgs struct {
	Handle int64  `json:"handle"`
	BufB64 string `json:"buf-b64"`
	Count  *int64 `json:"count,omitempty"`
}

func guestFileWriteCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-file-write",
		Handle:      handleGuestFileWrite,
		AcceptsArgs: true,
	}
}

func handleGuestFileWrite(raw json.RawMessage, state *agentState) (commandResult, error) {
	var args fileWriteArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	files, err := state.fileHandles()
	if err != nil {
		return commandResult{}, err
	}
	if _, err := files.get(args.Handle); err != nil {
		return commandResult{}, err
	}
	if int64(len(args.BufB64)) > maxRequestBytes {
		return commandResult{}, fmt.Errorf("buf-b64 exceeds the %d-byte request limit", maxRequestBytes)
	}
	data, err := base64.StdEncoding.DecodeString(args.BufB64)
	if err != nil {
		return commandResult{}, fmt.Errorf("invalid buf-b64: %w", err)
	}
	if args.Count != nil {
		if *args.Count < 0 || *args.Count > int64(len(data)) {
			return commandResult{}, fmt.Errorf("value '%d' is invalid for argument count", *args.Count)
		}
		data = data[:*args.Count]
	}
	result, err := files.write(args.Handle, data)
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: result}, nil
}
