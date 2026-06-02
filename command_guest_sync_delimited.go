package main

import "encoding/json"

type syncDelimitedArgs struct {
	ID int64 `json:"id,omitempty"`
}

func guestSyncDelimitedCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-sync-delimited",
		Handle: handleGuestSyncDelimited,
	}
}

func handleGuestSyncDelimited(raw json.RawMessage, _ *agentState) (commandResult, error) {
	var args syncDelimitedArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	return commandResult{
		Response:       args.ID,
		WriteDelimiter: true,
	}, nil
}
