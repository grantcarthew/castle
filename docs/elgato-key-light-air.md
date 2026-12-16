# Elgato Key Light Air: Local Network Control

Findings on the local network control of two Elgato Key Light Air panels (the original model, now called MK.1). Sources:

- the earlier `elgato` CLI project (`~/Projects/elgato`)
- published research: firmware reverse engineering, python-elgato, Home Assistant and community reports (see [References](#references))
- tests against both lights on 2026-12-10, 2026-12-11 and 2026-12-14: reads, on/off, brightness and temperature (limits, and changes while off), connection limits, renaming and the first request after a day off (see [Test Log](#test-log))

Each claim says where it comes from. "Verified" means tested against these lights. "Key Light Mini RE" means the firmware reverse-engineering project, which tested a Key Light Mini (board 202) and not this model.

## Contents

- [Devices](#devices)
- [Discovery](#discovery)
- [Protocol](#protocol)
- [Tooling](#tooling)
- [API Reference](#api-reference)
- [Colour Temperature](#colour-temperature)
- [Command Reference](#command-reference)
- [Behaviour and Pitfalls](#behaviour-and-pitfalls)
- [Other Elgato Models](#other-elgato-models)
- [Security](#security)
- [Test Log](#test-log)
- [Open Questions](#open-questions)
- [Recommendations](#recommendations)
- [References](#references)

## Devices

| Property | Right | Left |
|---|---|---|
| Physical position | Right | Left |
| Display name (`displayName`) | Right | Left |
| IP address | 172.30.1.52 | 172.30.1.53 |
| MAC address | 3C:6A:9D:16:46:04 | 3C:6A:9D:16:46:05 |
| DHCP reservation hostname | `light-right` | `light-left` |
| Serial number | CW43J1A09061 | CW43J1A09062 |
| WiFi signal (`rssi`) | -20 dBm | -23 dBm |

Shared by both lights:

| Property | Value |
|---|---|
| Product (`productName`) | Elgato Key Light Air |
| Hardware board type | 200 |
| Hardware revision | 1 |
| Firmware | 1.0.3 (build 222). This is the newest firmware for the model ("Security improvements", needs Control Center 1.7.1) |
| Product status | Legacy (end of life) according to Elgato, so more firmware is unlikely |
| Features | `["lights"]` |
| WiFi | 802.11b/g/n, 2.4 GHz only, WPA/WPA2 Personal. SSID Gizmo, LAN `igc1` |
| Addressing | Static Kea DHCP reservations in OPNsense, description "Elgato Keylight Air" |
| Cloud | None. Control is entirely local |

## Discovery

1. The firewall's ARP table lists both lights. Their MACs share the `3C:6A:9D` prefix:

   ```
   opnsense-api GET /api/diagnostics/interface/get_arp \
     | jq -c '.[] | select((.mac|ascii_downcase)|startswith("3c:6a:9d"))'
   ```

2. The Kea reservations hold the fixed addresses:

   ```
   opnsense-api GET /api/kea/dhcpv4/search_reservation \
     | jq -c '.rows[] | select(.hw_address|startswith("3c:6a:9d"))'
   ```

3. The lights advertise mDNS service `_elg._tcp` on port 9123. The TXT records carry `mf` (maker), `md` (model), `id` (MAC) and `dt` (board type). On 2026-12-10, `avahi-browse -t -r _elg._tcp` found neither light, even though both were answering HTTP. mDNS has a long history of being unreliable on these lights, so use the fixed IPs.

Home Assistant discovers lights over mDNS, then tracks address changes by matching the MAC in DHCP traffic. Castle doesn't need either while the reservations exist.

## Protocol

- Plain HTTP/1.1 on TCP 9123. No TLS, no authentication, no pairing.
- Base URL: `http://<ip>:9123/elgato`.
- JSON request and response bodies. Responses are `Content-Type: application/json; charset=utf-8`.
- Responses carry `Connection: keep-alive` (verified). The earlier notes said `close`; that's wrong for firmware 1.0.3.
- The light accepts at most 19 simultaneous TCP connections and never closes an idle one (verified). See [Behaviour and Pitfalls](#behaviour-and-pitfalls).
- A PUT returns the complete resulting state, so the response confirms the write. The Philips fan, by contrast, replies `success` to everything.
- Requests with an `Origin` header are rejected with HTTP 403 (verified). This blocks web pages from reaching the light. A native client like castle sends no `Origin` header; a webview frontend would.
- Each panel reports one light: `numberOfLights` is 1 and `lights` has one element.

## Tooling

`curl` and `jq` are all that is needed. The `elgato` CLI from `~/Projects/elgato` also works:

```
elgato status 172.30.1.52 172.30.1.53
elgato on 172.30.1.52 172.30.1.53
elgato set 172.30.1.52 -b 50 -t 5000
```

python-elgato also has a CLI (`elgato` on PyPI) that can compare the installed firmware with what Elgato ships. It hasn't been used here.

## API Reference

Endpoints the firmware serves, from the Key Light Mini RE. The Air may not serve them all; the Verified column says what has been tested here.

| Endpoint | Method | Purpose | Verified on the Air |
|---|---|---|---|
| `/elgato/lights` | GET | Current light state | Yes |
| `/elgato/lights` | PUT | Set on, brightness, temperature | Yes |
| `/elgato/lights/settings` | GET | Power-on and transition settings | Yes |
| `/elgato/lights/settings` | PUT | Change those settings | No |
| `/elgato/accessory-info` | GET | Device information | Yes |
| `/elgato/accessory-info` | PUT | Set `displayName` | Yes |
| `/elgato/identify` | POST | Flash the light | In the elgato CLI |
| `/elgato/restart` | POST | Restart the light, Key Light Mini | 404 on the Air: no restart endpoint |
| `/elgato/battery-info` | GET | Battery state, Key Light Mini only | 404 on the Air |
| `/elgato/wifi-info` | PUT | Encrypted Wi-Fi provisioning | GET is 404, as on the Mini. Never send a PUT |
| `/elgato/factory-reset` | POST | Erase settings and Wi-Fi | Never send it: the light leaves the network |
| `/elgato/firmware-update/*` | PUT, POST | Firmware install | Out of scope |
| `/elgato/uart` | POST | Undocumented debug console | Never send it. See [Security](#security) |

### GET /elgato/lights

```json
{"numberOfLights":1,"lights":[{"on":1,"brightness":14,"temperature":262}]}
```

| Field | Type | Range | Meaning |
|---|---|---|---|
| `on` | int | 0, 1 | 0 = off, 1 = on |
| `brightness` | int | 0 to 100 | Percent. See the low-end note under [Behaviour and Pitfalls](#behaviour-and-pitfalls) |
| `temperature` | int | 143 to 344 | Mireds. See [Colour Temperature](#colour-temperature) |

### PUT /elgato/lights

The body uses the same shape as the GET response. Every field inside a light is optional; the light keeps whatever the request doesn't name (Key Light Mini RE, and the elgato CLI's on/off). python-elgato and Home Assistant always send `numberOfLights: 1` with a one-element array:

```json
{"numberOfLights":1,"lights":[{"on":1}]}
```

The response is the full new state, in the same shape as GET.

The Key Light Mini RE found a `durationMs` field (a transition time for one change) in Control Center's data model. The Air accepts it with HTTP 200 and ignores it (verified). With `durationMs` at 3000 and at 10000, the light switched straight away with no fade and no delay. Use the `*DurationMs` settings for fades.

A body without `numberOfLights` (`{"lights":[{"on":0}]}`) works: the light switched off (verified). A bare light object (`{"on":0}`) is rejected with 400. Include `numberOfLights` anyway, to match the other clients.

Out-of-range values are silently ignored. A brightness of 101 or -1 returns HTTP 200 with the state unchanged (verified). As with the fan, a 200 doesn't prove the change happened; compare the returned state with what was asked for. Temperatures 142 and 345, just outside the documented range, are accepted and reported back (verified), so validate on the client side to 143 to 344.

### GET /elgato/lights/settings

Both lights currently report the same settings:

```json
{"powerOnBehavior":1,"powerOnBrightness":20,"powerOnTemperature":213,"switchOnDurationMs":100,"switchOffDurationMs":300,"colorChangeDurationMs":100}
```

| Field | Meaning |
|---|---|
| `powerOnBehavior` | What happens when mains power returns. 1 = restore the last state, 2 = use the `powerOn*` values. Both lights are 1 |
| `powerOnBrightness` | Brightness after power-up when `powerOnBehavior` is 2 |
| `powerOnTemperature` | Temperature after power-up when `powerOnBehavior` is 2 |
| `switchOnDurationMs` | Fade-in time |
| `switchOffDurationMs` | Fade-out time |
| `colorChangeDurationMs` | Fade time for brightness and temperature changes |

python-elgato, the Key Light Mini RE, and a packet capture of Control Center (ioBroker adapter request #704) all agree on the `powerOnBehavior` values. The earlier elgato notes (0 = restore, 1 = defaults) were wrong.

`PUT /elgato/lights/settings` takes the settings object and returns it. python-elgato reads the settings, changes what it needs and writes the whole object back, without the `battery` object, which the Mini refuses on write. Castle has no reason to write settings.

### GET /elgato/accessory-info

```json
{"productName":"Elgato Key Light Air","hardwareBoardType":200,"hardwareRevision":"1","macAddress":"3C:6A:9D:16:46:04","firmwareBuildNumber":222,"firmwareVersion":"1.0.3","serialNumber":"CW43J1A09061","displayName":"Right","features":["lights"],"wifi-info":{"ssid":"Gizmo","frequencyMHz":2400,"rssi":-20}}
```

`serialNumber` is the stable identity of a light. Home Assistant keys each light by it, and castle should do the same rather than key by IP address.

`PUT /elgato/accessory-info` with `{"displayName":"..."}` renames the light. It returns HTTP 200 with an empty body (verified).

### POST /elgato/identify

Flashes the light a few times. There is no body, and the response is HTTP 200.

### Status Codes

| Code | When | Verified on the Air |
|---|---|---|
| 200 | Success | Yes |
| 400 | Malformed request. Body example: `{"errors":[{"message":"Fail to parse JSON data","code":-1}]}` | Yes (a bad PUT, which changed nothing) |
| 403 | Request carried an `Origin` header | Yes |
| 404 | Unknown path, or wrong method for the path | Yes |
| 408 | Request timeout; retry is safe (Key Light Mini RE) | No |
| 503 | Service unavailable (Key Light Mini RE) | No |

An unreachable light shows up as a connection timeout or refusal, not as an HTTP error.

## Colour Temperature

The `temperature` value is in mireds (micro reciprocal degrees): `kelvin = 1000000 / mireds`. The range 143 to 344 is 6993 K to 2907 K.

| Mireds | Kelvin |
|---|---|
| 143 | 6993 (Control Center shows 7000) |
| 154 | 6494 |
| 200 | 5000 |
| 250 | 4000 |
| 344 | 2907 (Control Center shows 2900) |

These sources all treat the value as mireds:

- the Key Light Mini RE, from Control Center's data model
- python-elgato
- Home Assistant, which reports the range as 2900 to 6993 K
- the elgato CLI

mdlayher/keylight uses a linear fit (`9900 - 20.35 × value`) instead. It matches only at the ends of the range and is off by up to about 800 K in the middle. The adamesch docs' "divide by 0.05" conversion is simply wrong. Use mireds.

Control Center moves in 50 K steps. python-elgato rejects anything outside 143 to 344. The Air accepted 142 and 345 and reported them back; whether the light output changes beyond the ends of the range wasn't checked.

## Command Reference

```
A=172.30.1.52   # Right
B=172.30.1.53   # Left

# Read (safe)
curl -s http://$A:9123/elgato/lights | jq -c
curl -s http://$A:9123/elgato/lights/settings | jq -c
curl -s http://$A:9123/elgato/accessory-info | jq -c

# Power
curl -s -X PUT -H "Content-Type: application/json" -d '{"numberOfLights":1,"lights":[{"on":1}]}' http://$A:9123/elgato/lights
curl -s -X PUT -H "Content-Type: application/json" -d '{"numberOfLights":1,"lights":[{"on":0}]}' http://$A:9123/elgato/lights

# Brightness 50 % and 5000 K (200 mireds)
curl -s -X PUT -H "Content-Type: application/json" -d '{"numberOfLights":1,"lights":[{"brightness":50,"temperature":200}]}' http://$A:9123/elgato/lights

# Identify
curl -s -X POST http://$A:9123/elgato/identify
```

## Behaviour and Pitfalls

- **One request at a time per light.** Home Assistant holds a lock per light so requests never overlap, then reads the state after every command. The server runs on a small embedded chip, and community reports describe lights stalling or dropping pings under frequent requests. Controlling several lights in parallel is fine; parallel requests to one light are not.
- **Gentle polling.** Home Assistant polls every 10 s with an 8 s timeout and no retry. In one report (HA issue #111503), two Airs became unreachable while the integration was polling them, and ping times climbed until the integration was disabled. The reporter later couldn't reproduce it and withdrew the blame. If castle polls at all, poll slowly, and preferably only while the window is visible.
- **First request after idle.** In the elgato CLI work, the first request after a quiet period often timed out, which looks like WiFi power saving. The CLI sends a throwaway GET (2 s timeout) first, then the real request with one retry. On 2026-12-10 both lights answered first time. The first request to 172.30.1.52 took 0.25 s and later ones about 0.03 s. Later, after about 50 minutes idle, its first request (a PUT) answered in 0.075 s. On 2026-12-11, after about 16 hours with no requests (lights on throughout), the first GET to each light answered in under 0.1 s. The earlier failures were more likely used-up connection slots (see below) than WiFi power saving. On 2026-12-14, after a day switched off, the first GET took 0.087 s to .53 and 1.121 s to .52; the cause of the slower one is unknown. A wake-up GET isn't needed, whether the light is on or off. No other source mentions a wake-up request; python-elgato and Home Assistant rely on an 8 s timeout instead.
- **Timeouts.** The elgato CLI uses 4 s for GET and identify, 10 s for PUT. python-elgato uses 8 s for everything. Either is far shorter than the fan's 45 s.
- **Connection slots never free up.** The light accepts 19 simultaneous TCP connections. A 20th is refused straight away (verified: with 19 idle connections open, a new request failed in 0.01 s; closing them restored service). The light never closes an idle connection: connections idle for 10, 30, 60, 120 and 240 s all still answered (verified). A client that leaves connections open, or whose connections are lost when the light's WiFi drops (they stay half-open on the light), uses up slots that only a power cycle gets back. This is the likely cause of the community reports of the HTTP server going unresponsive while ping still works (Harness Automation driver docs, community threads). Close every connection after use.
- **No remote restart.** `POST /elgato/restart` returns 404 on the Air, so a stuck light needs a power cycle at the wall. A smart plug would allow a remote power cycle.
- **Low brightness.** The Air accepts and reports every brightness from 0 to 100 (verified). Brightness 0 and 1 look off even though `on` is 1. Brightness 2 is the first visible level, a dim glow, and 3 is a small step brighter (verified by watching). Castle should treat 2 as its minimum brightness, so the panel never looks off while reported as on. After a power loss with `powerOnBehavior` 1, the light comes back at its last brightness (reported by the owner, not tested at 1 or 2 here). On the Mini, brightness 1 came back as 3 after a restart. mdlayher/keylight treats 3 as the minimum.
- **Fades.** On, off and changes fade over the `*DurationMs` settings (100, 300 and 100 ms here). The state reported straight after a PUT is the target, not where the fade is up to.
- **Network requirements.** Elgato's compatibility notes for this model list 2.4 GHz 802.11b/g/n with WPA/WPA2 Personal. Multicast, IGMP and mDNS should be enabled, and AP/client isolation disabled. Special characters in the SSID can cause trouble.
- **Keep-alive.** The lights offer keep-alive connections, and the light would hold a reused connection indefinitely. Given the 19-slot limit and no idle timeout, a fresh connection per request that the client closes is the safer design.

## Other Elgato Models

Castle may meet other Elgato lights later. The `hardwareBoardType` in `accessory-info` (and `dt` in mDNS) identifies each one:

| Board | Model | API |
|---|---|---|
| 53 | Key Light | This HTTP API |
| 70, 206 | Light Strip, Light Strip Pro | This HTTP API plus `hue`, `saturation` and `scene`. The temperature range is narrower: 3500 to 6500 K (Home Assistant) |
| 200 | Key Light Air (these lights) | This HTTP API |
| 201 | Ring Light | This HTTP API |
| 202 | Key Light Mini | This HTTP API plus `battery-info` and `battery` settings |
| 205 | Key Light MK.2 | Not checked |
| 210 | Key Light Neo | Not checked |
| 214 | Key Light Air MK.2 | Different protocol: JSON-RPC over a WebSocket on port 9123, mutual TLS with a client certificate set up during Bluetooth pairing. Plain HTTP gets an empty reply. mDNS TXT has `tls=CERT_1_VER_EN` (lume project, Lolgato issue #14) |

Board names come from python-elgato's `firmware.py`.

## Security

From the Key Light Mini RE. The Air shares the Realtek-based design, but none of this has been tested on it.

- Nothing on the HTTP API needs authentication. Any host that can reach port 9123 can control the light, rename it, change its Wi-Fi settings, factory-reset it or replace its firmware.
- `POST /elgato/uart` runs Realtek debug console commands with no authentication. Some of them erase flash or write memory and can stop the light from starting. Castle must never call it.
- The `Origin` check (verified on the Air) stops web pages from reaching the light from a browser. It is the only access control there is.
- Mitigation, if wanted: put the lights on an isolated IoT network and allow only trusted hosts to reach TCP 9123.

## Test Log

Reads changed nothing. Writes changed the light unless the result says otherwise.

| Time | Action | Result |
|---|---|---|
| 2026-12-10 about 18:20 | `avahi-browse -t -r -p _elg._tcp` (8 s) | Nothing found |
| — | OPNsense ARP and Kea reservations | Both lights found. The reservation hostnames are the reverse of the display names |
| — | GET `lights`, `lights/settings` and `accessory-info` on both lights | All 200, first try. Both on, brightness 14, temperature 262 |
| — | GET `lights` timing | .52 took 0.25 s (first request), .53 took 0.03 s |
| — | PUT `lights` with body `{bad` to .52 | 400, parse error; state unchanged |
| — | GET `/elgato/nope` | 404 |
| about 18:30 | GET `lights` with `Origin: http://example.com` to .52 | 403 |
| — | GET `battery-info` and GET `wifi-info` to .52 | 404, 404 |
| 19:23:27 | PUT `on: 0` to .52 (first request after about 50 minutes idle) | 200 in 0.075 s. The response and read-back both showed `on: 0`. The physically right-hand light went off |
| 19:23:28 | PUT `on: 1` to .52 | 200 in 0.049 s. The read-back showed `on: 1`; the light came on |
| 19:23:39 | PUT `on: 0, durationMs: 3000` to .52 | 200 in 0.12 s. The light switched off with no fade; whether the switch was delayed was not observed |
| 19:23:44 | PUT `on: 1, durationMs: 3000` to .52 | 200 in 0.057 s. The light switched on with no fade |
| 19:23:49 | PUT `{"lights":[{"on":1}]}` (no `numberOfLights`) to .52 | 200 in 0.14 s. The light was already on, so this proves nothing about the effect |
| 19:23:49 | GET `lights` to .52 | Back at the start state: on, brightness 14, temperature 262 |
| 19:25:37 | PUT `on: 0, durationMs: 3000` to .52, then `on: 1` 6 s later | 200, 200 |
| 19:26:05 | PUT `on: 0, durationMs: 10000` to .52, then `on: 1` 15 s later | 200, 200. The observer watched the command run: the light went off straight away, with no delay and no fade. `durationMs` is ignored |
| 19:27:56 | GET `lights` to .53 after about 65 minutes idle | 200; connect 0.03 s, total 0.085 s |
| 19:27:56 | PUT `{"lights":[{"on":0}]}` to .52, then the same with `on: 1` | 200; the light went off and came back on. Body without `numberOfLights` works |
| 19:27:56 | PUT `{"on":0}` to .52 | 400, parse error; no change |
| about 19:28 | PUT brightness 0, 1, 2, 3, 101, -1 to .52, reading back after each | 0 to 3 stored and read back exactly. 101 and -1: 200, unchanged (stayed 3) |
| about 19:28 | PUT temperature 142, then 345, to .52 | 200; both stored and reported. Restored to brightness 14, temperature 262 |
| 19:28:15 | POST `restart` to .52 (brightness set to 1 first) | 404. The light never went offline during 60 s of polling |
| 19:29:26 | PUT brightness 0, 1, 2, 3 to .52, 8 s each, then 14 | All 200 |
| about 19:31 | Opened idle TCP connections to .52 one at a time, with a GET after each | GETs worked with up to 18 idle connections open. With 19 open, the next connection failed in 0.01 s. All 19 idle connections still answered after a 5 s hold. After closing them, GETs worked at once |
| about 19:33 | Five idle connections to .52, each tested after 10, 30, 60, 120 and 240 s | All answered; the light never closed an idle connection |
| about 19:40 | PUT brightness 0, 1, 2, 3 to .52, one at a time while the owner watched; then back to 14 | 0 and 1 looked off. At 2 it jumped to a dim light; 3 was a little brighter |
| 2026-12-11 11:46:46 | GET `lights` to .53 and .52 after about 16 hours with no requests (both on) | 200 first try: .53 in 0.052 s, .52 in 0.089 s |
| 2026-12-11 | PUT `accessory-info` `{"displayName":"Right"}` to .52 and `{"displayName":"Left"}` to .53 | 200, empty body; the read-back shows the new names |
| 2026-12-14 about 21:19 | GET `lights` to .53, then .52, both off all day | 200, with no 8 s timeout: .53 in 0.087 s, .52 in 1.121 s. Both off, brightness 14, temperature 262 |
| 2026-12-14 21:22 | `TestLiveWrite` on .53, then .52: PUT `on: 0`, then brightness alone, then temperature alone, then the state read at the start | All 200. Each reply to the brightness and temperature PUTs had the new value and `on: 0`: a light that is off takes both without turning on. Both lights were put back as they were at the start |

## Open Questions

None.

## Recommendations

1. **Display names (done 2026-12-11).** The display names were the reverse of the physical positions and the DHCP hostnames. 172.30.1.52 is now "Right" and 172.30.1.53 is "Left". Castle should show the display name.
2. **Castle client design:**
   - Address lights by fixed IP and identify them by `serialNumber`.
   - Send one request at a time per light; different lights can run in parallel.
   - Turning a light on or off is one PUT. Use the response as the new state, with no read-back needed.
   - Use about an 8 s timeout and one retry. A wake-up GET isn't needed.
   - Close the connection after every request. In Go, set `Transport.DisableKeepAlives = true`, or send `Connection: close`. That way a timed-out or abandoned request can't hold one of the light's 19 slots.
   - Check the returned state matches the request, because out-of-range values return 200 unchanged. Validate temperature 143 to 344 before sending. Offer brightness 2 to 100, because 0 and 1 look off while the light reports it's on.
   - Send no `Origin` header. Go's `net/http` doesn't add one.
   - Never call `uart`, `factory-reset`, `wifi-info` or `firmware-update`.
3. **Polling:** read the state at start-up and after each command. Periodic polling, if any, every 10 s or slower.
4. **Scope:** on/off first, to match the fan. Brightness and temperature are easy to add later, and the temperature question is settled (mireds).
5. **Optional hardening:** move the lights to an IoT VLAN with access to TCP 9123 limited to trusted hosts.

## References

Local copies in `.agents/context/` (git-ignored, listed in `.agents/context/index.csv`):

- Key Light Mini firmware reverse engineering: https://github.com/schlarpc/elgato-key-light-mini-firmware-re, commit `403d050` (2026-08-16)
  - `docs/03-http-api.md` covers endpoints, fields, status codes and `powerOnBehavior`
  - `docs/04-security.md` covers the `uart` endpoint and the `Origin` block
  - `docs/06-validation.md` covers the hardware tests, including the brightness 1 → 3 result
- python-elgato, the library Home Assistant uses: https://github.com/frenck/python-elgato, commit `bc4627d` (2026-11-02)
  - `src/elgato/elgato.py` has the 8 s timeout, the request body and the value ranges
  - `src/elgato/models.py` defines `PowerOnBehavior`
  - `src/elgato/firmware.py` lists the board types
- Home Assistant Elgato integration: https://github.com/home-assistant/core, `homeassistant/components/elgato`, commit `f7d0e03` (2026-12-10)
  - `const.py` sets the 10 s poll
  - `helpers.py` has the per-light lock and the temperature ranges
  - `config_flow.py` handles mDNS and DHCP discovery
- adamesch/elgato-key-light-api: https://github.com/adamesch/elgato-key-light-api, commit `e2bcf81`. Its Kelvin conversion is wrong.
- mdlayher/keylight: https://github.com/mdlayher/keylight, commit `c7284f8`. It uses the linear temperature fit and a minimum brightness of 3.

Web:

- Elgato, Key Light Air firmware release history: https://help.elgato.com/hc/en-us/articles/30938140888973 (the page body didn't load with `snag`; the details come from Kagi's quote of it)
- Elgato, Key Light Air MK.1 network compatibility: https://help.elgato.com/hc/en-us/articles/50923143399825
- Elgato, mDNS service strings: https://help.elgato.com/hc/en-us/articles/4413403384845
- Home Assistant issue #111503 (Key Light Air polling and connectivity): https://github.com/home-assistant/core/issues/111503
- ioBroker adapter request #704 (Control Center packet capture, `powerOnBehavior`): https://github.com/ioBroker/AdapterRequests/issues/704
- lume, Key Light Air MK.2 protocol: https://marsch.github.io/lume/protocol/elgato-key-light-air-mk2/
- Lolgato issue #14 (MK.2 mutual TLS): https://github.com/raine/Lolgato/issues/14
- Earlier Go client: `~/Projects/elgato` (`internal/api/client.go`)
