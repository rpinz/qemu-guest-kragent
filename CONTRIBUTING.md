# Contributing

## Before you send a change

- `make ci` runs every gate CI runs, except the end-to-end test: `go mod tidy`, golangci-lint for linux/amd64, arm64, arm, and 386, race tests, the coverage gate, 32-bit tests, govulncheck, actionlint, and shellcheck.
- `make e2e` boots the agent in a gokrazy VM under QEMU and drives it from the host. Run it when you change the protocol, the transport, or a command's behavior. It needs `gok` (`make install-gok`) and QEMU.
- The coverage gate (`scripts/check-coverage.sh`) requires `COVERAGE_MIN` (default 90%) both in total and for each non-`main` package. If a package can't honestly reach it, add an override with a reason in the script rather than writing tests that only execute lines.

## Layout and layer rules

| Package | Owns | May import |
| --- | --- | --- |
| `internal/qga` | Wire protocol: framing, `0xFF` resets, size and malformed-request limits, envelopes, error classes, `ParseArgs`, `Registry`, `Dispatcher`, `Server` | nothing internal |
| `internal/transport` | Finding, opening, and reading the virtio-serial port | nothing internal |
| `internal/commands` | The QGA commands and their shared state (`Service`); exports them from `(*Service).Commands()` | `qga` |
| `internal/agent` | Flags, device retries, reconnects, and wiring: builds the registry and dispatcher from `Commands()` | `qga`, `transport`, `commands` |

`cmd/qemu-guest-kragent` and the root `main.go` only call `agent.Main`.

Don't add package-level variables for tests to swap. Each package has an `Env` struct that holds its system interactions, with a `DefaultEnv()` that uses the real system. Tests build an `Env` with fakes, so they can call `t.Parallel()`.

## Adding a QGA command

1. Create `internal/commands/command_guest_<name>.go` with:
   - a `(s *Service) guest<Name>Command() qga.Command` constructor, and
   - a `(s *Service) handleGuest<Name>(raw json.RawMessage) (qga.Result, error)` handler.

   Parse arguments with `qga.ParseArgs`, which rejects unknown, missing, and `null` members the way QEMU's agent does. Use `omitempty` for optional members.
2. Set the `qga.Command` fields:
   - `AcceptsArgs: true` if the command takes arguments. Otherwise the dispatcher rejects any arguments.
   - `SafeWhenFrozen: true` only if the command can run while filesystems are frozen, without writing to them.
   - `NoSuccessResponse: true` if QEMU's agent sends no reply on success, as with `guest-shutdown` and `guest-suspend-*`. `guest-info` reports it as `success-response: false`.
   - Return `qga.Result{Delimit: true}` only for replies that must start with `0xFF`, as with `guest-sync-delimited`.
3. Reach the system only through `s.env`. If the command needs something new, such as a file path, a syscall, or a clock, add a field to `commands.Env`, set it in `DefaultEnv`, and fake it in `testEnv` (`internal/commands/env_test.go`). A fake that changes the system should fail the test unless the test replaces it.
4. Add the command to `(*Service).Commands()` in `internal/commands/commands.go`. The order there is the order `guest-info` reports.
5. Add `internal/commands/command_guest_<name>_test.go`. Build a service with `newTestService(t, func(env *Env) { ... })` and call the command with `dispatch(s, "guest-<name>", args)`, so the test also covers argument checks and frozen-state gating. Cover the success path, the argument errors, and each system error.
6. Add the command to the golden transcript in `internal/agent/golden_test.go`, regenerate `testdata/golden_protocol.txt` with `go test ./internal/agent -run Golden -update-golden`, and check that the diff contains only your command. The golden test catches any unintended change to existing replies.
7. Add the command to "Supported commands" in `README.md`, and describe any behavior that differs from QEMU's agent under "Behavioral notes".

## Releases

Releases are cut by pushing a `vX.Y.Z` tag on a `main` commit whose CI run passed. The release workflow creates a draft GitHub release with static binaries, SBOMs, `SHA256SUMS`, and build provenance attestations. Publishing the draft starts the post-release verification. See "Development, CI, and releases" in `README.md` for details, and run `make snapshot` to build the artifacts locally.
