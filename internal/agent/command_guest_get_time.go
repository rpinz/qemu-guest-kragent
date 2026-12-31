package agent

import (
	"encoding/json"
	"time"
)

var guestGetTimeNow = time.Now

func guestGetTimeCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-get-time",
		Handle: handleGuestGetTime,
	}
}

func handleGuestGetTime(_ json.RawMessage, _ *agentState) (commandResult, error) {
	return commandResult{
		Response: guestGetTimeNow().UTC().UnixNano(),
	}, nil
}
