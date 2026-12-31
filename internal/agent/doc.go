// Package agent is the qemu-guest-kragent program: it parses flags, waits for
// the virtio-serial port, and runs QGA sessions on it, reconnecting after
// errors. It wires [transport] to a [qga.Server] that dispatches to a
// [commands.Service], which lives for the whole process, so guest-file
// handles and guest-exec results survive reconnects.
//
// Release builds stamp the guest-info version with
//
//	-ldflags "-X github.com/rpinz/qemu-guest-kragent/internal/agent.firmwareVersion=..."
package agent
