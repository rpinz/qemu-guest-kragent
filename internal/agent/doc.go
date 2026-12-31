// Package agent is the qemu-guest-kragent program: it parses flags, waits for
// the virtio-serial port, and runs QGA sessions on it, reconnecting after
// errors. It builds a [qga.Registry] and [qga.Dispatcher] from the commands a
// [commands.Service] exports and serves them over [transport] with a
// [qga.Server]. The Service lives for the whole process, so guest-file
// handles and guest-exec results survive reconnects.
//
// Release builds stamp the guest-info version with
//
//	-ldflags "-X github.com/rpinz/qemu-guest-kragent/internal/agent.firmwareVersion=..."
package agent
