package agent

import "encoding/json"

type syncDelimitedArgs struct {
	ID int64 `json:"id"`
}

func guestSyncDelimitedCommand() commandDefinition {
	return commandDefinition{
		Name:           "guest-sync-delimited",
		Handle:         handleGuestSyncDelimited,
		AcceptsArgs:    true,
		SafeWhenFrozen: true,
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
