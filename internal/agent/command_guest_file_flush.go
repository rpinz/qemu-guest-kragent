package agent

import "encoding/json"

func guestFileFlushCommand() commandDefinition {
	return commandDefinition{
		Name:        "guest-file-flush",
		Handle:      handleGuestFileFlush,
		AcceptsArgs: true,
	}
}

func handleGuestFileFlush(raw json.RawMessage, state *agentState) (commandResult, error) {
	var args fileHandleArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	files, err := state.fileHandles()
	if err != nil {
		return commandResult{}, err
	}
	if err := files.flush(args.Handle); err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: struct{}{}}, nil
}
