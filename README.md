# qemu-guest-kragent

`qemu-guest-kragent` is a Go QEMU Guest Agent implementation for gokrazy VMs running under QEMU/Proxmox.

Install in a gokrazy appliance config:

`gok add github.com/rpinz/qemu-guest-kragent/cmd/qemu-guest-kragent`

Use this package path in gokrazy instance config:

`github.com/rpinz/qemu-guest-kragent/cmd/qemu-guest-kragent`

The root package, `github.com/rpinz/qemu-guest-kragent`, builds the same program, so existing configs that use it keep working.

## Layout

- `cmd/qemu-guest-kragent`: the program's entry point. It calls `agent.Main`.
- `internal/agent`: flags, device discovery and reconnects, and wiring of the packages below. It holds the `firmwareVersion` stamp.
- `internal/qga`: the QGA wire protocol: framing and `0xFF` resets, request size and malformed-request limits, envelopes and error classes, argument validation, and the command registry and dispatcher.
- `internal/transport`: finding and opening the `org.qemu.guest_agent.0` virtio-serial port, and reading it with edge-triggered epoll.
- `internal/commands`: one `command_guest_*.go` file per QGA command, and the state they share (exec processes, file handles, freeze state). `(*Service).Commands()` exports them; `agent` builds the registry and dispatcher.
- `e2e`: gokrazy-in-QEMU end-to-end test (build tag `e2e`).
- `scripts`: the coverage gate and release checks used by CI.

`agent` imports the other three packages, and `commands` imports `qga`; nothing else imports another internal package. Each package's system calls go through an injected `Env` struct, so tests use fakes instead of package-level hooks. See [CONTRIBUTING.md](CONTRIBUTING.md) to add a command.

## Development, CI, and releases

`make help` lists the targets. Tool versions are pinned in the `Makefile`, and CI runs the same targets. `go.mod` requires Go 1.27 for consumers, and its `toolchain go1.27.5` line pins the exact Go that CI and releases use. Workflow actions are pinned to commit SHAs, and runners to `ubuntu-26.04`. Dependabot proposes updates weekly.

- `make ci` runs the local gates: `go mod tidy`, golangci-lint for linux/amd64, arm64, arm, and 386, race tests with a coverage gate (`COVERAGE_MIN`, default 90%, for the total and for each non-`main` package; see `scripts/check-coverage.sh`), 32-bit tests, govulncheck, actionlint, and shellcheck. golangci-lint includes gosec; `.golangci.yml` explains the excluded rules.
- `make e2e` builds a gokrazy image from this checkout with `gok`, boots it under `qemu-system-x86_64` with a QGA virtio-serial channel, and drives the agent from the host. It runs sync, ping, info, file I/O, and other commands, and ends with `guest-shutdown`, which must power off the VM. It boots both amd64 gokrazy kernels: `gokrazy/kernel.amd64` (upstream, for PCs and VMs) and `rtr7/kernel` (used by gokrazy's QEMU guide). The kernels and gokrazy modules are pinned in the test, so results change only when you bump them. It needs `gok` (`make install-gok`) and QEMU, and uses KVM when available. The test also checks that gokrazy's `GoBuildFlags` can stamp the `guest-info` version: `"GoBuildFlags": ["-ldflags=-X github.com/rpinz/qemu-guest-kragent/internal/agent.firmwareVersion=1.2.3"]`.
- `make snapshot` builds the release artifacts locally with GoReleaser without publishing them.

GitHub Actions:

- **CI** (`ci.yml`) runs on pull requests and pushes to `main`. It runs lint, race tests on amd64 and arm64 runners (on the `go.mod` Go version and on the latest stable Go), 32-bit tests, the gokrazy QEMU e2e test, and a GoReleaser snapshot build whose assets are checked by `scripts/check-release-assets.sh`.
- **Security** (`security.yml`) runs on pull requests, pushes, and weekly. It runs govulncheck and CodeQL (`security-extended`).
- **Release** (`release.yml`) starts when you push a `vX.Y.Z` tag. `scripts/check-release-preconditions.sh` first requires the tagged commit to be on `main` with a passing CI run. GoReleaser then creates a **draft** release containing static binaries for linux/amd64, arm64, and arm (`GOARM=6`) stamped with the version, SPDX SBOMs, and `SHA256SUMS`. The workflow verifies the asset set and adds build provenance attestations.
- **Post-release** (`post-release.yml`) runs when a maintainer publishes the draft. It downloads the published assets and verifies their checksums, version stamps, and attestations.

gokrazy builds packages from Go source, so it doesn't use the release binaries. To pin a release, use `gok add github.com/rpinz/qemu-guest-kragent/cmd/qemu-guest-kragent@vX.Y.Z`. The binaries are for non-gokrazy Linux guests, or as a verifiable reference build. To verify one by hand, run `gh attestation verify qemu-guest-kragent_linux_arm64 --repo rpinz/qemu-guest-kragent`.

## Current implementation status

- `guest-info` firmware version is `0.0.1` in source builds; release binaries report their tag.
- Commands are dispatched through a central registry (`internal/qga`), with one handler per `internal/commands/command_guest_*.go` file.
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

- `guest-shutdown` sends no reply on success and reports errors returned by the kernel reboot syscall.
- `guest-info` returns `supported_commands` metadata, including each command's `success-response` behavior.
- `guest-sync` and `guest-sync-delimited` accept an incoming `0xFF` parser reset; the latter also prefixes its reply with `0xFF`. QMP request IDs are echoed separately from the sync cookie.
- While filesystems are frozen, only sync, ping, info, freeze status, and thaw are enabled.
- Like upstream Linux QGA, the agent ignores `SIGINT` and `SIGTERM` while filesystems are frozen so the host can still thaw them. Send the stop signal again after thawing.
- `guest-get-fsinfo` reports backing disk addresses from Linux sysfs when available. If capacity cannot be read, the mount is still listed without its capacity fields.
- `guest-suspend-*` commands use only the kernel interface; they don't run `systemctl` or pm-utils. Disk and RAM write `disk` or `mem` to `/sys/power/state`. Hybrid sets `/sys/power/disk` to `suspend`, writes `disk`, then restores the previous hibernation mode. A mode is supported only if the kernel lists it, and an unsupported mode returns an error without writing anything. Like `guest-shutdown`, they send no reply on success. The agent waits for the kernel write, so failures are reported. Hibernation needs a swap/resume device, which gokrazy doesn't configure by default. Before RAM or hybrid suspend, the host should confirm `wakeup-suspend-support` via `query-current-machine`, and should send `guest-sync` after resume. The suspend commands are disabled while filesystems are frozen.
- `guest-file-*` commands accept absolute guest paths and are governed only by the agent's Linux permissions. `guest-file-open` supports the POSIX `fopen` modes (`r`, `w`, `a`, their `+` variants, and the `b` spellings; default `r`) and creates new files with mode `0666`, regardless of umask. Files are opened non-blocking, so FIFOs and devices report `EAGAIN` instead of stalling the agent.
- File handles are opaque integers that are never reused. Up to 128 can be open at once. They remain valid across transport reconnects and `0xFF` resets until `guest-file-close` or agent exit. The commands are disabled while filesystems are frozen.
- `guest-file-read` defaults to 4 KiB and allows up to 48 MiB per call. A single request, including a `guest-file-write` payload, is limited to 64 MiB, matching QEMU's JSON request limit. Oversized requests receive an error, and the agent resumes at the next line or `0xFF`. `guest-file-flush` succeeds for any open handle, because writes are unbuffered; it does not `fsync`.
- `guest-exec` accepts the legacy boolean and the `none`, `stdout`, `stderr`, `separated`, and `merged` capture modes. The first status call that reports an exited process consumes its result. The agent bounds execution time, I/O, and how long it retains results under registry pressure.

## Testing

Run:

- `go test ./...`
- `go test -race ./...`
- `make ci` for every gate CI runs, and `make e2e` for the gokrazy QEMU test.

`internal/agent/golden_test.go` replays a fixed QGA transcript through the whole agent and compares every reply byte for byte with `internal/agent/testdata/golden_protocol.txt`. If a change alters a reply on purpose, regenerate the file with `go test ./internal/agent -run Golden -update-golden` and review the diff.
