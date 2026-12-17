# Philips CX3550 Fan: Local Network Control

Findings from mapping the local network control of a Philips 3000 series pedestal fan (CX3550/01) on 2026-12-10. Every feature on the device and in the app has been mapped to a protocol key and tested from the network.

## Contents

- [Device](#device)
- [Discovery](#discovery)
- [Protocol](#protocol)
- [Tooling](#tooling)
- [Key Map](#key-map)
- [Command Reference](#command-reference)
- [Behaviour and Pitfalls](#behaviour-and-pitfalls)
- [Test Log](#test-log)
- [Open Questions](#open-questions)
- [Recommendations](#recommendations)
- [References](#references)

## Device

| Property | Value |
|---|---|
| Model | CX3550/01 (Philips 3000 series pedestal fan) |
| Internal model name (`D01S04`) | Trident |
| Device name (`D01S03`) | Office |
| MAC address | 88:A6:8D:BB:7A:E9 |
| IP address | 172.30.1.228 (LAN `igc1`, static Kea DHCP reservation `fan`, added 2026-12-13) |
| Castle's local UDP port | 25683 (below the Linux ephemeral range; `fan.local_port` in castle's `config.cue`) |
| Hostname | None advertised |
| Firmware (`D01S12`) | 0.2.0 |
| WiFi module (`WifiVersion`) | `AWS_Philips_AIR_Combo@86` |
| Serial or product code (`D01S0D`) | 688001001155 (meaning inferred) |
| ProductId | b3d240e5b11711ee88c206d016384e4a |
| DeviceId | d4c6d4b3f44f11f1bb1c2d355414ed44 |
| Cloud | Connected (`ConnectType: Online`), controlled by the Philips Air+ app |
| WiFi signal | -35 to -39 dBm (very strong) |

### Physical and App Controls

| Control | On the device | In the app |
|---|---|---|
| Power | Button | Button |
| Speed 1, 2, 3 | Speed button | "Mode" list |
| Natural Breeze | Probably the speed button (not tested) | "Mode" list |
| Sleep | Not tested | "Mode" list |
| Rotation (swing) | Button, no angle choice | Button, no angle choice |
| Timer (1 to 12 hours) | Button | Timer |
| Beep | None | Device settings |
| Scheduler | None | Scheduler (not investigated) |

The buttons have LEDs beside them. There is no display backlight, even though the Home Assistant integration offers one for related models.

## Discovery

1. The firewall's ARP table gave the IP address. It was not in the DHCP lease list.

   ```
   opnsense-api GET /api/diagnostics/interface/get_arp \
     | jq -c '.[] | select((.mac|ascii_downcase)=="88:a6:8d:bb:7a:e9")'
   ```

2. A full TCP scan (ports 1 to 65535) found no open ports, so there is no web UI, telnet or HTTP API.
3. A CoAP `GET /.well-known/core` to UDP 5683 got a `4.04 Not Found` reply. That identified the device as a Philips CoAP device, which `aioairctrl` supports.
4. Ping replies are intermittent at times (as low as about 50 %), which suggests WiFi power saving. At other times there is no loss.

## Protocol

- Encrypted CoAP over UDP 5683. This is Philips' third-generation scheme, which the Home Assistant integration calls "NEW2", with keys such as `D03102`.
- Each session starts with a sync handshake (`POST`), then the client either reads status (`GET` with observe) or writes values.
- A write is a JSON document of desired state:

  ```json
  {"state": {"desired": {"CommandType": "app", "DeviceId": "", "EnduserId": "", "D0310C": 2}}}
  ```

- The fan replies `{"status":"success"}` to every write, including values it ignores. The reply does not mean the command worked.
- When a change comes from the app, `StatusType` reads `control`; otherwise it reads `status`.
- `D01xxx` keys hold device information and `D03xxx` keys hold control and state.

## Tooling

- `aioairctrl` 0.3.1 (with `aiocoap` 0.4.17 and `pycryptodomex` 3.24.2), run with `uvx`, so nothing is installed.
- No authentication or pairing is needed on the LAN.
- In Claude Code auto mode, the permission classifier blocked running `uvx aioairctrl` (a PyPI download) and fetching the Home Assistant source from GitHub. Both worked after switching to manual mode and approving them.

```
uvx aioairctrl -H 172.30.1.228 status --json         # one-off status
uvx aioairctrl -H 172.30.1.228 status-observe -J     # stream status changes
uvx aioairctrl -H 172.30.1.228 set -I K=V [K=V ...]  # write integer values
uvx aioairctrl -D -H 172.30.1.228 ...                # debug: shows REQUEST and RESPONSE
```

`-I` is required for integer values. Without it, the values are sent as strings.

## Key Map

### Control Keys (all tested)

The power, mode and rotation values come from Home Assistant's `PhilipsCX3550` class. The beep and timer values come from the integration's generic NEW2 descriptions, not from the CX3550 class. All of them were confirmed physically on the fan.

| Feature | Key | Value to write | Value the fan reports | Tested |
|---|---|---|---|---|
| Power | `D03102` | 1 = on, 0 = off | Same | Off and on, from the network |
| Mode | `D0310C` | 1, 2, 3 = speeds; -126 = Natural Breeze; 17 = Sleep | Same | All five |
| Mode (second key) | `D0310A` | Always 1 | 1 | Sent with mode changes |
| Speed level | `D0310D` | Speed 1/2/3 → 1/2/3; Natural → 1; Sleep → 2 | The speed it's running at now; changes by itself in Natural; reads 1 in Sleep | Sent with mode changes |
| Rotation | `D0320F` | 17242 (0x435A) = on, 0 = off | 23040 (0x5A00) = on, 0 = off | Both directions |
| Beep | `D03130` | 100 = on, 0 = off | Same | Both directions |
| Timer | `D03110` | 0 = off, 2 = 1h, 3 = 2h … 13 = 12h | Same | 1h and cancel |

### Status Keys (read only)

| Key | Meaning | Notes |
|---|---|---|
| `D03211` | Timer minutes remaining | Read 58 about 1.5 minutes after setting a 1h timer |
| `Runtime` | Time since boot, in milliseconds | |
| `rssi` | WiFi signal, in dBm | |
| `free_memory` | Free memory on the WiFi module | |
| `ConnectType` | Cloud connection | `Online` |
| `StatusType` | Source of the last change | `status` or `control` (app) |
| `otacheck`, `wifilog`, `blelog` | Firmware and diagnostic flags | `false`, `false`, `-1` |

### Device Information Keys

| Key | Meaning | Value |
|---|---|---|
| `D01S03` | Device name | Office |
| `D01S04` | Internal model name | Trident |
| `D01S05` | Model | CX3550/01 |
| `D01S0D` | Serial or product code (inferred) | 688001001155 |
| `D01S12` | Firmware | 0.2.0 |
| `D01102`, `D01107`, `D01108`, `D01109`, `D0110A`, `D0110B`, `D0110F`, `D01213` | Unknown, probably configuration or capabilities | 2, 0, 3, 3, 0, 1, 3, 0; never changed |

### Unknown Keys (do not write)

| Key | Values seen | Observations |
|---|---|---|
| `D03105` | 0, 100 | HA maps it to the display backlight, but this fan has none. It went to 100 when the rotation button was pressed, back to 0 about 6 seconds after rotation started with no button pressed, and to 100 on a mode change. It is not the rotation switch: writing 0 while rotating changed the reported value but rotation continued. It may be a display or LED wake flag. |
| `D0313B` | 20 | Never changed. It might be a temperature, but that is a guess. |

`D03130` is not the button LED control. Setting it to 0 at speed 1 silenced the beep and left the LEDs on. Sleep mode turns the LEDs off by some other means.

### Example Full Status

```json
{"D01102": 2, "D01S03": "Office", "D01S04": "Trident", "D01S05": "CX3550/01", "D01107": 0, "D01108": 3, "D01109": 3, "D0110A": 0, "D0110B": 1, "D01S0D": "688001001155", "D0110F": 3, "D01S12": "0.2.0", "D01213": 0, "ProductId": "b3d240e5b11711ee88c206d016384e4a", "DeviceId": "d4c6d4b3f44f11f1bb1c2d355414ed44", "otacheck": false, "Runtime": 1044038, "rssi": -39, "wifilog": false, "blelog": -1, "free_memory": 93664, "WifiVersion": "AWS_Philips_AIR_Combo@86", "StatusType": "status", "ConnectType": "Online", "D03102": 1, "D03105": 0, "D0310A": 1, "D0310C": -126, "D0310D": 2, "D0320F": 0, "D03110": 0, "D03211": 0, "D03130": 100, "D0313B": 20}
```

This was captured in Natural Breeze mode, with rotation off, the timer off and beep on.

## Command Reference

Each mode command sends all four keys together, as Home Assistant does. Setting `D0310C` on its own also worked for speeds 1 to 3.

```
FAN=172.30.1.228

# Power
uvx aioairctrl -H $FAN set -I D03102=0     # off
uvx aioairctrl -H $FAN set -I D03102=1     # on (restores the previous mode)

# Modes
uvx aioairctrl -H $FAN set -I D03102=1 D0310A=1 D0310C=1    D0310D=1   # speed 1
uvx aioairctrl -H $FAN set -I D03102=1 D0310A=1 D0310C=2    D0310D=2   # speed 2
uvx aioairctrl -H $FAN set -I D03102=1 D0310A=1 D0310C=3    D0310D=3   # speed 3
uvx aioairctrl -H $FAN set -I D03102=1 D0310A=1 D0310C=-126 D0310D=1   # Natural Breeze
uvx aioairctrl -H $FAN set -I D03102=1 D0310A=1 D0310C=17   D0310D=2   # Sleep

# Rotation
uvx aioairctrl -H $FAN set -I D0320F=17242  # on
uvx aioairctrl -H $FAN set -I D0320F=0      # off

# Beep
uvx aioairctrl -H $FAN set -I D03130=100    # on
uvx aioairctrl -H $FAN set -I D03130=0      # off

# Timer: value = hours + 1; 0 cancels
uvx aioairctrl -H $FAN set -I D03110=2      # 1 hour
uvx aioairctrl -H $FAN set -I D03110=13     # 12 hours
uvx aioairctrl -H $FAN set -I D03110=0      # cancel

# Read the useful keys
uvx aioairctrl -H $FAN status --json | jq -c '{D03102,D0310C,D0310D,D0320F,D03110,D03211,D03130}'
```

Wrap each call in a retry, for example:

```
for n in 1 2 3; do timeout 45 uvx aioairctrl -H $FAN set -I D03102=1 && break; done
```

## Behaviour and Pitfalls

- **Dropped requests.** About half of all requests can go unanswered, especially in sleep mode. Use a 45-second timeout and up to three tries. On 2026-12-12 a successful status read took 3 to 10 s on its first attempt, and about a third of attempts got no reply and succeeded on the next. On 2026-12-17 status did much worse: 4 of 17 reads of three 15 s attempts each got a reply, after 6.6, 20.3, 38.9 and 29.1 s. One request followed by 90 s of listening did no better (1 of 4), so the retry is not the cause.
- **The handshake and writes stay fast.** The sync handshake answered in 0.02 to 0.18 s in every session on 2026-12-12, including while status reads got no reply at all. Writes were acknowledged at once. The handshake is the best liveness signal; it says nothing about whether status will answer.
- **Status answers only Observe requests.** A plain GET of `/sys/dev/status` with no Observe option got no reply in 45 s while the same fan answered an Observe GET. A status read is therefore always a subscription. The reply is one datagram of 1,320 bytes (no IP fragmentation) with `Max-Age: 60`.
- **Status can go silent while the fan is reachable.** On 2026-12-12 the fan answered the handshake but no status request while it was off for hours, after the owner unplugged and replugged it (it came back off), and after the owner turned it on with its button (the app showed On and Sleep). It answered within 11 s once the owner set speed 2. A packet capture showed the fan receiving the request and sending nothing: no reply, no fragments, no retransmits. The cause is not proven. Sleep is a suspect, but the 2026-12-10 log shows reads working in Sleep (possibly through an observer that was already open). Treat any silence as "state unknown", not as "unreachable".
- **A subscription cannot be cancelled.** An Observe=1 GET with the same token got an ordinary reply and the pushes continued. A reset (RST) in answer to a notification did not stop them. Closing the socket did not stop them: the fan kept pushing to the dead port. The fan pushes a notification about every 20 s to each subscription. A subscription seems to lapse by itself within a few minutes (one was still alive about 2 min after its client left; another was silent after 3 min or more). The exact lifetime is not measured.
- **The same source port and token replace a subscription.** Three launches in a row from one UDP port with one token produced one stream of notifications, not three. A client that always uses the same port and token should not accumulate subscriptions. Changing either leaves the old subscription behind.
- **`success` means nothing.** The fan accepts any write, including invalid values. Check the result physically or with a read; even a read is not enough for rotation.
- **Rotation's command and reported values differ.** Writing the reported value, 23040, is ignored. Only 17242 turns rotation on. Both values have 0x5A (90) in one byte, which is probably the 90° sweep angle.
- **Writing unknown or report-only keys can desync the fan.** Writing `D03105` changed its reported value without any physical effect. Writing 23040 to `D0320F` didn't start rotation and seems to have left rotation in a state the app couldn't recover from. Restarting the Air+ app and power-cycling the fan fixed it. Write only the keys in the control table above.
- **Stale subscriptions may block reads.** `status` and `status-observe` subscribe to updates on the fan, and a subscription cannot be cancelled (see above). Restarting `status-observe` every 2 minutes appears to have filled the fan's subscriber list on 2026-12-10: status reads then timed out every time, while syncing and writing still worked. Turning the fan off and on from the network cleared it. The 2026-12-12 findings show status can also go silent for other reasons, and that off-then-on from the network coincided with a change of mode. The subscriber-limit explanation is therefore unproven. Either way, use one fixed source port and token so a client never adds subscriptions, and don't repeatedly reconnect an observer with new ones.
- **Writes bring a push.** On 2026-12-17 all four mode writes were followed by a push with the new mode, two of them timed at under 0.5 s after the reply. A status reply had come shortly before each time, so a subscription was probably live. This is a better sign that a write worked than a status read, which often gets no reply.
- **Pushes follow a write even when reads are silent.** In the afternoon of 2026-12-17 every write castle sent was followed by a push with the new value, except two that were sent in a burst and shared one, and one whose push was unreadable. Most came 0.06 to 0.4 s after the reply. Twice this followed three silent reads in a row, so a silent read does not show that pushes have stopped. The regular 20 s pushes did not come: two 90 s periods of listening, each straight after a status reply, got nothing.
- **The first push after a write can show the old value.** After a mode write, up to two pushes still showed the previous mode for about 0.2 s before one showed the new mode. Do not take a disagreeing push as a sign that a write failed.
- **Only a change brings a push.** On 2026-12-17 repeating the current beep setting, or sending no setting at all, got a `success` reply but no prompt push, while six of six real beep changes did. The quickest way to get the state is therefore to change the beep and change it back. Wait for the first push before the second write.
- **A push can answer a status read.** They share a token, so a write sent during a read usually ends the read within 0.4 s, with the state pushed for the write.
- **A push can be unreadable.** One push, after a timer write in Sleep, had a zero byte where hex was expected. The cause is not known. The next push was good.
- **Writes work while a status read is unanswered.** Ten of ten rotation writes sent 0.2 s after a status request were answered in under 0.12 s with no retry, and took effect.
- **Writes work while the fan is off.** Rotation, timer and beep writes are stored at once and kept at power on; the fan starts to rotate only when it is turned on. The timer counts down while the fan is off. What happens if it runs out then is not tested. A mode command turns the fan on in that mode.
- **Writes work in Sleep.** Rotation, timer and beep writes take effect at once and the fan stays in Sleep. A speed command leaves Sleep.
- **Silent observer stalls.** A long-running `status-observe` session can stop delivering updates without exiting. A direct `status` read is the reliable check.
- **App changes may arrive late.** A rotation-off sent from the app showed up locally about a minute later, probably because it went through the Philips cloud.
- **Sleep mode** turns off the button LEDs and the beep (`D03130` goes to 0) and runs slowly (`D0310D` reads 1). Leaving sleep mode restores the LEDs and sets `D03130` back to 100.
- **Power on restores the previous mode.** After an off/on cycle from the network, the fan came back on speed 3, the mode it was in before.
- **Buttons only.** Each control is a single press. The rotation angle can only be adjusted by hand on the fan.

## Test Log

| Time | Action | Source | Result |
|---|---|---|---|
| — | Switch from Natural to speed 1 | User | `D0310C` -126 → 1, `D0310D` 2 → 1 |
| — | `D0310C=2` | Network | Speed 2. The first try timed out; the second succeeded. |
| — | `D0310C=3` | Network | Speed 3 |
| — | Rotation on | Device button | `D0320F` 0 → 23040 |
| — | `D0320F=0`, then `D0320F=23040` | Network | Rotation stopped, then didn't restart. Later needed a power cycle. |
| — | `D0320F=23040` (debug) | Network | `success` reply, no effect |
| 16:39:31 | Rotation on | Device button | `D03105` 0 → 100, then `D0320F` 0 → 23040 two seconds later |
| 16:40:32 | Rotation off | Device button | `D03105` 100 → 0; `D0320F` stayed 23040 |
| 16:41:08 | Rotation on, then off | Device button | `D03105` → 100, `D0320F` went 0, 23040, 0. The observer missed the final off; a direct read showed `D03105` = 0. |
| 17:00:14 | Rotation on | App | `D03105` → 100, `D0320F` → 23040, `StatusType` → control |
| — | `D03105=0` | Network | Reported value 0, rotation continued |
| — | `D03105=100` | Network | Reported value 100, no visible effect |
| — | `D0320F=0` | Network | Rotation stopped (confirmed) |
| — | `D0320F=17242` | Network | Rotation started (confirmed), reports 23040 |
| 17:10:48 | Sleep: `D03102=1 D0310A=1 D0310C=17 D0310D=2` | Network | Slower, LEDs off, app shows Sleep; `D0310D` → 1, `D03130` → 0 |
| — | Rotation off | Device button | No beep (beep is off in sleep mode) |
| 17:16:38 | Speed 1: `D03102=1 D0310A=1 D0310C=1 D0310D=1` | Network | LEDs back on, `D03130` → 100 |
| 17:19:04 | `D03130=0` | Network | LEDs stayed on, no beep on button press |
| 17:19:32 | `D03130=100` | Network | Beep on button press |
| — | `D03110=2` | Network | App shows a 1h timer; `D03211` = 58 |
| — | `D03110=0` | Network | App shows the timer cancelled; read back as 0 later |
| 17:38:12 | `D03102=0` | Network | Fan off |
| 17:38:21 | `D03102=1` | Network | Fan on, speed 3 restored, status reads working again |

The rows below are from 2026-12-12, from this host (172.30.1.50, wired). "Probe" is a raw CoAP client written for the test (UDP socket, the encryption module from `aioairctrl`); it sends only the handshake and status GETs. Times are not recorded.

| Time | Action | Source | Result |
|---|---|---|---|
| — | Fan off for hours. Probe: 3 plain status GETs, then 10 sessions of handshake, Observe GET (6 sends), Observe=1 GET | Network | Handshake answered every time (0.07 to 0.12 s). No status reply to any request |
| — | `aioairctrl status --json`, fan off | Network | No reply in 50 s |
| — | `D03102=1`, then a status read 8 s later, then `D03102=0` (the owner confirmed the fan came on, then went off) | Network | Both writes returned `success` at once. The status read got no reply in 50 s |
| — | Owner unplugged and replugged the fan; `aioairctrl status` | Network | Fan came back off. No reply in 50 s |
| — | Owner turned the fan on with its button (app: On, Sleep). `aioairctrl status`, with `ngrep` capturing all traffic to the fan | Network | No reply in 40 s. The capture shows the handshake answered in 56 ms, one status request, and no packet from the fan after it. IP reassembly counters did not move |
| — | Owner set speed 2. `aioairctrl status --json` | Network | Full status in 11 s. `Runtime` 9,929,692 ms, `rssi` -37, `free_memory` 100,416 |
| — | Probe: plain status GET (no Observe), speed 2 | Network | Handshake ok. No reply in 45 s |
| — | Probe: Observe=0 GET, listen 70 s, Observe=1 GET with the same token, listen 70 s | Network | Subscribe reply in 7.5 s (1,320 bytes, Observe 4, Max-Age 60). Notifications at 19.5, 39.9 and 59.6 s. The Observe=1 reply came in 10 s (Observe 8). Notifications went on at 19.3, 39.7 and 59.2 s |
| — | Probe: subscribe from a fixed port, answer a notification (NON, MID 0x005b) with RST, listen 70 s | Network | Subscribe reply in 8.2 s. Packets at 20.5, 40.0 and 60.5 s |
| — | Probe: subscribe from a fixed port, close the socket, rebind the port after 5 s, listen 70 s | Network | Subscribe reply in 9.8 s. Packets at 15.5, 35.0 and 55.5 s |
| — | Probe: rebind both of those ports 2 to 4 min later, listen 22 s each | Network | The RST test's port was silent. The other port got one packet at 4.9 s |
| — | Probe: three launches from one port with one token, then listen 70 s | Network | Subscribe replies after 3.2 s, 17.4 s (second try) and 16.5 s (second try). Two notifications in 70 s (17.4 and 37.1 s): one stream, not three |

The rows below are from 2026-12-17, from a host on WiFi (172.30.1.247), with castle's own client (`internal/philips`), port 25683 and one fixed token. A read is up to three attempts of 15 s. Every handshake answered, in 0.01 to 0.11 s.

| Time | Action | Source | Result |
|---|---|---|---|
| before 11:22 | 2 reads, fan on, mode not known | Network | No reply. A socket trace of the second shows no packet from the fan but the handshake replies |
| 11:58 | Owner had set speed 2. 2 reads | Network | Replies after 6.6 s and 20.3 s |
| 11:58 to 12:00 | Speed 1, read, speed 2, read | Network | Both writes took effect: pushes showed each new mode within about 2 s. Neither read got a reply |
| 12:00 | 2 reads, no writes | Network | Reply after 38.9 s, then none |
| 12:16 | 4 times: one status request, then listen 90 s | Network | No reply three times. The fourth replied after 22.2 s, with no push in the 68 s after it |
| — | 40 pings each of 56, 600 and 1,335 bytes | Network | All answered, so large packets are not generally lost |
| to 13:01 | 6 reads, three back to back, then three with pauses after 3 min of rest | Network | No reply |
| 13:04 | Owner had set speed 3, then 2. 3 reads | Network | No reply twice, then a reply after 29.1 s |
| 13:06 | Speed 1, then speed 2 | Network | Pushes showed each new mode 0.22 s and 0.40 s after the write's reply |

The rows below are from the afternoon of 2026-12-17, from the same WiFi host, port and token, with castle's own client (ticket `castle-f9n4`). The owner watched the fan and the Air+ app from 16:59 and confirmed the effects of the writes. "Push" times are after the fan's reply to the write.

| Time | Action | Source | Result |
|---|---|---|---|
| 13:40 | Speed 2. 6 reads of up to three 15 s attempts | Network | 2 replies, after 39.8 and 15.9 s |
| 13:44 | 10 launches in 5 min, one read each, closed on the reply or after 30 s | Network | 2 replies, after 26.8 and 25.9 s |
| 13:49 | Listen 90 s without a status request | Network | No push |
| 13:50 | 6 reads | Network | 2 replies, after 14.8 and 15.6 s |
| 13:54 | 10 launches again, then listen 90 s | Network | 2 replies, after 15.2 and 25.8 s. No push |
| 16:59 | Rotation on, off, on, off, on within 2 s, each 0.2 s after a status request | Network | Replies in 0.02 to 0.12 s, each before any status. A push with the new value about 0.1 to 0.2 s later |
| 17:00 | Rotation off, on, off, on, off, 15 s apart, each 0.2 s after a status request | Network | Replies in about 0.11 s. Pushes after 0.14 to 0.29 s. All five seen on the fan |
| 17:07 | 3 reads at speed 2 | Network | No reply |
| 17:09 | Off, on 30 s later | Network | Speed 2 again; rotation off, beep on and timer off all unchanged. Pushes after 0.10 s |
| 17:11 | 3 reads at speed 2 | Network | No reply twice, then a reply after 37.5 s |
| 17:13 | Off, rotation on, power on | Network | Push showed rotation on while off (0.10 s). No movement until power on, then it rotated |
| 17:15 | Off, timer 1h, power on | Network | Push showed the timer while off (0.14 s), 59 min left 16 s later. Still running after power on |
| 17:18 | Off, beep off, power on | Network | Push showed beep off while off (0.12 s). Still off after power on |
| 17:20 | Off, speed 1 command | Network | Fan came on at speed 1. Pushes showed on and mode 2 at 0.06 and 0.16 s, mode 1 at 0.28 s |
| 17:22 | 3 reads at speed 2 | Network | No reply |
| 17:24 | Sleep | Network | Push showed Sleep after 0.35 s, beep off after 0.46 s |
| 17:24 | Rotation on, in Sleep | Network | Push after 0.11 s; the fan rotated and stayed in Sleep |
| 17:25 | Timer 1h, in Sleep | Network | An unreadable push after 0.14 s. The next push, after the beep write, showed the timer |
| 17:25 | Beep on, in Sleep | Network | Push after 0.27 s; stayed in Sleep |
| 17:25 | Speed 2 command | Network | Left Sleep. Pushes showed mode 17 at 0.22 s, mode 2 at 0.38 s |

The rows below are from the evening of 2026-12-17, from castle's host, client, port and token. They look for a write that changes nothing but makes the fan push its state. The fan was on at speed 3 with beep on. Writes were 15 s apart.

| Time | Action | Source | Result |
|---|---|---|---|
| 19:12 | Control message with no `D` key, 5 times. A status read started before the second | Network | `success` in under 0.05 s each time. No push soon after any. One message with the state came 8.9 s after the fifth, probably the answer to the read |
| 19:13 | `D0310A=1` alone, 5 times. A status read started before the second | Network | `success` each time. A push 0.09 s after the first, with the state unchanged, and none after the other four, so the state after those was not seen |
| 19:16 | Beep on 3 times, already on, 8 s apart. A status read started before the first | Network | The read was answered 0.14 s after the first write. No push after the other two |
| 19:16 to 19:17 | Beep off, on, 3 times, 5 to 8 s apart | Network | All six pushed the full state with the new value, after 0.08 to 0.32 s |

## Open Questions

- What `D03105` does on this model.
- What `D0313B` is (always 20).
- Whether the speed button on the fan cycles through Natural Breeze and Sleep.
- Whether a rotation value other than 17242 (for example 0x43 in the high byte with a different angle in the low byte) changes the sweep angle. Not tested, because bad writes can desync the fan. Home Assistant has an oscillation-angle number entity (30–350°, step 5, `NUMBER_TYPES`) for other NEW2 models, but the CX3550 class doesn't use it. Other models use different rotation "on" values (17920, 45, 17222), so the encoding varies by model.
- How the app's scheduler works, and whether its schedules are stored on the fan or in the cloud.
- Whether the fan keeps working locally with its internet access blocked.
- Whether one port and one token still leave a single subscription after many launches. On 2026-12-17 too few launches got a reply (2 of 10, twice) and no regular push came, so there was nothing to count. Nothing showed more than one stream, and reads worked as well after the launches as before.
- The fan's subscriber limit, and exactly how long an abandoned subscription lasts (a few minutes, not measured).
- Whether the link matters: status answered far more often on 2026-12-12, from a wired host, than on 2026-12-17, from one on WiFi.
- What makes status go silent: the off state, Sleep, or the time since power-on. Needs a controlled test that changes the mode with a confirmed write for each step, reading status between steps.
- What happens when the timer runs out while the fan is off.
- Why some pushes are unreadable.
- Whether power-on with `D03102=1` always restores the previous mode, including Sleep.

## Recommendations

1. **Static DHCP mapping (done 2026-12-13):** 88:A6:8D:BB:7A:E9 is reserved at 172.30.1.228 in OPNsense (Kea), so scripts and integrations keep working.
2. **Home Assistant:** the `philips-airpurifier-coap` custom integration supports the CX3550 (modes and rotation). It doesn't expose beep or the timer for this model; scripts could set those with the keys above.
3. **Local only (optional):** consider moving the fan to an IoT VLAN or blocking its internet access. Test local control first. Blocking it would break the Air+ app, the scheduler and firmware updates.
4. **Wrapper script (not yet written):** a `fan` command with named actions such as `fan speed 2`, `fan swing on` or `fan timer 3`. It would have built-in retries, send all four mode keys together, and only read status once at the end.
5. **Client design for castle:**
   - Use the sync handshake as the liveness check. It answers in under 0.2 s whatever the status does.
   - Read status with an Observe=0 GET from one fixed UDP source port with one fixed token, so a read replaces the previous subscription and none accumulate.
   - Allow 15 s per attempt and up to three attempts for a status read, and expect many reads to fail even so.
   - Take a push that arrives after a write and shows the new value as confirmation of it.
   - Treat a silent status read after a good handshake as "state unknown", and keep writes available.
   - Never rely on cancelling a subscription. Observe=1, RST and closing the socket all fail.

## References

- aioairctrl (CoAP client): https://github.com/kongo09/aioairctrl. Version 0.3.1 was used, via `uvx`. The write format is in `aioairctrl/coap/client.py`, `set_control_values`.
- Home Assistant integration: https://github.com/kongo09/philips-airpurifier-coap. `master` at commit `964ef214fc7de1aa6d98f9e392b7c404426f6ee5` (2026-07-26) was used; the latest release is v0.37.
  - `custom_components/philips_airpurifier_coap/philips.py`:
    - `class PhilipsCX3550`: mode presets and `KEY_OSCILLATION`.
    - `class PhilipsNew2GenericFan`: shared device information and power on/off values.
    - `async_oscillate`: sends the on and off values from the oscillation map.
  - `custom_components/philips_airpurifier_coap/const.py`:
    - `PhilipsApi.NEW2_*`: the key names (`D03102` power, `D0310A`/`D0310C`/`D0310D` modes A/B/C, `D0320F` oscillation, `D03130` beep, `D03110` timer, `D03211` remaining time, `D03105` backlight).
    - `OSCILLATION_MAP2`: on = 17242, off = 0.
    - `TIMER2_MAP`: 0 = off, 2 = 1h … 13 = 12h.
    - The `NEW2_BEEP` switch: on = 100, off = 0.
- There's no local copy in `~/.agents/context`. Fetch the source from GitHub at the commit above.
- CoAP: RFC 7252, https://www.rfc-editor.org/rfc/rfc7252
- OPNsense ARP API: `GET /api/diagnostics/interface/get_arp`
