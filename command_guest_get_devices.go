package main

import "encoding/json"

type guestDeviceInfo struct {
	DriverName    string `json:"driver-name"`
	DriverDate    *int64 `json:"driver-date,omitempty"`
	DriverVersion string `json:"driver-version,omitempty"`
}

var guestDevicesProvider = getGuestDevices

func guestGetDevicesCommand() commandDefinition {
	return commandDefinition{
		Name:   "guest-get-devices",
		Handle: handleGuestGetDevices,
	}
}

func handleGuestGetDevices(_ json.RawMessage, _ *agentState) (commandResult, error) {
	devices, err := guestDevicesProvider()
	if err != nil {
		return commandResult{}, err
	}
	return commandResult{Response: devices}, nil
}

func getGuestDevices() ([]guestDeviceInfo, error) {
	// QGA exposes this primarily on Windows. Return an empty list on Linux.
	return []guestDeviceInfo{}, nil
}
