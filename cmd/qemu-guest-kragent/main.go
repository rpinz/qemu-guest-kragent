// Command qemu-guest-kragent is a QEMU Guest Agent for gokrazy VMs running
// under QEMU or Proxmox.
package main

import "github.com/rpinz/qemu-guest-kragent/internal/agent"

func main() {
	agent.Main()
}
