package agent

import "encoding/json"

func guestSuspendRAMCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-suspend-ram",
		Handle: handleGuestSuspendRAM,
	}
}

func handleGuestSuspendRAM(_ json.RawMessage, _ *agentState) (commandResult, error) {
	return commandResult{}, guestSuspend(suspendModeRAM)
}
