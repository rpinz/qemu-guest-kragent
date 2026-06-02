package main

import (
	"encoding/json"
)

const firmwareVersion = "0.0.1"

type guestInfo struct {
	Version           string                 `json:"version"`
	SupportedCommands []guestCommandMetadata `json:"supported_commands"`
}

func guestInfoCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-info",
		Handle: handleGuestInfo,
	}
}

func handleGuestInfo(_ json.RawMessage, _ *agentState) (commandResult, error) {
	return commandResult{
		Response: guestInfo{
			Version:           firmwareVersion,
			SupportedCommands: supportedCommands(),
		},
	}, nil
}
