# Castle: Home Device Control

Desktop GUI app for controlling home devices on the local network: two Elgato Key Light Air panels and a Philips CX3550 pedestal fan.

See https://agents.md/ for the AGENTS.md specification.

## Status

The lights panel works: power, brightness and warmth, for both lights together or each alone, and identify for each alone. The "All devices" buttons above the panels turn the lights and the fan on or off; they are not yet tried on the real devices. The fan panel works: power, mode, rotation, timer and beep. The owner checked it on the real fan on 2026-12-17.

## Layout

| Path | Holds |
|---|---|
| `cmd/castle/` | Thin `main`: lock, paths, window |
| `internal/ui/` | Model (signals), loading after the first frame, views, one file per panel, and the device controllers. `light.go` is one light's request queue and state; `lightscontroller.go` is the refresh timer and the rules for controls that drive several lights; `look.go` is the colours, icons, device tiles and slider drawing; `fancontroller.go` is the fan's state, when its state is read, and the rules that confirm or fail a write; `master.go` is the "All devices" power |
| `internal/elgato/` | HTTP client for one light |
| `internal/philips/` | Encrypted CoAP client for the fan. `client.go` is the socket, handshake and receive loop; `status.go` the status reads; `write.go` the write queue; `state.go` the settings and the list of allowed values |
| `internal/config/` | Config schema and default file, loading, directories, state file |
| `mygo.json` | App identity and build settings |
| `resources/` | `icon.svg` is the source of `icon.png`, from which MyGo makes the icon of every platform |
| `docs/` | Device protocol references |

Device clients go in their own `internal` packages and know nothing about the UI.

## Build and Test

The MyGo CLI is a Go tool pinned in `go.mod`; do not install it separately.

```bash
go tool mygo build          # build/linux-amd64/castle
go tool mygo dev            # run with live reload
go test ./...
go vet ./... && go tool mygo vet . && golangci-lint run
GOOS=darwin go vet ./... && GOOS=windows go vet ./...   # must keep compiling
```

After changing `resources/icon.svg`, render it: `rsvg-convert -w 1024 -h 1024 resources/icon.svg -o resources/icon.png`.

### Install

`install.sh` is made by the build. It puts the app in `~/.local/castle.app` and its desktop entry in `~/.local/share/applications`. The installed app is a copy: build and install again to update it. On macOS the build makes `Castle.app` with the icon inside.

```bash
go tool mygo build && sh build/linux-amd64/install.sh
sh build/linux-amd64/install.sh --uninstall    # keeps the config and state
```

### Light Tests

No ordinary test contacts a device. The UI tests run the real controller over fake lights in a `testing/synctest` bubble: see `inHouse` in `internal/ui/fakelight_test.go`. `Tester.Image` hangs inside a bubble, so render images outside one.

Smoke tests against the real lights are behind the `live` build tag. They need the light addresses and only read, unless `CASTLE_LIVE_WRITE=1`. The write test turns each light off for a moment, changes it and puts it back. Ask the user before running it.

```bash
export CASTLE_LIVE_LIGHTS=172.30.1.53,172.30.1.52
go test -tags live -count=1 -v -run Live ./internal/elgato                        # read-only
CASTLE_LIVE_WRITE=1 go test -tags live -count=1 -v -run Live ./internal/elgato    # changes the lights
```

To run the app without the real lights, serve the light API on 127.0.0.1 and 127.0.0.2, port 9123, and put those addresses in a scratch `config.cue` (see below).

### Fan Tests

The ordinary tests run the client against a fake fan, a UDP server on 127.0.0.1: see `internal/philips/fakefan_test.go`. The UI tests run the real fan controller over a fake client in the same bubble as the lights: see `withFan` in `internal/ui/fakefan_test.go`. The expected encrypted values and CoAP bytes in the tests were made offline with `aioairctrl` and `aiocoap`; do not regenerate them with castle's own code.

The `live` tests follow the same rules as for the lights, including asking the user first. Even the read-only one leaves a subscription on the fan for some minutes. They send from castle's port, 25683, so close Castle first. The write test changes the speed, then puts the mode and power back; it writes nothing if the fan does not report its state. The fan often leaves status reads unanswered, so a failure with "did not report its state" is usually the fan: run it again.

```bash
export CASTLE_LIVE_FAN=172.30.1.228
go test -tags live -count=1 -v -run LiveRead ./internal/philips                        # read-only
CASTLE_LIVE_WRITE=1 go test -tags live -count=1 -v -run LiveWrite ./internal/philips   # changes the fan
```

## Files at Run Time

| File | Linux location | Notes |
|---|---|---|
| `config.cue` | `$XDG_CONFIG_HOME/castle` (`~/.config/castle`) | Written from `internal/config/default.cue` when missing, never changed after that. The only file in this directory |
| `state.json` | `$XDG_STATE_HOME/castle` (`~/.local/state/castle`) | The "Both" button in the Lights header. Never holds device state |
| `window-state.json`, `crash.log` | Same as `state.json` | MyGo's, placed there with `App.SetPath` before `App.Run` |

On macOS the directories are `~/Library/Application Support/castle/config` and `.../state`.

To run the app without touching the real files, set `HOME` to a scratch directory and unset `XDG_CONFIG_HOME` and `XDG_STATE_HOME`. Leave `XDG_RUNTIME_DIR` set: Wayland needs it. The single-instance lock does not depend on `HOME`, so if a Castle of the same build kind is already running, the new one hands over to it and exits. Close that one first, asking the user if it is theirs. `go tool mygo dev` has its own lock and runs beside a built Castle.

## Reference Sources

Cloned reference repositories (MyGo and the device protocol sources) live in `.agents/context/`, laid out like `~/.agents/context`. See `.agents/context/AGENTS.md`. Start with `.agents/context/index.csv`, then `.agents/context/indexes/<directory>.csv`. The clones are git-ignored; `.agents/context/refresh-context` clones missing ones, updates the rest from `repos.csv`, and fetches the RFCs in `docs.csv` into `docs/`.

## Requirements

- Fast start-up is the top priority: the window must be usable almost instantly
- Supported platform: Linux (GNOME on Wayland). macOS and Windows must compile but are untested
- Local network control only, no cloud services
- Scope: two Elgato Key Light Air panels (power, brightness, warmth, identify) and the CX3550 fan (power, mode, rotation, timer, beep)
- Nothing slow before the first frame: castle reads its files on a goroutine after the window has painted

## Technology

| Item | Choice | Notes |
|---|---|---|
| Language | Go 1.27+ | Go 1.27.3 installed locally |
| GUI | MyGo (https://mygo.run, https://github.com/egoist/mygo) | Use the native UI (`ui` package), not the webview frontend |
| CGO | None | MyGo needs no CGO |
| License | MPL-2.0 | See `LICENSE` |

MyGo constraints:

- Native UI windows need no webview. A webview frontend would cost start-up time and need Bun and system webview libraries
- Castle draws with MyGo's CPU renderer: `main` sets `MYGO_GPU=0` unless the variable is already set. Run with `MYGO_GPU=1` to compare. Launch to first frame on the development machine (NVIDIA, 2026-12-13): 65 to 90 ms on the CPU; on the GPU 220 to 370 ms, or 2.3 to 3.2 s when the graphics caches in `~/.cache` are empty. Memory was 115 MB against 317 MB, and the window's pixels were identical
- MyGo is young (repo created 2026-09, several releases a day). `go.mod` pins an exact version, `v1.0.0-beta.12`. Expect API changes when upgrading
- MyGo postdates most model training data. Read its docs before writing UI code; do not rely on memory. `go list -m -f '{{.Dir}}' github.com/egoist/mygo` prints the pinned version's directory, which has `docs/ui/`; the clone in `.agents/context/mygo` may be another version. `go tool mygo skills get maintenance` prints MyGo's rules for agents
- Views run once. Change signals only on the main thread: from a goroutine, through `Window.Update`

## Device: Philips CX3550 Fan

Full protocol reference: [docs/philips-fan-cx3550.md](docs/philips-fan-cx3550.md). Read it before any device work.

Essentials:

- Address: 172.30.1.228 (static Kea DHCP reservation, added 2026-12-13), MAC 88:A6:8D:BB:7A:E9
- Castle sends from local UDP port 25683 (`fan.local_port` in `config.cue`)
- Protocol: Philips encrypted CoAP on UDP 5683, no TCP ports, no LAN authentication
- Power: write `D03102` = 1 (on) or 0 (off). Power on restores the previous mode
- The fan replies `{"status":"success"}` to every write, valid or not. Verify by reading status
- The sync handshake is the liveness check: it answers in under 0.2 s whatever status does. Castle allows 1 s per attempt and three attempts
- Status is unreliable: replies took 3 to 10 s on 2026-12-12, and on 2026-12-17 only 4 of 17 reads (three attempts each) got any reply, in 7 to 39 s, while handshakes and writes always did. Waiting longer without repeating the request did not help. The cause is not known. After a write the fan often sends its state unasked within about 2 s. Castle allows 15 s per attempt and three attempts. Silence after a good handshake means "state unknown", not "unreachable", and writes still work. The panel then keeps showing the last reported state, if there is one, and says so; its controls look the same whether or not the state is known
- Writes are acknowledged at once. Castle allows 3 s per attempt and up to three retries, with a new handshake before each. Writes never wait for status reads
- Every status read is a subscription that cannot be cancelled; Observe=1, resets and closing the socket do not work. Always read from the one local port with the one fixed token, so that a read replaces the last subscription. Do not read status on a timer
- Refresh does not read status: it changes the beep and changes it back, as the fan pushes its state within about 0.3 s of a real change and ignores repeats (tested 2026-12-17). An unknown beep is taken to be on. Start-up still reads status and writes nothing
- Write only the keys documented as tested. Writing unknown or report-only keys has desynced the fan before

Protocol implementation:

- `internal/philips` is a hand-written client over `net.UDPConn`, ported from the Python `aioairctrl` 0.3.1 (https://github.com/kongo09/aioairctrl, local copy in `.agents/context/aioairctrl`). It uses no CoAP library, because castle must control the tokens, source port, retries and non-confirmable messages exactly. `plgd-dev/go-coap` (clone in `.agents/context/go-coap`) is the fallback; ask the user before switching
- The client refuses any key or value not in its allowed list (`allowed` in `state.go`) and sends nothing
- A reading can speak against a write only if its `Requested` time is after the write's `Replied` time
- Use `aioairctrl` as the reference for behaviour and for manual testing. It sends from a random port, so each status read with it leaves another subscription on the fan:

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
- Timeout about 8 s, one retry. No wake-up request needed, even after a day switched off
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

- CPU renderer check: once the light sliders exist, drag one with `MYGO_FRAME_STATS=all` set and confirm frames stay well under 16 ms, including in a maximised window. If they do not, reconsider `MYGO_GPU=0`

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
