# Castle: Home Device Control

Cross-platform desktop GUI app for controlling home devices on the local network. The first device is a Philips CX3550 pedestal fan (power on and off).

See https://agents.md/ for the AGENTS.md specification.

## Status

Pre-implementation. The repository holds only `LICENSE` and `docs/`. There is no Go module, code, build or tests yet.

## Requirements

- Fast start-up is the top priority: the window must be usable almost instantly
- Cross-platform: Linux, macOS, Windows
- Local network control only, no cloud services
- Initial scope: turn the CX3550 fan on and off

## Technology

| Item | Choice | Notes |
|---|---|---|
| Language | Go 1.27+ | Go 1.27.3 installed locally |
| GUI | MyGo (https://mygo.run, https://github.com/egoist/mygo) | Use the native UI (`ui` package), not the webview frontend |
| CGO | None | MyGo needs no CGO |
| License | MPL-2.0 | See `LICENSE` |

MyGo constraints:

- Native UI windows draw on the GPU without a webview, which gives instant start-up. A webview frontend would cost start-up time and need Bun and system webview libraries
- MyGo is young (repo created 2026-09, `v1.0.0-beta.10` on 2026-12-09, several releases a day). Pin an exact version in `go.mod` and expect API changes when upgrading
- MyGo postdates most model training data. Read its docs before writing UI code; do not rely on memory

## Device: Philips CX3550 Fan

Full protocol reference: [docs/philips-fan-cx3550.md](docs/philips-fan-cx3550.md). Read it before any device work.

Essentials:

- Address: 172.30.1.228 (DHCP, no static mapping yet), MAC 88:A6:8D:BB:7A:E9
- Protocol: Philips encrypted CoAP on UDP 5683, no TCP ports, no LAN authentication
- Power: write `D03102` = 1 (on) or 0 (off). Power on restores the previous mode
- The fan replies `{"status":"success"}` to every write, valid or not. Verify by reading status
- About half of requests can be dropped. Use timeouts (about 45 s per attempt in testing) and up to 3 retries
- Do not hold or repeatedly reopen status-observe subscriptions; stale ones block status reads until the fan is power-cycled
- Write only the keys documented as tested. Writing unknown or report-only keys has desynced the fan before

Protocol implementation:

- The only working client so far is the Python `aioairctrl` 0.3.1 (https://github.com/kongo09/aioairctrl). Castle needs a Go port of its sync handshake, encryption and request format
- No Go library for this protocol is known. Choice of Go CoAP library is undecided
- Use `aioairctrl` as the reference for behaviour and for manual testing:

```bash
uvx aioairctrl -H 172.30.1.228 status --json
uvx aioairctrl -H 172.30.1.228 set -I D03102=1
uvx aioairctrl -D -H 172.30.1.228 set -I D03102=0   # -D shows REQUEST and RESPONSE
```

## Go Conventions

Load the Go design guide before scaffolding or writing Go code:

```bash
start get golang/design/cli
```

It targets CLIs. Apply its project layout, package structure and code conventions to castle; skip the CLI-specific parts unless castle gains a CLI.

## Conventions

- Commit only when asked. Use Scoped Commits (https://scopedcommits.com): `<scope>: <description>`
- Australian English in prose and user-facing text
- Testing against the real fan changes physical state. Confirm with the user before sending commands to it
