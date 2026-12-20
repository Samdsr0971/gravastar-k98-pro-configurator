package main

import (
	"encoding/hex"
	"fmt"
	"math"
	"strings"
)

// ByteTech protocol facts (public community documentation and facts
// extracted from the public web-driver frontend; original code):
// report id 9, 63-byte payload
// [cmd, zone, reserved=0, total=1, sequence=0, len, data...56, checksum]
// checksum = 0xff - ((reportID + sum(payload[0..61])) & 0xff).
// Read commands: 0x82 info, 0x83 remap, 0x84 settings/lighting,
// 0x87 battery, 0x90 active profile, 0x92 advanced, 0x9a profile name.
// Lighting write: cmd 0x04, zones 1 (keys) and 6 (side), 7-byte record
// [mode, mix, R, G, B, brightness, speed].

const (
	reportID    = 9
	payloadSize = 63
	vendorID    = 0x372e
	keyboardPID = 0x10e5
	receiverPID = 0x106c
	usagePage   = 0xff60
	usage       = 0x61
)

// transportForPID names the connection selector mode for a device:
// the keyboard PID is the USB cable, the receiver PID is the dongle.
func transportForPID(pid int) string {
	if pid == receiverPID {
		return "2.4G"
	}
	return "wired"
}

// transportOrder is the try-order for a selector choice: the chosen
// transport first, the other only as fallback. Unknown choices mean
// USB priority (the auto-switch target when the cable is plugged in).
func transportOrder(pref string) []string {
	if pref == "2.4G" {
		return []string{"2.4G", "wired"}
	}
	return []string{"wired", "2.4G"}
}

func buildPacket(cmd, zone byte, data []byte) ([]byte, error) {
	if len(data) > payloadSize-7 {
		return nil, fmt.Errorf("data too long: %d bytes", len(data))
	}
	buf := make([]byte, payloadSize)
	buf[0] = cmd
	buf[1] = zone
	buf[2] = 0
	buf[3] = 1
	buf[4] = 0
	buf[5] = byte(len(data))
	copy(buf[6:], data)
	buf[payloadSize-1] = checksum(buf)
	return buf, nil
}

func checksum(payload []byte) byte {
	sum := reportID
	for _, b := range payload[:payloadSize-1] {
		sum += int(b)
	}
	return byte(0xff - (sum & 0xff))
}

func validChecksum(payload []byte) bool {
	return len(payload) == payloadSize && payload[payloadSize-1] == checksum(payload)
}

// classifyResponse reports whether rx is a real data response to tx,
// as opposed to an all-zero echo (the v3 failure mode) or an
// unsolicited status push (cmd 0xfe).
func classifyResponse(tx, rx []byte) (real bool, echoOnly bool) {
	if len(rx) != payloadSize || len(tx) != payloadSize {
		return false, false
	}
	if rx[0] != tx[0] || rx[1] != tx[1] || !validChecksum(rx) {
		return false, false
	}
	nonZero := false
	for _, b := range rx[6 : payloadSize-1] {
		if b != 0 {
			nonZero = true
			break
		}
	}
	if !nonZero {
		return false, true
	}
	return true, false
}

// responseData extracts the declared data area of a response packet.
func responseData(rx []byte) []byte {
	if len(rx) != payloadSize {
		return nil
	}
	area := rx[6 : payloadSize-1]
	declared := int(rx[5])
	if declared > 0 {
		if declared > len(area) {
			declared = len(area)
		}
		return append([]byte(nil), area[:declared]...)
	}
	if rx[0] == 0x82 {
		fixed := map[byte]int{1: 6, 2: 2, 3: 26, 4: 56, 6: 1, 8: 1, 9: 18}
		if n, ok := fixed[rx[1]]; ok && n <= len(area) {
			return append([]byte(nil), area[:n]...)
		}
	}
	end := len(area)
	for end > 0 && area[end-1] == 0 {
		end--
	}
	return append([]byte(nil), area[:end]...)
}

func hexBytes(b []byte) string {
	parts := make([]string, len(b))
	for i, v := range b {
		parts[i] = hex.EncodeToString([]byte{v})
	}
	return strings.Join(parts, " ")
}

// Lighting record: [mode, mix, R, G, B, brightness, speed].
type lightingRecord struct {
	Mode       int    `json:"mode"`
	Mix        int    `json:"mix"`
	RGB        [3]int `json:"rgb"`
	Brightness int    `json:"brightness"`
	Speed      int    `json:"speed"`
	Raw        []byte `json:"raw"`
}

var lightingModeNamesFA = map[int]string{
	0: "خاموش", 1: "همیشه روشن", 2: "تنفسی", 3: "رنگین‌کمان رؤیایی",
	4: "واکنش فوری", 5: "قدم در باران", 6: "چرخ رنگین‌کمان", 7: "موجک",
	8: "شب پرستاره", 9: "رد برف", 10: "جریان بی‌پایان", 11: "موج‌های دنبال‌کننده",
	12: "سایه‌ی دنبال‌کننده", 13: "موج نور", 14: "اسکن چپ-راست",
	15: "آسیاب چرخان", 16: "آبشار رنگین‌کمان", 17: "شکوفه‌ی پررونق",
	18: "طوفان چرخان", 19: "سفارشی تک‌کلیدی",
}

var lightingModeNamesEN = map[int]string{
	0: "Off", 1: "Always On", 2: "Breathing", 3: "Dream Rainbow",
	4: "Instant Trigger", 5: "Walking in Rain", 6: "Rainbow Wheel",
	7: "Ripple", 8: "Starry Night", 9: "Snow Trail", 10: "Endless Flow",
	11: "Following Waves", 12: "Shadow Following", 13: "Light Wave",
	14: "Left-Right Scan", 15: "Spinning Windmill", 16: "Colorful Waterfall",
	17: "Blossom Prosperity", 18: "Spinning Storm", 19: "Custom (Static)",
}

func decodeLighting(data []byte, zone int) (lightingRecord, error) {
	if len(data) < 7 {
		return lightingRecord{}, fmt.Errorf("lighting zone %d record too short (%d bytes)", zone, len(data))
	}
	rec := lightingRecord{
		Mode: int(data[0]), Mix: int(data[1]),
		RGB:        [3]int{int(data[2]), int(data[3]), int(data[4])},
		Brightness: int(data[5]), Speed: int(data[6]),
		Raw: append([]byte(nil), data[:7]...),
	}
	if err := validateLighting(rec, zone, true); err != nil {
		return lightingRecord{}, err
	}
	return rec, nil
}

func validateLighting(rec lightingRecord, zone int, allowPerKey bool) error {
	if zone != 1 && zone != 6 {
		return fmt.Errorf("unsupported lighting zone %d", zone)
	}
	maxMode := 18
	if allowPerKey {
		maxMode = 19
	}
	// Side zone has its own smaller effect enum (decoded from the
	// site frontend enum, NOT tile order): 0 Off, 1 Endless Flow,
	// 2 Dream Rainbow, 3 Always On, 4 Breathing, 5 Marquee
	// (RunningHorse). Never write a main-zone mode
	// (e.g. 11/18) to the side zone; reads stay tolerant
	// (allowPerKey=true) so a previously written value still decodes.
	if zone == 6 && !allowPerKey {
		maxMode = 5
	}
	if rec.Mode < 0 || rec.Mode > maxMode {
		return fmt.Errorf("unsupported lighting mode %d", rec.Mode)
	}
	if rec.Mix < 0 || rec.Mix > 7 {
		return fmt.Errorf("unsupported lighting mix %d", rec.Mix)
	}
	for _, v := range rec.RGB {
		if v < 0 || v > 255 {
			return fmt.Errorf("RGB out of range")
		}
	}
	maxBright := 20
	if zone == 6 {
		maxBright = 4
	}
	if rec.Brightness < 0 || rec.Brightness > maxBright {
		return fmt.Errorf("brightness %d out of range 0..%d for zone %d", rec.Brightness, maxBright, zone)
	}
	if rec.Speed < 0 || rec.Speed > 4 {
		return fmt.Errorf("speed %d out of range 0..4", rec.Speed)
	}
	return nil
}

func encodeLighting(rec lightingRecord, zone int) ([]byte, error) {
	if err := validateLighting(rec, zone, false); err != nil {
		return nil, err
	}
	return []byte{byte(rec.Mode), byte(rec.Mix), byte(rec.RGB[0]), byte(rec.RGB[1]),
		byte(rec.RGB[2]), byte(rec.Brightness), byte(rec.Speed)}, nil
}

func sameLighting(a, b lightingRecord) bool {
	return a.Mode == b.Mode && a.Mix == b.Mix && a.RGB == b.RGB &&
		a.Brightness == b.Brightness && a.Speed == b.Speed
}

// randomColorDisabled reports whether Random Color Shift is forced
// off for an effect, exactly like the site (its disabled set is
// DreamRainbow, ColorfulWaterfall, SpinningWindmill, CustomMode).
// Dream Rainbow therefore writes colorIndex/mix=0 with the user
// colour; sending mix=7 (the random palette) made the keys sit on
// one flat colour (Reza's yellow-keys photo).
func randomColorDisabled(mode, zone int) bool {
	if zone == 6 {
		return mode == 2 // side Dream Rainbow
	}
	switch mode {
	case 3, 15, 16, 19: // Dream Rainbow, Windmill, Waterfall, Custom
		return true
	}
	return false
}

// lightingMixFor picks the mix/colorIndex byte: 7 is the internal
// random palette (Random Color Shift only), 0 is the user colour.
func lightingMixFor(mode int, random bool, zone int) int {
	if random && !randomColorDisabled(mode, zone) {
		return 7
	}
	return 0
}

// syncFxAllowed reports whether a main-zone effect may run while
// Side Light Sync is on. The site greys out every other Key
// Backlight tile in that state: only Off, Always On, Breathing,
// Dream Rainbow and Endless Flow have a side-light equivalent.
func syncFxAllowed(mode int) bool {
	switch mode {
	case 0, 1, 2, 3, 10:
		return true
	}
	return false
}

// mainModeForSync maps a main-zone effect that cannot run synced to
// the closest allowed one (Custom static -> Always On, every other
// animated effect -> Dream Rainbow), so a synced apply can never
// write a greyed-out effect.
func mainModeForSync(mode int) int {
	if syncFxAllowed(mode) {
		return mode
	}
	if mode == 19 {
		return 1
	}
	return 3
}

// sideModeForMain maps a main-zone effect to the side-zone effect
// id for Side Light Sync. Side ids are the site enum values, not
// tile order: Off 0, Endless Flow 1, Dream Rainbow 2, Always On 3,
// Breathing 4, Marquee 5. (Writing 3 for Dream Rainbow selected
// side Always On with the palette mix, which showed as segmented
// rainbow strips in Reza's photo.)
func sideModeForMain(mode int) int {
	switch mode {
	case 0:
		return 0 // Off
	case 1, 19:
		return 3 // Always On / Custom (static)
	case 2:
		return 4 // Breathing
	case 3:
		return 2 // Dream Rainbow
	case 10:
		return 1 // Endless Flow
	default:
		return 2 // other animated/rainbow effects -> Dream Rainbow
	}
}

// pctToStep converts a UI percentage to a device step with
// rounding. Plain truncation turned e.g. 60% side brightness
// into 2/4 and anything under 25% into 0 (side lights off
// while the slider showed >0).
func pctToStep(pct, max int) int {
	if pct <= 0 {
		return 0
	}
	v := (pct*max + 50) / 100
	if v < 1 {
		v = 1
	}
	if v > max {
		v = max
	}
	return v
}

// sameLightingVerified is the read-back comparison. For palette
// records (mix>=6, e.g. a factory record being restored) the
// keyboard may normalize the stored RGB, so that field is not
// treated as a failed write when mode/brightness/speed match.
func sameLightingVerified(got, want lightingRecord) bool {
	// Palette modes (Dream Rainbow / Random Color Shift) may have
	// their mix and stored RGB normalized by the keyboard; the mode
	// and the brightness/speed steps are what must match.
	if got.Mode == want.Mode && got.Mix >= 6 && want.Mix >= 6 {
		return got.Brightness == want.Brightness && got.Speed == want.Speed
	}
	return sameLighting(got, want)
}

// lightingSettings is one zone's desired Lighting Settings. Key
// Backlight (zone 1) and Side Light (zone 6) each own one: effect,
// colour, brightness %, speed % and Random Color Shift are
// independent per zone, exactly like the site tabs (Reza's photos:
// Key Brightness 50% / Speed 25% / Random off, Side Brightness 50% /
// Speed 25% / Random on).
type lightingSettings struct {
	Mode      int
	RGB       [3]int
	BrightPct int
	SpeedPct  int
	Random    bool
}

func (s lightingSettings) record(zone int) lightingRecord {
	maxBright := 20
	if zone == 6 {
		maxBright = 4
	}
	return lightingRecord{
		Mode: s.Mode, Mix: lightingMixFor(s.Mode, s.Random, zone), RGB: s.RGB,
		Brightness: pctToStep(s.BrightPct, maxBright),
		Speed:      pctToStep(s.SpeedPct, 4),
	}
}

// randomFromRecord reads Random Color Shift back from a device
// record: colorIndex 7 is the random palette, and effects where
// the site forces Random off (Dream Rainbow etc.) always read off.
func randomFromRecord(rec lightingRecord, zone int) bool {
	if randomColorDisabled(rec.Mode, zone) {
		return false
	}
	return rec.Mix == 7
}

// syncedSideRecord builds the Side Light record for Side Light Sync:
// effect/colour/brightness/speed follow the Key Backlight, but
// Random Color Shift stays the side zone's own setting and is never
// overwritten by the key zone's toggle.
func syncedSideRecord(main lightingRecord, brightPct int, sideRandom bool) lightingRecord {
	side := main
	side.Mode = sideModeForMain(main.Mode)
	side.Mix = lightingMixFor(side.Mode, sideRandom, 6)
	side.Brightness = pctToStep(brightPct, 4)
	return side
}

func keyIDData(ids []int) []byte {
	out := make([]byte, 0, len(ids)*2)
	for _, id := range ids {
		out = append(out, byte(id>>8), byte(id))
	}
	return out
}

type readQuery struct {
	Name    string
	Cmd     byte
	Zone    byte
	Data    []byte
	What    string
	Require bool // all-zero echo is failure
}

var readQueries = []readQuery{
	{"info", 0x82, 1, nil, "uuid", true},
	{"info", 0x82, 2, nil, "firmware", true},
	{"power", 0x87, 0, nil, "battery", true},
	{"profile", 0x90, 0, []byte{0}, "active profile", false},
	{"profile", 0x9a, 0, nil, "profile 0 name", false},
	{"profile", 0x9a, 1, nil, "profile 1 name", false},
	{"profile", 0x9a, 2, nil, "profile 2 name", false},
	{"keymap0", 0x83, 0, keyIDData([]int{0, 1, 2, 3, 4, 5, 6, 7, 8}), "remap records", false},
	{"keymap1", 0x83, 1, keyIDData([]int{0, 1, 2, 3, 4, 5, 6, 7, 8}), "remap records", false},
	{"customLight", 0x84, 1, nil, "lighting", false},
	{"lightData", 0x84, 6, nil, "lighting side", false},
	{"advanced", 0x92, 0, nil, "advanced positions", false},
	{"settings", 0x84, 17, nil, "OS mode", false},
	{"settings", 0x84, 21, nil, "Win lock", false},
	{"settings", 0x84, 23, []byte{0}, "polling rate code", false},
	{"settings", 0x84, 19, []byte{0}, "sleep seconds", false},
}

// decodeFirmwareVersion formats the two-byte firmware value as
// major.minor.subminor. The raw value is little-endian in the response:
// value=(data[1]<<8)|data[0], major=value>>8, minor=(value>>4)&15,
// subminor=value&15. Example: 28 01 -> 1.2.8.
func decodeFirmwareVersion(data []byte) string {
	if len(data) < 2 {
		return "unknown"
	}
	value := int(data[1])<<8 | int(data[0])
	return fmt.Sprintf("%d.%d.%d", (value>>8)&0xff, (value>>4)&0x0f, value&0x0f)
}

func decodeRead(q readQuery, data []byte) string {
	switch {
	case q.Cmd == 0x82 && q.Zone == 1 && len(data) >= 6:
		return fmt.Sprintf("uuid=%s", hex.EncodeToString(data[:6]))
	case q.Cmd == 0x82 && q.Zone == 2 && len(data) >= 2:
		return fmt.Sprintf("firmware=%s", decodeFirmwareVersion(data))
	case q.Cmd == 0x87 && len(data) >= 1:
		return fmt.Sprintf("battery=%d%% raw=%s", data[0], hexBytes(data))
	case q.Cmd == 0x90 && len(data) >= 1:
		return fmt.Sprintf("activeProfile=%d", data[0])
	case q.Cmd == 0x83:
		var parts []string
		for i := 0; i+6 <= len(data); i += 6 {
			parts = append(parts, fmt.Sprintf("key%d=0x%02x%02x%02x%02x",
				data[i+1], data[i+2], data[i+3], data[i+4], data[i+5]))
		}
		return strings.Join(parts, " ")
	case q.Cmd == 0x84 && (q.Zone == 1 || q.Zone == 6):
		if rec, err := decodeLighting(data, int(q.Zone)); err == nil {
			return fmt.Sprintf("zone=%d mode=%d mix=%d rgb=%v brightness=%d speed=%d raw=%s",
				q.Zone, rec.Mode, rec.Mix, rec.RGB, rec.Brightness, rec.Speed, hexBytes(rec.Raw))
		}
		return fmt.Sprintf("zone=%d raw=%s", q.Zone, hexBytes(data))
	default:
		return fmt.Sprintf("raw=%s", hexBytes(data))
	}
}

// Software effects (Redragon K736 PRO/Epo/Light Dance, ids 99-166) are not
// native firmware modes; like Reza's v1.2 build they map onto the
// closest native effect per zone with a representative hue.
// Map: id -> {mainMode, sideMode, hueDegrees} (mirrors SW_FX_MAP).
var softwareEffectMap = map[int][3]int{
	99: {3, 2, 0}, 100: {10, 1, 0}, 101: {2, 4, 0}, 102: {4, 5, 45}, 103: {11, 4, 200},
	110: {11, 4, 200}, 111: {7, 4, 210}, 112: {8, 5, 240}, 113: {14, 1, 140}, 114: {13, 1, 280},
	115: {10, 1, 0}, 116: {9, 4, 200}, 117: {17, 2, 320}, 118: {4, 3, 0}, 119: {15, 5, 0},
	120: {5, 4, 210}, 121: {9, 5, 220}, 122: {16, 5, 180}, 123: {1, 3, 0}, 124: {2, 4, 280},
	125: {3, 2, 0}, 130: {15, 5, 0}, 131: {4, 5, 30}, 132: {10, 1, 190}, 133: {8, 5, 240},
	134: {9, 4, 200}, 135: {14, 1, 0}, 136: {6, 2, 0}, 137: {11, 4, 190}, 140: {7, 1, 200},
	141: {4, 3, 0}, 142: {2, 4, 280}, 143: {7, 4, 210}, 126: {10, 1, 190}, 127: {12, 4, 260},
	128: {6, 2, 0}, 129: {14, 1, 120}, 144: {2, 4, 280}, 145: {5, 4, 210}, 146: {11, 4, 140},
	147: {4, 3, 0}, 148: {14, 1, 300}, 149: {3, 2, 320}, 150: {1, 3, 0}, 151: {8, 5, 30},
	152: {4, 5, 280}, 153: {4, 3, 60}, 154: {6, 2, 0}, 155: {10, 1, 200}, 156: {11, 4, 220},
	157: {11, 5, 140}, 158: {8, 5, 240}, 159: {16, 2, 200}, 160: {16, 5, 260}, 161: {15, 5, 180},
	162: {8, 5, 45}, 163: {12, 4, 260}, 164: {5, 4, 210}, 165: {16, 5, 180}, 166: {14, 5, 120},
}

func hsvRGB(hue float64) [3]int {
	h := math.Mod(hue, 360) / 60
	x := 1 - math.Abs(math.Mod(h, 2)-1)
	var r, g, b float64
	switch {
	case h < 1:
		r, g = 1, x
	case h < 2:
		r, g = x, 1
	case h < 3:
		g, b = 1, x
	case h < 4:
		g, b = x, 1
	case h < 5:
		r, b = x, 1
	default:
		r, b = 1, x
	}
	return [3]int{int(r*255 + .5), int(g*255 + .5), int(b*255 + .5)}
}

// isRedragonEffect reports whether a software effect id belongs to
// the Redragon K736 PRO set (110-129 and 140-166; 99-109 is Light
// Dance and 130-139 is Epo).
func isRedragonEffect(id int) bool {
	return (id >= 110 && id < 130) || (id >= 140 && id <= 166)
}

// singleColorNativeMode maps an inherently rainbow native mode to
// the closest animated mode that honours one user colour, so a
// Redragon effect stays single-colour until Random Color Shift is
// turned on (Reza's request). Modes that already use the user
// colour pass through unchanged.
func singleColorNativeMode(mode, zone int) int {
	if zone == 6 {
		switch mode {
		case 1: // Endless Flow (rainbow gradient) -> Marquee chase
			return 5
		case 2: // Dream Rainbow (hue cycle) -> Breathing
			return 4
		}
		return mode
	}
	switch mode {
	case 3: // Dream Rainbow -> Breathing
		return 2
	case 6: // Rainbow Wheel -> Ripple
		return 7
	case 10: // Endless Flow -> Left-Right Scan
		return 14
	case 11: // Drifting Waves (hue drift) -> Sine Wave
		return 13
	case 15: // Spinning Windmill -> Left-Right Scan
		return 14
	case 16: // Rainbow Waterfall -> Walking in Rain
		return 5
	case 17: // Blossom (pink cycle) -> Starry Night
		return 8
	case 18: // Spinning Storm -> Left-Right Scan
		return 14
	}
	return mode
}

// softwareEffectNative converts a software effect id to the native
// lighting record written to the given zone. Redragon effects are
// single-colour: they use the colour chosen in Lighting Settings
// (rgb) with mix=0, and only Random Color Shift (random=true)
// switches them to the colourful palette/original rainbow mode.
// Brightness and speed percentages always apply. Other software
// effects (Light Dance/Epo) keep their representative hue.
func softwareEffectNative(id, zone, brightPct, speedPct int, rgb [3]int, random bool) (lightingRecord, error) {
	m, ok := softwareEffectMap[id]
	if !ok {
		return lightingRecord{}, fmt.Errorf("unknown software effect %d", id)
	}
	mode := m[0]
	maxBright := 20
	if zone == 6 {
		mode, maxBright = m[1], 4
	} else if zone != 1 {
		return lightingRecord{}, fmt.Errorf("unsupported lighting zone %d", zone)
	}
	var rec lightingRecord
	if isRedragonEffect(id) {
		if random {
			// Colourful: original mapped mode + random palette
			// (rainbow modes keep mix=0 via lightingMixFor, they
			// are colourful by themselves).
			rec = lightingRecord{Mode: mode, Mix: lightingMixFor(mode, true, zone), RGB: rgb}
		} else {
			rec = lightingRecord{Mode: singleColorNativeMode(mode, zone), Mix: 0, RGB: rgb}
		}
	} else {
		rec = lightingRecord{Mode: mode, Mix: lightingMixFor(mode, zone == 1, zone),
			RGB: hsvRGB(float64(m[2]))}
	}
	rec.Brightness = pctToStep(brightPct, maxBright)
	rec.Speed = pctToStep(speedPct, 4)
	return rec, validateLighting(rec, zone, false)
}
