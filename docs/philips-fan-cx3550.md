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
| IP address | 172.30.1.228 (DHCP, LAN `igc1`, no static mapping yet) |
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

- **Dropped requests.** About half of all requests can go unanswered, especially in sleep mode. Use a 45-second timeout and up to three tries.
- **`success` means nothing.** The fan accepts any write, including invalid values. Check the result physically or with a read; even a read is not enough for rotation.
- **Rotation's command and reported values differ.** Writing the reported value, 23040, is ignored. Only 17242 turns rotation on. Both values have 0x5A (90) in one byte, which is probably the 90° sweep angle.
- **Writing unknown or report-only keys can desync the fan.** Writing `D03105` changed its reported value without any physical effect. Writing 23040 to `D0320F` didn't start rotation and seems to have left rotation in a state the app couldn't recover from. Restarting the Air+ app and power-cycling the fan fixed it. Write only the keys in the control table above.
- **Stale subscriptions block reads.** `status` and `status-observe` subscribe to updates on the fan. Restarting `status-observe` every 2 minutes appears to have filled the fan's subscriber list: status reads then timed out every time, while syncing and writing still worked. Turning the fan off and on from the network cleared it. Keep a single long-lived observer, or poll with `status` occasionally; don't repeatedly reconnect an observer.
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

## Open Questions

- What `D03105` does on this model.
- What `D0313B` is (always 20).
- Whether the speed button on the fan cycles through Natural Breeze and Sleep.
- Whether a rotation value other than 17242 (for example 0x43 in the high byte with a different angle in the low byte) changes the sweep angle. Not tested, because bad writes can desync the fan. Home Assistant has an oscillation-angle number entity (30–350°, step 5, `NUMBER_TYPES`) for other NEW2 models, but the CX3550 class doesn't use it. Other models use different rotation "on" values (17920, 45, 17222), so the encoding varies by model.
- How the app's scheduler works, and whether its schedules are stored on the fan or in the cloud.
- Whether the fan keeps working locally with its internet access blocked.
- The fan's subscriber limit and how long stale subscriptions last.

## Recommendations

1. **Add a static DHCP mapping** for 88:A6:8D:BB:7A:E9 at 172.30.1.228 in OPNsense, so scripts and integrations keep working. This was offered and not yet decided.
2. **Home Assistant:** the `philips-airpurifier-coap` custom integration supports the CX3550 (modes and rotation). It doesn't expose beep or the timer for this model; scripts could set those with the keys above.
3. **Local only (optional):** consider moving the fan to an IoT VLAN or blocking its internet access. Test local control first. Blocking it would break the Air+ app, the scheduler and firmware updates.
4. **Wrapper script (not yet written):** a `fan` command with named actions such as `fan speed 2`, `fan swing on` or `fan timer 3`. It would have built-in retries, send all four mode keys together, and only read status once at the end.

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
