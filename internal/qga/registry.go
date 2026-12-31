package qga

import "encoding/json"

// Result is a successful command's reply.
type Result struct {
	// Response is marshaled as the reply's "return" member.
	Response any
	// Delimit prefixes the reply with SyncDelimiter (guest-sync-delimited).
	Delimit bool
}

// Handler runs a command. args is the request's "arguments" object, or nil.
type Handler func(args json.RawMessage) (Result, error)

// Command defines one QGA command.
type Command struct {
	Name   string
	Handle Handler
	// AcceptsArgs must be set for commands that take arguments; otherwise any
	// argument is rejected before the handler runs.
	AcceptsArgs bool
	// SafeWhenFrozen keeps the command enabled while filesystems are frozen.
	SafeWhenFrozen bool
	// NoSuccessResponse suppresses the reply on success, as for
	// guest-shutdown and guest-suspend-*. Errors are still reported.
	NoSuccessResponse bool
}

// Metadata describes a command in guest-info's supported_commands.
type Metadata struct {
	Enabled         bool   `json:"enabled"`
	Name            string `json:"name"`
	SuccessResponse bool   `json:"success-response"`
}

// Registry is an immutable, ordered set of commands.
type Registry struct {
	commands []Command
	byName   map[string]Command
}

// NewRegistry panics on an empty name, a nil handler, or a duplicate name:
// those are programming errors, caught by any test that builds the registry.
func NewRegistry(commands []Command) *Registry {
	byName := make(map[string]Command, len(commands))
	for _, c := range commands {
		if c.Name == "" {
			panic("empty command name")
		}
		if c.Handle == nil {
			panic("nil command handler for " + c.Name)
		}
		if _, exists := byName[c.Name]; exists {
			panic("duplicate command registration: " + c.Name)
		}
		byName[c.Name] = c
	}
	return &Registry{commands: commands, byName: byName}
}

// Lookup returns the named command.
func (r *Registry) Lookup(name string) (Command, bool) {
	c, ok := r.byName[name]
	return c, ok
}

// Metadata lists every command in registration order. While frozen, only
// commands marked SafeWhenFrozen are enabled.
func (r *Registry) Metadata(frozen bool) []Metadata { return Describe(r.commands, frozen) }

// Describe lists commands in order as guest-info reports them. While frozen,
// only commands marked SafeWhenFrozen are enabled.
func Describe(commands []Command, frozen bool) []Metadata {
	out := make([]Metadata, 0, len(commands))
	for _, c := range commands {
		out = append(out, Metadata{
			Enabled:         !frozen || c.SafeWhenFrozen,
			Name:            c.Name,
			SuccessResponse: !c.NoSuccessResponse,
		})
	}
	return out
}
