// Package qga implements the QEMU Guest Agent wire protocol: request framing
// (including the 0xFF parser reset), request and response envelopes, argument
// validation, and dispatch to registered commands.
//
// It knows nothing about devices or about what commands do. A [Server] reads
// requests from any [io.Reader] and writes replies to any [io.Writer]; a
// [Registry] holds the [Command] definitions it dispatches to.
package qga
