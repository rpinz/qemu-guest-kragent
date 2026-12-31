package agent

import "encoding/json"

type fileSeekArgs struct {
	Handle int64           `json:"handle"`
	Offset int64           `json:"offset"`
	Whence guestFileWhence `json:"whence"`
}

func guestFileSeekCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-file-seek",
		Handle:      handleGuestFileSeek,
		AcceptsArgs: true,
	}
}

func handleGuestFileSeek(raw json.RawMessage, state *agentState) (commandResult, error) {
	var args fileSeekArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	files, err := state.fileHandles()
	if err != nil {
		return commandResult{}, err
	}
	result, err := files.seek(args.Handle, args.Offset, args.Whence)
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: result}, nil
}
