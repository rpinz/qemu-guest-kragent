# qemu-guest-kragent

`qemu-guest-kragent` is a Go QEMU Guest Agent implementation for gokrazy VMs running under QEMU/Proxmox.

Install in a gokrazy appliance config:

`gok add github.com/rpinz/qemu-guest-kragent`

Use this package path in gokrazy instance config:

`github.com/rpinz/qemu-guest-kragent`

## Current implementation status

- `guest-info` firmware version is `0.0.1`.
- Commands are dispatched through a centralized registry with one handler per `command_guest_*.go` implementation.
- Runtime now retries device/session failures and can recover from malformed JSON command payloads (up to a per-session limit).
- `guest-exec` and `guest-exec-status` include bounded I/O capture, bounded input size, process timeout handling, and active process limits.

## Supported commands

The following commands are implemented and registered:

- `guest-sync-delimited`
- `guest-sync`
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

## Commands not implemented

Any command outside the supported list returns an error:

`unsupported command: <command-name>`

Not implemented command groups include:

- QGA file APIs: `guest-file-open`, `guest-file-close`, `guest-file-read`, `guest-file-write`, `guest-file-seek`, `guest-file-flush`, `guest-file-remove`
- Guest suspend APIs: `guest-suspend-disk`, `guest-suspend-ram`, `guest-suspend-hybrid`
- vCPU/memory control APIs: `guest-get-vcpus`, `guest-set-vcpus`, `guest-get-memory-blocks`, `guest-set-memory-blocks`, `guest-get-memory-block-info`
- Other common QGA APIs: `guest-set-user-password`, `guest-fsfreeze-hook`

## Behavioral notes

- `guest-shutdown` intentionally does not send a success response body.
- `guest-info` returns `supported_commands` metadata, including each command's `success-response` behavior.

## Testing

Run:

- `go test ./...`
- `go test -race ./...`
