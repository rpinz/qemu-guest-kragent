package agent

import "encoding/json"

func guestSuspendDiskCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-suspend-disk",
		Handle: handleGuestSuspendDisk,
	}
}

func handleGuestSuspendDisk(_ json.RawMessage, _ *agentState) (commandResult, error) {
	return commandResult{}, guestSuspend(suspendModeDisk)
}
