package agent

import "encoding/json"

func guestPingCommand() commandDefinition {
	return commandDefinition{
		Name:           "guest-ping",
		Handle:         handleGuestPing,
		SafeWhenFrozen: true,
	}
}

func handleGuestPing(_ json.RawMessage, _ *agentState) (commandResult, error) {
	return commandResult{Response: struct{}{}}, nil
}
