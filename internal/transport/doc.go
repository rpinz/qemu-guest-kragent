// Package transport finds and opens the QEMU Guest Agent virtio-serial port
// (org.qemu.guest_agent.0) and reads it without busy-waiting when the host
// side is disconnected.
//
// All system calls go through [Env], so tests can substitute fakes.
package transport
