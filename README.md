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
- `guest-network-get-interfaces`
- `guest-network-get-route`
- `guest-shutdown`
- `guest-suspend-disk`
- `guest-suspend-ram`
- `guest-suspend-hybrid`
- `guest-file-open`
- `guest-file-close`
- `guest-file-read`
- `guest-file-write`
- `guest-file-seek`
- `guest-file-flush`
- `guest-fsfreeze-freeze`
- `guest-fsfreeze-freeze-list`
- `guest-fsfreeze-thaw`
- `guest-fsfreeze-status`
- `guest-fstrim`
- `guest-exec`
- `guest-exec-status`

## Commands not implemented

Any command outside the supported list returns a `CommandNotFound` error.
The reference's Windows-only `guest-get-devices` is not advertised on Linux.

Not implemented command groups include:

- vCPU/memory control APIs: `guest-get-vcpus`, `guest-set-vcpus`, `guest-get-memory-blocks`, `guest-set-memory-blocks`, `guest-get-memory-block-info`
- Other QGA APIs: `guest-set-user-password`, `guest-ssh-get-authorized-keys`, `guest-ssh-add-authorized-keys`, `guest-ssh-remove-authorized-keys`

## Behavioral notes

- `guest-shutdown` intentionally does not send a success response body.
- `guest-info` returns `supported_commands` metadata, including each command's `success-response` behavior.
- `guest-sync` and `guest-sync-delimited` accept an incoming `0xFF` parser reset; the latter also prefixes its reply with `0xFF`. QMP request IDs are echoed separately from the sync cookie.
- While filesystems are frozen, only sync, ping, info, freeze status, and thaw are enabled.
- `guest-suspend-*` commands use only the kernel interface; they don't run `systemctl` or pm-utils. Disk and RAM write `disk` or `mem` to `/sys/power/state`. Hybrid sets `/sys/power/disk` to `suspend`, writes `disk`, then restores the previous hibernation mode. A mode is supported only if the kernel lists it, and an unsupported mode returns an error without writing anything. Like `guest-shutdown`, they send no reply on success. The agent waits for the kernel write, so failures are reported. Hibernation needs a swap/resume device, which gokrazy doesn't configure by default. Before RAM or hybrid suspend, the host should confirm `wakeup-suspend-support` via `query-current-machine`, and should send `guest-sync` after resume. The suspend commands are disabled while filesystems are frozen.
- `guest-file-*` commands accept absolute guest paths and are governed only by the agent's Linux permissions. `guest-file-open` supports the POSIX `fopen` modes (`r`, `w`, `a`, their `+` variants, and the `b` spellings; default `r`) and creates new files with mode `0666`, regardless of umask. Files are opened non-blocking, so FIFOs and devices report `EAGAIN` instead of stalling the agent.
- File handles are opaque integers that are never reused. Up to 128 can be open at once. They remain valid across transport reconnects and `0xFF` resets until `guest-file-close` or agent exit. The commands are disabled while filesystems are frozen.
- `guest-file-read` defaults to 4 KiB and allows up to 48 MiB per call. A single request, including a `guest-file-write` payload, is limited to 64 MiB, matching QEMU's JSON request limit. Oversized requests receive an error, and the agent resumes at the next line or `0xFF`. `guest-file-flush` succeeds for any open handle, because writes are unbuffered; it does not `fsync`.
- `guest-exec` accepts the legacy boolean and the `none`, `stdout`, `stderr`, `separated`, and `merged` capture modes. The first status call that reports an exited process consumes its result. The agent bounds execution time, I/O, and how long it retains results under registry pressure.

## Testing

Run:

- `go test ./...`
- `go test -race ./...`
