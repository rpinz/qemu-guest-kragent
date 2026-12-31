// Command qemu-guest-kragent is a QEMU Guest Agent for gokrazy VMs.
//
// This root package keeps existing gokrazy configs that reference
// github.com/rpinz/qemu-guest-kragent working; new configs should use
// github.com/rpinz/qemu-guest-kragent/cmd/qemu-guest-kragent.
package main

import "github.com/rpinz/qemu-guest-kragent/internal/agent"

func main() {
	agent.Main()
}
