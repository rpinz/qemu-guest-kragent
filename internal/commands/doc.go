// Package commands implements the QEMU Guest Agent commands, one
// command_guest_*.go file per command, together with the state they share:
// guest-exec processes, guest-file handles, and the filesystem freeze state.
//
// A [Service] owns that state and exports its commands as [qga.Command]
// values from [Service.Commands]; the agent builds the registry and
// dispatcher from them. Every interaction with the system
// (files under /proc and /sys, ioctls, the clocks, reboot) goes through [Env],
// so tests run commands against temp files and fakes; [DefaultEnv] uses the
// real system.
package commands
