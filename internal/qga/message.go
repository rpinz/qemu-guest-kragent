package qga

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
)

// SyncDelimiter resets the request parser when received and prefixes the
// reply to guest-sync-delimited.
const SyncDelimiter byte = 0xff

// Message is one decoded request.
type Message struct {
	Execute   string
	Arguments json.RawMessage
	ID        json.RawMessage
}

type returnEnvelope struct {
	Val any             `json:"return"`
	ID  json.RawMessage `json:"id,omitempty"`
}

type errorEnvelope struct {
	Err errorBody       `json:"error"`
	ID  json.RawMessage `json:"id,omitempty"`
}

type errorBody struct {
	Class string `json:"class"`
	Desc  string `json:"desc"`
}

// Error classes reported to the host.
const (
	ClassGenericError    = "GenericError"
	ClassCommandNotFound = "CommandNotFound"
)

// CommandNotFoundError reports a request for an unregistered or disabled command.
type CommandNotFoundError struct {
	Name     string
	Disabled bool
}

func (e CommandNotFoundError) Error() string {
	if e.Disabled {
		return "command " + e.Name + " is disabled while filesystems are frozen"
	}
	return "unsupported command: " + e.Name
}

// DecodeMessage validates one request object. On error, the returned Message
// still carries the request id when it could be read.
func DecodeMessage(raw json.RawMessage) (Message, error) {
	var fields map[string]json.RawMessage
	if err := jsonv2.Unmarshal(raw, &fields); err != nil || fields == nil {
		if syntax, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
			return Message{}, fmt.Errorf("invalid request: %w", syntax)
		}
		return Message{}, errors.New("invalid request: expected an object")
	}
	msg := Message{ID: fields["id"], Arguments: fields["arguments"]}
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
