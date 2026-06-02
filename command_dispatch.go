package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"sync"
)

type commandResult struct {
	Response       any
	WriteDelimiter bool
}

type commandHandler func(raw json.RawMessage, state *agentState) (commandResult, error)

type commandDefinition struct {
	Name   string
	Handle commandHandler
}

type guestCommandMetadata struct {
	Enabled         bool   `json:"enabled"`
	Name            string `json:"name"`
	SuccessResponse bool   `json:"success-response"`
}

var (
	commandLookupOnce sync.Once
	commandLookup     map[string]commandDefinition
)

func buildCommandLookup(definitions []commandDefinition) map[string]commandDefinition {
	lookup := make(map[string]commandDefinition, len(definitions))
	for _, definition := range definitions {
		if definition.Name == "" {
			panic("empty command name")
		}
		if definition.Handle == nil {
			panic("nil command handler for " + definition.Name)
		}
		if _, exists := lookup[definition.Name]; exists {
			panic("duplicate command registration: " + definition.Name)
		}
		lookup[definition.Name] = definition
	}
	return lookup
}

func handleMessage(msg message, state *agentState, bw *bufio.Writer, enc *json.Encoder) error {
	result, err := dispatchMessage(msg, state)

	if result.WriteDelimiter {
		if err := bw.WriteByte(0xff); err != nil {
			return err
		}
	}
	if err != nil {
		if encodeErr := enc.Encode(errorEnvelope{
			Err: qgaError{Class: "GenericError", Desc: err.Error()},
		}); encodeErr != nil {
			return encodeErr
		}
		return bw.Flush()
	}
	if !commandHasSuccessResponse(msg.Execute) {
		return bw.Flush()
	}
	if err := enc.Encode(returnEnvelope{Val: result.Response}); err != nil {
		return err
	}
	return bw.Flush()
}

func dispatchMessage(msg message, state *agentState) (commandResult, error) {
	definition, ok := lookupCommands()[msg.Execute]
	if !ok {
		return commandResult{}, fmt.Errorf("unsupported command: %s", msg.Execute)
	}
	return definition.Handle(msg.Arguments, state)
}

func supportedCommands() []guestCommandMetadata {
	definitions := registeredCommands()
	commands := make([]guestCommandMetadata, 0, len(definitions))
	for _, definition := range definitions {
		commands = append(commands, guestCommandMetadata{
			Enabled:         true,
			Name:            definition.Name,
			SuccessResponse: commandHasSuccessResponse(definition.Name),
		})
	}
	return commands
}

func commandHasSuccessResponse(name string) bool {
	switch name {
	case "guest-shutdown":
		return false
	default:
		return true
	}
}

func lookupCommands() map[string]commandDefinition {
	commandLookupOnce.Do(func() {
		commandLookup = buildCommandLookup(registeredCommands())
	})
	return commandLookup
}

func registeredCommands() []commandDefinition {
	return []commandDefinition{
		guestSyncDelimitedCommand(),
		guestSyncCommand(),
		guestPingCommand(),
		guestInfoCommand(),
		guestGetTimeCommand(),
		guestSetTimeCommand(),
		guestGetHostNameCommand(),
		guestGetTimezoneCommand(),
		guestGetUsersCommand(),
		guestGetOSInfoCommand(),
		guestGetFSInfoCommand(),
		guestGetLoadCommand(),
		guestGetCPUStatsCommand(),
		guestGetDiskStatsCommand(),
		guestGetDisksCommand(),
		guestGetDevicesCommand(),
		guestNetworkGetInterfacesCommand(),
		guestNetworkGetRouteCommand(),
		guestShutdownCommand(),
		guestFsfreezeFreezeCommand(),
		guestFsfreezeFreezeListCommand(),
		guestFsfreezeThawCommand(),
		guestFsfreezeStatusCommand(),
		guestFstrimCommand(),
		guestExecCommand(),
		guestExecStatusCommand(),
	}
}

func parseArgs(raw json.RawMessage, out any) error {
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}
