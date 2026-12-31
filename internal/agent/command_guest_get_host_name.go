package agent

import (
	"encoding/json"
	"os"
)

type guestHostName struct {
	HostName string `json:"host-name"`
}

var guestHostNameFunc = os.Hostname

func guestGetHostNameCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-get-host-name",
		Handle: handleGuestGetHostName,
	}
}

func handleGuestGetHostName(_ json.RawMessage, _ *agentState) (commandResult, error) {
	name, err := guestHostNameFunc()
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{
		Response: guestHostName{HostName: name},
	}, nil
}
