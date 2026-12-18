# Public frontend analysis notes — GravaStar K98 Pro

Date: 2026-12-18 (Asia/Tehran)

Scope and rules followed:

- Only publicly served HTML/JS/CSS that any browser downloads was fetched.
- No login bypass, no account data, and no authenticated scraping.
- Vendor code, vendor text, logos, preset images/GIFs, and other media were
  not copied into the native app or these notes.
- These notes record protocol/layout facts only, for an original clean-room
  implementation. Downloaded assets were kept outside the deliverable tree
  during analysis; `asset-inventory.tsv` lists names and sizes only.

## Assets fetched

Entry points:

- `https://support.gravastar.com/k98pro` — 1,145-byte HTML shell.
- `https://support.gravastar.com/k98pro-app/` — 1,860-byte HTML shell.
- `https://support.gravastar.com/k98pro-app/device` — same 1,860-byte shell.
- `https://support.gravastar.com/k98pro-app/preload` — same 1,860-byte shell.

Recursive public JS/CSS inventory:

- Shell app: 60 successful JS/CSS assets, 3,348,084 bytes total.
  Two referenced optional files returned 404: `assets/wxLogin.js` and
  `assets/runtime-config.js`.
- K98 Pro subapp: 48 JS/CSS assets, 2,825,650 bytes total.
- Full filename/size list: `asset-inventory.tsv` in this directory.

Important K98 Pro subapp chunks by role/size:

- Main protocol/service bundle: `js/index-CGDkZAwr.js`, 881,000 bytes.
- Display Settings page chunk: `js/index-Dkbi6IQC.js`, 35,990 bytes.
- Other Settings page chunk: `js/index-B9_OHEJ4.js`, 16,682 bytes.
- Main CSS: `css/index-sNfGCYXI.css`, 136,154 bytes.
- UI library CSS/JS were inventoried but not copied.

The K98 Pro UI is a micro-frontend/subapp under `/k98pro-app`, with entry
path `/device` and preload path `/preload`. Display preset media paths were
inventoried by reference only; preset media was not downloaded into the app
or embedded.

## Transport / ByteTech framing facts

- Configurator interface already hardware-verified for Bavi's keyboard:
  VID `0x372e`, keyboard PID `0x10e5`, usage page `0xff60`, usage `0x61`,
  report ID 9, 63-byte payload. Receiver PID is `0x106c`; generic HID
  interfaces must not receive configurator packets.
- Normal packet layout:
  `[cmd, zone/param, reserved, totalPackets, sequence, chunkLen, data...56, checksum]`.
- Checksum: zero the checksum byte, sum report ID + payload bytes 0..61,
  checksum = `255 - (sum mod 256)`.
- Normal data is split into 56-byte chunks. Total/sequence are single bytes
  in normal encoding.
- Web transport default timeout is about 500 ms with retries; packets are
  queued and responses are matched by command, param, total, and sequence.
- Unsolicited/bubble command IDs include 254 (`0xfe`), 152, and 148. A
  19-byte report beginning with cmd 10 is treated as a dongle report.
- Layer/system zone encoding for remap, advanced keys, and key reset:
  `zone = (layer & 3) | ((system & 7) << 2)`, Windows system 0, Mac system 1.
  Layers used by the UI are 0, 1, and 2.

## Display protocol

### Commands and enums

- Image format: uncompressed `0`, compressed GIF `16`.
- Display type: LED `0`, LCD `1`.
- Image-data command: LED write `12` / read `140`; LCD write `31` (`0x1f`) /
  read `159` (`0x9f`).
- Status/profile command: LED write `13` / read `141`; LCD write `32`
  (`0x20`) / read `160` (`0xa0`).
- Transfer image types: Logo `0`, FixedDynamic `1`, Static `2`, Dynamic `3`.
- Transfer statuses: End `0`, Start `1`, Cancel `2`.
- Display support: cmd `130` (`0x82`), zone `12`; response byte is a bitset,
  LCD is bit 0 and LED is bit 1.
- Display profile length: LCD status-read cmd `160`, zone `5`; first four
  response bytes are a big-endian u32 length.
- Display profile read: same cmd/zone, request data is zero bytes of the
  profile length, split into normal 56-byte packets. Response data is JSON;
  the useful fact is `displaySize.w` / `displaySize.h`. Fallback is 428x142.
  Some responses may have four length bytes before the JSON object.

### Dynamic GIF/image upload sequence

The Display page applies through the dynamic-image path even for static
PNG/JPG files. Slot `0` is used.

1. Optionally read support bits, profile/display size, and current dynamic
   metadata before writing.
2. Send transfer-status Start:
   - cmd `32`, zone `6`
   - data `[67, 0, frameCount, frameIndex]`
     (`67 = (Start=1 << 6) | Dynamic=3`)
   - Wait for the matching response.
3. Build the data payload:
   - Frame 0: 18-byte dynamic header + GIF bytes.
   - Later frames, if ever used: frame bytes only.
   - The web UI represents a GIF file as one dynamic frame containing the
     whole GIF blob, so `frameCount` is `1` even when the GIF internally has
     many animation frames.
4. Split payload into 56-byte chunks. For each bulk packet, rewrite header
   bytes 1..4:
   - bytes 1..2: total packet count, u16 big-endian
   - bytes 3..4: packet sequence/index, u16 big-endian
   - byte 5: chunk length
   - byte 62: recomputed checksum
   - cmd is LCD data-write `31`.
5. Send bulk packets sequentially without waiting for an ACK per packet,
   pacing packet starts at least about 2 ms apart.
6. Send transfer-status End in a finally-style path, including after errors:
   - cmd `32`, zone `6`
   - data `[3, 0, frameCount]`
     (`3 = (End=0 << 6) | Dynamic=3`)
7. Read metadata back and verify frame count, fps, width, height, bit depth,
   and stored file size.

Dynamic header, 18 bytes:

| Offset | Size | Meaning |
|---:|---:|---|
| 0 | 2 | frameCount, u16be |
| 2 | 1 | fps |
| 3 | 2 | width, u16be |
| 5 | 2 | height, u16be |
| 7 | 1 | bitDepth, 24 for the Display page path |
| 8 | 1 | zero |
| 9 | 1 | format, 16 = compressed GIF |
| 10 | 4 | fileSize, u32be; total GIF byte size |
| 14 | 4 | zero bytes |

Metadata read-back:

1. Status read: cmd `160`, zone `6`, data `[67, 0, 0, 0]` for slot 0 dynamic
   start; response first four bytes are stored fileSize u32be.
2. Data read: cmd `159`, bulk header total=1/sequence=0, request data is 18
   zero bytes. Parse the returned dynamic header.

Full restore of the previous display image would require reading the stored
dynamic image data back frame-by-frame and re-uploading it. The native app
captures and logs previous metadata, but does not claim image restore.

### Display file preparation facts

- UI accepts GIF, PNG, JPG/JPEG. A TABML path exists in the frontend, but it
  is not needed for Bavi's GIF/PNG/JPG workflow and is not implemented.
- Device GIF limit used by the web UI: 3 MiB (`3 * 1024 * 1024` bytes).
- Display size comes from the profile JSON, fallback 428x142.
- Exact-size GIF at or under 3 MiB: original GIF bytes are sent unchanged.
  FPS is derived from average frame delay: delays are centiseconds, invalid
  delays default to 10, `fps = max(1, round(100 / averageDelayCs))`.
- GIF needing resize/crop/re-encode: frames are composited, contain-fit or
  cropped onto a black display-size canvas, quantized to a 3-3-2 palette
  (red 3 bits, green 3 bits, blue 2 bits), and written as a looping GIF with
  delays preserved/summed.
- Static PNG/JPG: contain-fit/crop onto a black display-size canvas,
  quantize pixels as `(R & 224) | ((G & 224) >> 3) | (B >> 6)`, encode as a
  single-frame GIF, fps `1`, delay `100` centiseconds, loop forever.
- Native-app deviation for usability: if re-encoding still exceeds 3 MiB, the
  app tries frame stepping (keeping every 2nd/3rd/... frame and summing
  delays) before failing. This matters for large HQ GIFs. It logs the frame
  step used.
- Vendor display presets are media assets. They are not copied; preset tiles
  in the native app remain disabled rather than pretending to apply them.

### Sync Time

- Cmd `11` (`0x0b`), zone `0`, 14 data bytes:
  `[0,0,0, yearLow, yearHigh, month, day, hour, minute, second, weekday, 12,12,12]`.
- Year is little-endian in data bytes 3..4. Month is 1..12. Weekday uses
  Sunday=0. The trailing three `12` bytes are literal protocol facts; their
  purpose was not identified.
- The web Display page also auto-syncs shortly after initialization. The
  native app implements the explicit Sync Time button; it does not silently
  auto-sync on connect.

## Lighting verification

- Combined lighting record read: cmd `132` (`0x84`); write: cmd `4`.
  Zones: main/key backlight `1`, side `6`, logo `11`.
- Field zones: effect main/side/logo `2/7/12`; color `3/8/13`; brightness
  `4/9/14`; speed `5/10/15`.
- Combined record is 7 bytes:
  `[effectId, colorIndex/mix, R, G, B, brightness, speed]`.
  This matches the already hardware-confirmed native lighting write.
- `mix=7` is the internal/random palette. A user colour uses `mix=0`.
  Existing device mix values are preserved on restore.
- Effect IDs:
  `0 Off`, `1 Steady/Always On`, `2 Breathing`, `3 Dream Rainbow`,
  `4 Instant Trigger`, `5 Walking in Rain`, `6 Rainbow Wheel`, `7 Ripple`,
  `8 Starry Night`, `9 Snow Trail`, `10 Endless Flow`, `11 Following Waves`,
  `12 Shadow Following`, `13 Light Wave`, `14 Left-Right Scan`,
  `15 Spinning Windmill`, `16 Colorful Waterfall`, `17 Blossom Prosperity`,
  `18 Spinning Storm`, `19 Custom`.
- Original-site tile order is `0,19,1,2,3,...,18`: Off, Custom, then the
  remaining effects in enum order. The native grid now maps tiles through
  this order instead of assuming tile index equals mode ID.
- Custom per-key colours are documented: read cmd `134` (`0x86`), write cmd
  `6`, zone `0`, records `[keyId u16be, R, G, B]`, aligned to 5-byte records.
  Not implemented yet; the Custom tile is disabled so no guessed record is
  sent. This is a remaining parity item.
- Side/logo lighting uses a smaller effect enum in the frontend. The native
  app still shows the main 20-tile grid for the side zone; side-effect ID
  restrictions need hardware verification before claiming exact parity.

## Key remapping verification

- Write cmd `3`, read cmd `131` (`0x83`), zone is layer/system encoding.
- Records are `[keyId u16be, keycode u32be]`; reads request key IDs as u16be
  values and return 6-byte records.
- Native correction: Mac remapping now uses system=1 in the zone byte;
  previously only the layer was encoded, which was correct for Windows only.
- Rapid-fire keycodes and special wheel/slider features exist in the
  frontend protocol layer but are not exposed in the native UI yet.

## Advanced keys verification

- Write cmd `18` (`0x12`), zone is layer/system encoding, reserved byte is
  advanced type: NONE/delete `0`, TGL `1`, MT `2`, DKS `3`, SOCD `4`,
  MPT `5`, END `6`, RS `7`.
- Delete data is only `[keyId u16be]`; native code previously appended an
  extra zero byte and is corrected.
- TGL: `[keyId u16be, keycode u32be, delay u16be]`.
- MT: `[keyId u16be, holdKeycode u32be, clickKeycode u32be, delay u16be]`.
  Native UI now has separate hold/click action selectors.
- SOCD: `[count, keyIds u16be..., responseMode]`.
- END: `[keyId u16be, keycode u32be]`.
- RS: `[id1 u16be, id2 u16be]`. DKS/MPT/RS are documented but not exposed yet.
- Read IDs: cmd `146` (`0x92`), zone layer/system, empty data; response data
  is key IDs u16be, with header total/sequence used for paging.
- Read one advanced key: cmd `146`, same zone, data `[keyId u16be]`; reserved
  byte indicates type. Native configured-list parsing is still basic.

## Macros verification

- Macro library write cmd `5`, zone `0`, normal 56-byte chunks.
- Blob header table entries are `[offset u16le, length u16le]`; offsets start
  after `count * 4`.
- Entry format: `[nameLen u8, name UTF-8, events...]`.
- Event format, 4 bytes:
  - byte 0: `(actionType & 1) << 7 | (deviceType & 7) << 4 | ((delay >> 16) & 15)`
  - byte 1: delay bits 15..8
  - byte 2: delay bits 7..0
  - byte 3: action value/usage
- Action type: Down `0`, Up `1`.
- Device types: Normal `0`, Modifier `1`, Mouse `2`, MouseX `3`, MouseY `4`,
  MouseWheel `5`.
- Native correction: modifier usages `0xe0..0xe7` now carry deviceType `1`,
  including macros saved by older builds.
- Macro keycode value: `(3 << 24) | (loopType << 16) | (loopCount << 8) | index`.
  Native loop-mode naming still needs hardware verification.
- Macro read path exists: max storage cmd `130` zone `0`; header length/full
  blob cmd `133` (`0x85`) zone `0`. Native macro read-back from device is not
  implemented yet.

## Profiles verification

- Active profile read: cmd `144` (`0x90`), zone `0`; response first byte is
  the slot.
- Change profile: cmd `16` (`0x10`), zone `0`, data `[slot]`.
- Profile name read: cmd `154` (`0x9a`), zone = slot; response is
  `[len, UTF-8...]`, with len `0` or `255` meaning empty.
- Profile name write: cmd `26` (`0x1a`), zone = slot, data
  `[len, UTF-8...]`, max name 55 bytes. Native correction: packet data length
  is `1 + len`, not padded to 56.
- The UI has three onboard profiles, slots 0..2. Native code no longer reads
  or writes a fourth profile slot.

## Other settings verification

Settings read cmd `132` (`0x84`), write cmd `4`, zone selects the setting:

| Zone | Setting | Format / facts |
|---:|---|---|
| 17 | OS mode | byte, 0 Windows, 1 Mac |
| 19 | Sleep timer | u16be seconds; options 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 0=Never |
| 21 | Win Key Lock | boolean byte |
| 23 | Polling rate | code byte; 1K=0, 500=1, 250=2, 125=3, 8K=4, 4K=5, 2K=6 |
| 24 | Combo optimization | exists, not in native UI |
| 25 | Adaptive calibration | exists, not in native UI |
| 29 | Debounce mode | byte; UI order Normal, Leading, Trailing, Auto. Exact numeric enum still needs hardware verification. |
| 30 | Debounce time | u16be microseconds; UI slider 1..50 ms |

Native corrections:

- Sleep is seconds as u16be, not a 0..9 level index. Never is `0`.
- Polling display order is 125, 250, 500, 1K, 2K, 4K, 8K, but device codes
  are `3,2,1,0,6,5,4` in that display order.
- Debounce time remains microseconds (`ms * 1000`), matching the frontend
  range 1000..50000.
- Other-settings direct apply now writes only zones the user changed, after
  capturing originals. Reading settings updates the controls without firing
  change handlers, so toggling one option does not overwrite unrelated
  settings with stale defaults.
- Restore writes the correct byte length per zone, including 2 bytes for
  sleep and debounce time.

Battery/device facts:

- Battery read cmd `135` (`0x87`), zone `0`; response `[level, statusByte]`.
  Charging is bit 4 of the status byte; full is indicated by low nibble 0.
- Firmware read cmd `130` (`0x82`), zone `2`, two response bytes. Raw value is
  `(data[1] << 8) | data[0]`; display is
  `major=(value>>8)&255`, `minor=(value>>4)&15`, `subminor=value&15`.
  Example: bytes `28 01` decode to `1.2.8`, matching Bavi's original-site
  screenshots. The earlier native `1.40` display was a decoding error.
- Device features cmd `130`, zone `15`, 56-byte bitfield response includes
  LCD/LED display capability bits and other feature flags.
- UUID cmd `130`, zone `1`, six response bytes. Do not quote Bavi's UUID.
- Keyboard type cmd `130`, zone `8`; travel precision cmd `130`, zone `6`.

## Factory reset and firmware update

Factory reset is documented in the public frontend:

- Reset cmd `17` (`0x11`), zone is layer/system encoding, data `[resetType]`.
- Reset types: FullReset `0`, KeyReset `1`, LightReset `2`, USBReset `3`.
- Factory reset is FullReset with default layer/system: cmd `17`, zone `0`,
  data `[0]`.
- The web UI guards factory reset with a danger confirmation modal, clears
  local persisted state, waits about 1200 ms, and reloads device/settings.

Native decision: KeyReset is implemented for Reset This/All Layers with
capture and read-back. Factory Reset remains disabled pending Bavi's explicit
decision about guard behaviour, because he explicitly asked for direct apply
with no confirmation prompts. Enabling an unguarded factory-reset button
would be a destructive surprise; enabling it with a confirmation would
contradict his stated preference until he chooses.

Firmware update:

- The Other Settings Update Firmware action in the public frontend does not
  flash firmware over HID. If up to date it shows an info state; if an update
  is available it opens an external URL in a new browser tab.
- Native app therefore keeps firmware update disabled/offline. It should not
  claim offline firmware flashing. A future option is a clearly labelled
  external check/link only if Bavi accepts internet behaviour.

## Implemented in this pass

- Display Sync Time button enabled with documented cmd `0x0b` packet.
- Display Apply enabled for selected GIF/PNG/JPG:
  support/profile-size read, original metadata capture/log, exact GIF
  pass-through, resize/composite/quantize/re-encode when needed, 3 MiB limit
  with frame-step fallback, transfer start, no-ACK bulk send with 2 ms pacing
  and progress status, transfer end in finally-style path, metadata
  read-back verification.
- Display presets remain disabled because vendor preset media is not copied.
- Lighting tile order corrected to device mode IDs; Custom tile disabled
  pending per-key colour implementation/testing.
- Layer/system zone encoding for remap, advanced keys, key reset, and
  restore-key.
- Advanced delete packet corrected; MT hold/click selectors separated.
- Reset This/All Layers uses documented KeyReset cmd `0x11` type `1`, with
  before-capture and read-back match logging.
- Macro modifier deviceType bits corrected.
- Profile name packet length corrected; profile slots limited to 0..2.
- Sleep seconds and polling code mappings corrected.
- Other-settings writes only changed zones; read values populate controls;
  restore lengths corrected.
- Firmware version decoding corrected to major.minor.subminor.

## Still disabled / not claimed

- Factory Reset: documented, but disabled pending Bavi's explicit guard
  decision.
- Firmware update flashing: not an HID flow in the public frontend; external
  link only there, disabled in the offline native app.
- Vendor display presets: media not copied, tiles disabled.
- Custom per-key lighting: documented cmd `6`/`134`, not implemented/tested;
  Custom tile disabled.
- Display image restore: previous metadata is captured/logged, but the old
  image itself is not read back and restored.
- TABML display files, DKS/MPT/RS advanced keys, macro device read-back,
  rapid-fire/special wheel-slider remapping, cloud profiles, and receiver/
  wireless transport: not implemented in this pass.
- Debounce-mode numeric enum, side-light effect restrictions, macro loop
  mode naming, and key-ID layout beyond the verified first keys still need
  staged hardware tests with logs.

## Hardware test checklist for Bavi

1. Connect by USB cable, open the new EXE, confirm each menu shows only its
   own page.
2. Display page: press Sync Time and check the keyboard clock; send
   `gravastar-native.log` if it does not update.
3. Select the known 428x142 ARK GIF, press Apply, watch progress/status and
   the physical display animation. Send a screenshot plus
   `gravastar-native.log` if it fails or metadata mismatches.
4. Lighting: change one effect/colour, confirm direct apply, then Restore.
   Do not test Custom yet; it is intentionally disabled.
5. Other Settings: press Read, change one small option, confirm only that
   setting changes, then Restore. Especially verify sleep/polling read-back.
6. Remap/advanced/macro/profile: staged one-item tests only, with log saved
   after each. Reset layer should be tested on a layer Bavi is willing to
   reset, after noting current assignments.
