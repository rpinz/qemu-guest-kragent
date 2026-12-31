package agent

import "encoding/json"

func guestFsfreezeStatusCommand() commandDefinition {
	return commandDefinition{
		Name:           "guest-fsfreeze-status",
		Handle:         handleGuestFsfreezeStatus,
		SafeWhenFrozen: true,
	}
}

func handleGuestFsfreezeStatus(_ json.RawMessage, state *agentState) (commandResult, error) {
	return commandResult{Response: state.freezeStatus}, nil
}
