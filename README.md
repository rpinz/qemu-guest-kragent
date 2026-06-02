# qemu-guest-kragent

If you're deploying [gokrazy](https://gokrazy.org/) VMs in QEMU and want to see the [Proxmox PVE](https://www.proxmox.com/en/proxmox-ve) web UI or whatever to show your VM's IP address(es), use this. It's like the regular `qemu-guest-kragent` but doesn't do as much.

It's written in Go so works in the gokrazy world: `gok add github.com/rpinz/qemu-guest-kragent` to your gokrazy appliance config.

Use this package path in gokrazy instance config:

`github.com/rpinz/qemu-guest-kragent`

Supported commands include:

- `guest-sync`
- `guest-sync-delimited`
- `guest-ping`
- `guest-info`
- `guest-get-time`
- `guest-set-time`
- `guest-get-host-name`
- `guest-get-timezone`
- `guest-get-users`
- `guest-get-osinfo`
- `guest-get-fsinfo`
- `guest-get-load`
- `guest-get-cpustats`
- `guest-get-diskstats`
- `guest-get-disks`
- `guest-get-devices`
- `guest-network-get-interfaces`
- `guest-network-get-route`
- `guest-shutdown`
- `guest-fsfreeze-freeze`
- `guest-fsfreeze-freeze-list`
- `guest-fsfreeze-thaw`
- `guest-fsfreeze-status`
- `guest-fstrim`
- `guest-exec`
- `guest-exec-status`

Implementation note: each command is implemented in its own `command_guest_*.go` file with matching `*_test.go` coverage.
