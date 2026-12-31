package agent

import (
	"encoding/json"
)

// firmwareVersion is overridden in release builds via -ldflags "-X github.com/rpinz/qemu-guest-kragent/internal/agent.firmwareVersion=...".
var firmwareVersion = "0.0.1"

type guestInfo struct {
	Version           string                 `json:"version"`
	SupportedCommands []guestCommandMetadata `json:"supported_commands"`
}

func guestInfoCommand() commandDefinition {
	return commandDefinition{
		Name:           "guest-info",
		Handle:         handleGuestInfo,
		SafeWhenFrozen: true,
	}
}

func handleGuestInfo(_ json.RawMessage, state *agentState) (commandResult, error) {
	commands := supportedCommands()
	if state != nil && state.freezeStatus == guestFsfreezeStatusFrozen {
		for i := range commands {
			commands[i].Enabled = lookupCommands()[commands[i].Name].SafeWhenFrozen
		}
	}
	return commandResult{
		Response: guestInfo{
			Version:           firmwareVersion,
			SupportedCommands: commands,
		},
	}, nil
}
