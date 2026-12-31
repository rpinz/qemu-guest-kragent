package agent

import "encoding/json"

type fileReadArgs struct {
	Handle int64  `json:"handle"`
	Count  *int64 `json:"count,omitempty"`
}

func guestFileReadCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-file-read",
		Handle:      handleGuestFileRead,
		AcceptsArgs: true,
	}
}

func handleGuestFileRead(raw json.RawMessage, state *agentState) (commandResult, error) {
	var args fileReadArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	count := int64(fileReadDefault)
	if args.Count != nil {
		count = *args.Count
	}
	files, err := state.fileHandles()
	if err != nil {
		return commandResult{}, err
	}
	result, err := files.read(args.Handle, count)
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: result}, nil
}
