package agent

import "encoding/json"

func guestSyncCommand() commandDefinition {
	return commandDefinition{
		Name:           "guest-sync",
		Handle:         handleGuestSync,
		AcceptsArgs:    true,
		SafeWhenFrozen: true,
	}
}

func handleGuestSync(raw json.RawMessage, _ *agentState) (commandResult, error) {
	var args syncDelimitedArgs
	if err := parseArgs(raw, &args); err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: args.ID}, nil
}
