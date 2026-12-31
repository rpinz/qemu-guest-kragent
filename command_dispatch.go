package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
)

type commandResult struct {
	Response       any
	WriteDelimiter bool
}

type commandHandler func(raw json.RawMessage, state *agentState) (commandResult, error)

type commandDefinition struct {
	Name           string
	Handle         commandHandler
	AcceptsArgs    bool
	SafeWhenFrozen bool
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

type commandNotFoundError struct{ name string }

func (e commandNotFoundError) Error() string { return "unsupported command: " + e.name }

func handleMessage(msg message, state *agentState, bw *bufio.Writer) error {
	result, err := dispatchMessage(msg, state)
	if err != nil {
		class := "GenericError"
		var notFound commandNotFoundError
		if errors.As(err, &notFound) {
			class = "CommandNotFound"
		}
		return writeResponse(bw, errorEnvelope{
			Err: qgaError{Class: class, Desc: err.Error()},
			ID:  msg.ID,
		}, false)
	}
	if !commandHasSuccessResponse(msg.Execute) {
		return bw.Flush()
	}
	return writeResponse(bw, returnEnvelope{Val: result.Response, ID: msg.ID}, result.WriteDelimiter)
}

func writeResponse(bw *bufio.Writer, response any, delimited bool) error {
	raw, err := json.Marshal(response)
	if err != nil {
		return err
	}
	if delimited {
		if err := bw.WriteByte(syncDelimiter); err != nil {
			return err
		}
	}
	if _, err := bw.Write(raw); err != nil {
		return err
	}
	if _, err := bw.WriteString("\r\n"); err != nil {
		return err
	}
	return bw.Flush()
}

func dispatchMessage(msg message, state *agentState) (commandResult, error) {
	definition, ok := lookupCommands()[msg.Execute]
	if !ok {
		return commandResult{}, commandNotFoundError{msg.Execute}
	}
	if state != nil && state.freezeStatus == guestFsfreezeStatusFrozen && !definition.SafeWhenFrozen {
		return commandResult{}, fmt.Errorf("command %s is disabled while filesystems are frozen", msg.Execute)
	}
	if !definition.AcceptsArgs {
		if err := parseArgs(msg.Arguments, &struct{}{}); err != nil {
			return commandResult{}, err
		}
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
	case "guest-shutdown", "guest-suspend-disk", "guest-suspend-ram", "guest-suspend-hybrid":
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
		guestNetworkGetInterfacesCommand(),
		guestNetworkGetRouteCommand(),
		guestShutdownCommand(),
		guestSuspendDiskCommand(),
		guestSuspendRAMCommand(),
		guestSuspendHybridCommand(),
		guestFileOpenCommand(),
		guestFileCloseCommand(),
		guestFileReadCommand(),
		guestFileWriteCommand(),
		guestFileSeekCommand(),
		guestFileFlushCommand(),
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
	var fields map[string]json.RawMessage
	if len(raw) != 0 {
		if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
			return errors.New("invalid arguments: expected an object")
		}
	}
	target := reflect.ValueOf(out).Elem()
	for i := 0; i < target.NumField(); i++ {
		name, optional := strings.CutSuffix(target.Type().Field(i).Tag.Get("json"), ",omitempty")
		value, ok := fields[name]
		if !ok {
			if !optional {
				return fmt.Errorf("missing argument %q", name)
			}
			continue
		}
		delete(fields, name)
		if string(value) == "null" {
			return fmt.Errorf("invalid argument %q: null is not permitted", name)
		}
		field := target.Field(i)
		if field.Kind() == reflect.Slice && field.Type().Elem().Kind() == reflect.String {
			var elements []*string
			if err := json.Unmarshal(value, &elements); err != nil {
				return fmt.Errorf("invalid argument %q: %w", name, err)
			}
			for _, element := range elements {
				if element == nil {
					return fmt.Errorf("invalid argument %q: null list element", name)
				}
			}
		}
		if err := json.Unmarshal(value, field.Addr().Interface()); err != nil {
			return fmt.Errorf("invalid argument %q: %w", name, err)
		}
	}
	for name := range fields {
		return fmt.Errorf("unexpected argument %q", name)
	}
	return nil
}

func decodeMessage(raw json.RawMessage) (message, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return message{}, errors.New("invalid request: expected an object")
	}
	msg := message{ID: fields["id"], Arguments: fields["arguments"]}
	if err := json.Unmarshal(fields["execute"], &msg.Execute); err != nil || string(fields["execute"]) == "null" {
		return msg, errors.New("invalid request: expected string member \"execute\"")
	}
	for name := range fields {
		switch name {
		case "execute", "arguments", "id":
		default:
			return msg, fmt.Errorf("unexpected request member %q", name)
		}
	}
	if len(msg.Arguments) > 0 && msg.Arguments[0] != '{' {
		return msg, errors.New("invalid request: expected object member \"arguments\"")
	}
	return msg, nil
}
