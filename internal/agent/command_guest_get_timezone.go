package agent

import (
	"encoding/json"
	"time"
)

type guestTimezone struct {
	Zone   string `json:"zone,omitempty"`
	Offset int    `json:"offset"`
}

var guestTimezoneNow = time.Now

func guestGetTimezoneCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-get-timezone",
		Handle: handleGuestGetTimezone,
	}
}

func handleGuestGetTimezone(_ json.RawMessage, _ *agentState) (commandResult, error) {
	zoneName, offset := guestTimezoneNow().Zone()
	return commandResult{
		Response: guestTimezone{
			Zone:   zoneName,
			Offset: offset,
		},
	}, nil
}
