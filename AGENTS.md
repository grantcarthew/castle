# Castle: Home Device Control

Cross-platform desktop GUI app for controlling home devices on the local network. The first device is a Philips CX3550 pedestal fan (power on and off).

See https://agents.md/ for the AGENTS.md specification.

## Status

Pre-implementation. The repository holds `LICENSE`, device protocol references in `docs/`, and reference sources in `.agents/context/`. There is no Go module, code, build or tests yet.

## Reference Sources

Cloned reference repositories (MyGo and the device protocol sources) live in `.agents/context/`, laid out like `~/.agents/context`. See `.agents/context/AGENTS.md`. Start with `.agents/context/index.csv`, then `.agents/context/indexes/<directory>.csv`. The clones are git-ignored; `.agents/context/refresh-context` clones missing ones, updates the rest from `repos.csv`, and fetches the RFCs in `docs.csv` into `docs/`.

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
- MyGo postdates most model training data. Read its docs (`.agents/context/mygo/docs/ui/`) before writing UI code; do not rely on memory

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

- The only working client so far is the Python `aioairctrl` 0.3.1 (https://github.com/kongo09/aioairctrl, local copy in `.agents/context/aioairctrl`). Castle needs a Go port of its sync handshake, encryption and request format
- No Go library for this protocol is known. Choice of Go CoAP library is undecided; `plgd-dev/go-coap` (clone in `.agents/context/go-coap`) is the main candidate
- Use `aioairctrl` as the reference for behaviour and for manual testing:

```bash
uvx aioairctrl -H 172.30.1.228 status --json
uvx aioairctrl -H 172.30.1.228 set -I D03102=1
uvx aioairctrl -D -H 172.30.1.228 set -I D03102=0   # -D shows REQUEST and RESPONSE
```

## Device: Elgato Key Light Air (two panels)

Full protocol reference: [docs/elgato-key-light-air.md](docs/elgato-key-light-air.md). Read it before any light work.

Essentials:

| Light | IP | MAC | Serial |
|---|---|---|---|
| Right | 172.30.1.52 | 3C:6A:9D:16:46:04 | CW43J1A09061 |
| Left | 172.30.1.53 | 3C:6A:9D:16:46:05 | CW43J1A09062 |

- Addresses are static Kea DHCP reservations. Do not rely on mDNS (`_elg._tcp`); it is unreliable on these lights
- Protocol: plain HTTP on TCP 9123, JSON, no authentication. Base URL `http://<ip>:9123/elgato`
- Power: `PUT /elgato/lights` with `{"numberOfLights":1,"lights":[{"on":1}]}` (0 for off). The response is the new state; no read-back needed
- Out-of-range values return 200 with the state unchanged. Compare the returned state with the request
- One request at a time per light. Different lights can run in parallel
- The light accepts at most 19 TCP connections and never closes idle ones. Close the connection after every request (`Transport.DisableKeepAlives = true` in Go)
- Timeout about 8 s, one retry. No wake-up request needed for a light that is on
- Requests with an `Origin` header get 403. Native Go clients send none
- Brightness 0 and 1 look off; offer 2 to 100. Temperature is in mireds, 143 to 344
- `durationMs` is ignored. There is no restart endpoint; a stuck light needs a power cycle at the wall
- Never call `/elgato/uart`, `/elgato/factory-reset`, `PUT /elgato/wifi-info` or `/elgato/firmware-update/*`

Manual testing:

```bash
curl -s http://172.30.1.52:9123/elgato/lights
curl -s -X PUT -H "Content-Type: application/json" -d '{"numberOfLights":1,"lights":[{"on":1}]}' http://172.30.1.52:9123/elgato/lights
```

## Todo

- Elgato off-state idle test: after the lights have been off for several hours, time the first request to each (for example a GET of `/elgato/lights`). Lights that were on answered within 0.1 s after 16 hours idle; the off state, where WiFi power saving is most likely, is untested. Record the result in the doc's Test Log and close its Open Question

## Go Conventions

Load the Go design guide before scaffolding or writing Go code:

```bash
start get golang/design/cli
```

It targets CLIs. Apply its project layout, package structure and code conventions to castle; skip the CLI-specific parts unless castle gains a CLI.

## Conventions

- Commit only when asked. Use Scoped Commits (https://scopedcommits.com): `<scope>: <description>`
- Australian English in prose and user-facing text
- Testing against the real fan or lights changes physical state. Confirm with the user before sending commands to them
