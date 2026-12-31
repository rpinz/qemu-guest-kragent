package agent

import "encoding/json"

type fileHandleArgs struct {
	Handle int64 `json:"handle"`
}

func guestFileCloseCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-file-close",
		Handle:      handleGuestFileClose,
		AcceptsArgs: true,
	}
}

func handleGuestFileClose(raw json.RawMessage, state *agentState) (commandResult, error) {
	var args fileHandleArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	files, err := state.fileHandles()
	if err != nil {
		return commandResult{}, err
	}
	if err := files.close(args.Handle); err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: struct{}{}}, nil
}
