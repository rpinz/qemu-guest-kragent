package agent

import "encoding/json"

func guestSuspendHybridCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-suspend-hybrid",
		Handle: handleGuestSuspendHybrid,
	}
}

func handleGuestSuspendHybrid(_ json.RawMessage, _ *agentState) (commandResult, error) {
	return commandResult{}, guestSuspend(suspendModeHybrid)
}
