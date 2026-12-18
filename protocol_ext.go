package main

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// Extended ByteTech write protocol. Facts were verified against public
// community documentation and the public web-driver frontend assets;
// this file is an original implementation and contains no vendor code.
// Read cmd = write cmd + 0x80 in this family (0x03/0x83 remap, 0x04/0x84
// settings, 0x12/0x92 advanced, 0x10/0x90 profile, 0x1a/0x9a profile name),
// which matches Bavi's verified K98 Pro reads. Display upload and Sync
// Time live in display.go.

func buildPacketEx(cmd, zone, reserved, total, seq byte, data []byte) ([]byte, error) {
	if len(data) > payloadSize-7 {
		return nil, fmt.Errorf("data too long: %d bytes", len(data))
	}
	buf := make([]byte, payloadSize)
	buf[0], buf[1], buf[2], buf[3], buf[4] = cmd, zone, reserved, total, seq
	buf[5] = byte(len(data))
	copy(buf[6:], data)
	buf[payloadSize-1] = checksum(buf)
	return buf, nil
}

func u16be(v int) []byte { return []byte{byte(v >> 8), byte(v)} }
func u32be(v uint32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, v)
	return b
}

// layerSystemZone encodes the zone byte used by remapping, advanced
// keys and key reset: low two bits are the layer, the next three bits
// are the system (Windows=0, Mac=1).
func layerSystemZone(layer int, osMac bool) (byte, error) {
	if layer < 0 || layer > 2 {
		return 0, fmt.Errorf("layer %d out of range", layer)
	}
	system := 0
	if osMac {
		system = 1
	}
	return byte((layer & 3) | ((system & 7) << 2)), nil
}

// --- Key remapping: cmd 0x03, zone=layer/system, records
// [keyId u16be][keycode u32be], 9 records per packet.
func remapPackets(layer int, mappings [][2]interface{}) ([][]byte, error) {
	return remapPacketsSystem(layer, false, mappings)
}

func remapPacketsSystem(layer int, osMac bool, mappings [][2]interface{}) ([][]byte, error) {
	zone, err := layerSystemZone(layer, osMac)
	if err != nil {
		return nil, err
	}
	var out [][]byte
	for i := 0; i < len(mappings); i += 9 {
		end := i + 9
		if end > len(mappings) {
			end = len(mappings)
		}
		var data []byte
		for _, m := range mappings[i:end] {
			data = append(data, u16be(m[0].(int))...)
			data = append(data, u32be(m[1].(uint32))...)
		}
		p, err := buildPacketEx(0x03, zone, 0, 1, 0, data)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// parseRemapRecords decodes a 0x83 response: 6-byte records.
func parseRemapRecords(data []byte) map[int]uint32 {
	out := map[int]uint32{}
	for i := 0; i+6 <= len(data); i += 6 {
		id := int(data[i])<<8 | int(data[i+1])
		out[id] = binary.BigEndian.Uint32(data[i+2 : i+6])
	}
	return out
}

// Macro key action value: 0x03 TT CC II (type, count, macro index).
// TT mode codes from OpenAula remap.ts: circle/button/repeat.
var macroModeCodes = map[string]uint32{"circle": 0, "button": 1, "repeat": 2}

func macroRemapValue(index int, mode string, count int) (uint32, error) {
	code, ok := macroModeCodes[mode]
	if !ok || index < 0 || index > 255 || count < 1 || count > 255 {
		return 0, fmt.Errorf("invalid macro binding index=%d mode=%s count=%d", index, mode, count)
	}
	return (0x03 << 24) | (code << 16) | (uint32(count) << 8) | uint32(index), nil
}

// --- Advanced keys: cmd 0x12, zone=layer/system, reserved=type
// (0 delete, 1 TGL, 2 MT, 3 DKS, 4 SOCD, 5 MPT, 6 END, 7 RS).
// MT data order is hold action first, then click action.
func advancedPacket(layer int, kind string, keyID, keyID2 int, action, action2 uint32, delayMs, mode int) ([]byte, error) {
	return advancedPacketSystem(layer, false, kind, keyID, keyID2, action, action2, delayMs, mode)
}

func advancedPacketSystem(layer int, osMac bool, kind string, keyID, keyID2 int, action, action2 uint32, delayMs, mode int) ([]byte, error) {
	zone, err := layerSystemZone(layer, osMac)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "SOCD":
		return buildPacketEx(0x12, zone, 4, 1, 0,
			append(append([]byte{2}, u16be(keyID)...), append(u16be(keyID2), byte(mode))...))
	case "TGL":
		return buildPacketEx(0x12, zone, 1, 1, 0,
			append(append(u16be(keyID), u32be(action)...), u16be(delayMs)...))
	case "MT":
		d := append(u16be(keyID), u32be(action)...)
		d = append(d, u32be(action2)...)
		d = append(d, u16be(delayMs)...)
		return buildPacketEx(0x12, zone, 2, 1, 0, d)
	case "END":
		return buildPacketEx(0x12, zone, 6, 1, 0,
			append(u16be(keyID), u32be(action)...))
	case "DELETE":
		return buildPacketEx(0x12, zone, 0, 1, 0, u16be(keyID))
	}
	return nil, fmt.Errorf("unsupported advanced kind %s", kind)
}

// Reset commands are cmd 0x11 with data [resetType]: FullReset=0,
// KeyReset=1, LightReset=2, USBReset=3. Key reset uses the same
// layer/system zone encoding as remapping. Factory reset is documented
// but intentionally not wired to the UI pending Bavi's explicit choice
// about guard behaviour, because he asked for no confirmation prompts.
func keyResetPacket(layer int, osMac bool) ([]byte, error) {
	zone, err := layerSystemZone(layer, osMac)
	if err != nil {
		return nil, err
	}
	return buildPacketEx(0x11, zone, 0, 1, 0, []byte{1})
}

func factoryResetPacket() ([]byte, error) {
	return buildPacketEx(0x11, 0, 0, 1, 0, []byte{0})
}

// --- Macros: cmd 0x05 blob chunks (56 data bytes, total/sequence framing,
// exact-echo ACK). Blob: N*{offset u16le,length u16le} then entries
// {nameLen u8, name, events}; event 4 bytes:
// [actionHighNibble|delay[19:16], delay[15:8], delay[7:0], actionValue].
// Event byte 0 is (up<<7)|(deviceType<<4)|(delay>>16). Device types:
// Normal=0, Modifier=1, Mouse=2, MouseX=3, MouseY=4, MouseWheel=5.
// Modifier usages are 0xe0..0xe7 and must carry deviceType=1.
type macroEvent struct {
	Usage      int  `json:"usage"`
	Down       bool `json:"down"`
	DelayMs    int  `json:"delayMs"`
	DeviceType int  `json:"deviceType,omitempty"`
}
type macroDef struct {
	Name   string       `json:"name"`
	Events []macroEvent `json:"events"`
}

// customCombo is a user-built key combo (Combos tab > Add). It is
// persisted in gravastar-local.json and shown as a tile in the
// right-hand combo menu for the OS it was created under (Win/Mac),
// so it can be reapplied to another key with one click.
type customCombo struct {
	Name  string `json:"name"`
	Value uint32 `json:"value"`
	Mac   bool   `json:"mac,omitempty"`
}

// addCustomCombo appends c unless an identical combo (same name,
// value and OS) already exists. Returns the list and whether it grew.
func addCustomCombo(list []customCombo, c customCombo) ([]customCombo, bool) {
	if c.Name == "" || c.Value == 0 {
		return list, false
	}
	for _, e := range list {
		if e.Name == c.Name && e.Value == c.Value && e.Mac == c.Mac {
			return list, false
		}
	}
	return append(list, c), true
}

// removeCustomCombo drops the matching combo (hover × on its tile).
func removeCustomCombo(list []customCombo, c customCombo) ([]customCombo, bool) {
	out := list[:0]
	removed := false
	for _, e := range list {
		if e.Name == c.Name && e.Value == c.Value && e.Mac == c.Mac {
			removed = true
			continue
		}
		out = append(out, e)
	}
	return out, removed
}

func encodeMacroBlob(macros []macroDef) ([]byte, error) {
	if len(macros) == 0 {
		return nil, nil
	}
	var entries [][]byte
	for _, m := range macros {
		name := []byte(m.Name)
		if len(name) > 255 {
			return nil, fmt.Errorf("macro name too long")
		}
		entry := []byte{byte(len(name))}
		entry = append(entry, name...)
		for _, ev := range m.Events {
			if ev.DelayMs < 0 || ev.DelayMs > 0x0fffff || ev.Usage < 0 || ev.Usage > 255 ||
				ev.DeviceType < 0 || ev.DeviceType > 5 {
				return nil, fmt.Errorf("macro event out of range: %+v", ev)
			}
			deviceType := ev.DeviceType
			if deviceType == 0 && ev.Usage >= 0xe0 && ev.Usage <= 0xe7 {
				deviceType = 1 // modifier, including macros saved by older builds
			}
			hi := byte(deviceType << 4)
			if !ev.Down {
				hi |= 0x80
			}
			entry = append(entry,
				hi|byte((ev.DelayMs>>16)&0x0f),
				byte((ev.DelayMs>>8)&0xff), byte(ev.DelayMs&0xff), byte(ev.Usage))
		}
		entries = append(entries, entry)
	}
	offset := len(entries) * 4
	var blob []byte
	for _, e := range entries {
		blob = append(blob, byte(offset), byte(offset>>8), byte(len(e)), byte(len(e)>>8))
		offset += len(e)
	}
	for _, e := range entries {
		blob = append(blob, e...)
	}
	if len(blob) > 56*255 {
		return nil, fmt.Errorf("macro library too large: %d bytes", len(blob))
	}
	return blob, nil
}

func macroPackets(macros []macroDef) ([][]byte, error) {
	blob, err := encodeMacroBlob(macros)
	if err != nil || len(blob) == 0 {
		return nil, err
	}
	total := (len(blob) + 55) / 56
	var out [][]byte
	for seq := 0; seq < total; seq++ {
		end := (seq + 1) * 56
		if end > len(blob) {
			end = len(blob)
		}
		p, err := buildPacketEx(0x05, 0, 0, byte(total), byte(seq), blob[seq*56:end])
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// parseMacroSequence parses "Ctrl+C", "Hello" style text into down/up
// events. Supported: letters, digits, space, enter, esc, tab, F1-F12,
// arrows, and Ctrl/Alt/Shift/Win modifiers joined with '+'.
var namedUsages = map[string]int{
	"esc": 0x29, "escape": 0x29, "enter": 0x28, "space": 0x2c, "tab": 0x2b,
	"backspace": 0x2a, "delete": 0x4c, "insert": 0x49, "home": 0x4a, "end": 0x4d,
	"pageup": 0x4b, "pagedown": 0x4e, "right": 0x4f, "left": 0x50, "down": 0x51, "up": 0x52,
	"ctrl": 0xe0, "control": 0xe0, "shift": 0xe1, "alt": 0xe2, "win": 0xe3,
	"f1": 0x3a, "f2": 0x3b, "f3": 0x3c, "f4": 0x3d, "f5": 0x3e, "f6": 0x3f,
	"f7": 0x40, "f8": 0x41, "f9": 0x42, "f10": 0x43, "f11": 0x44, "f12": 0x45,
}

func keyUsage(name string) (int, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	if u, ok := namedUsages[n]; ok {
		return u, true
	}
	if len(n) == 1 {
		c := n[0]
		switch {
		case c >= 'a' && c <= 'z':
			return 0x04 + int(c-'a'), true
		case c >= '1' && c <= '9':
			return 0x1e + int(c-'1'), true
		case c == '0':
			return 0x27, true
		}
	}
	return 0, false
}

func macroDeviceType(usage int) int {
	if usage >= 0xe0 && usage <= 0xe7 {
		return 1
	}
	return 0
}

func parseMacroSequence(text string, delayMs int) ([]macroEvent, error) {
	var events []macroEvent
	for _, step := range strings.Split(text, ",") {
		step = strings.TrimSpace(step)
		if step == "" {
			continue
		}
		var usages []int
		for _, part := range strings.Split(step, "+") {
			u, ok := keyUsage(part)
			if !ok {
				return nil, fmt.Errorf("unknown key %q (use e.g. Ctrl+C, Enter, F5)", strings.TrimSpace(part))
			}
			usages = append(usages, u)
		}
		for _, u := range usages {
			events = append(events, macroEvent{Usage: u, Down: true, DelayMs: delayMs, DeviceType: macroDeviceType(u)})
		}
		for i := len(usages) - 1; i >= 0; i-- {
			events = append(events, macroEvent{Usage: usages[i], Down: false, DelayMs: delayMs, DeviceType: macroDeviceType(usages[i])})
		}
	}
	if len(events) == 0 {
		return nil, fmt.Errorf("empty macro sequence")
	}
	return events, nil
}

// --- Profiles: select cmd 0x10 data=[slot]; name write cmd 0x1a
// zone=slot, data=[utf8 length, utf8 bytes...] with no padding.
func profileSelectPacket(slot int) ([]byte, error) {
	if slot < 0 || slot > 2 {
		return nil, fmt.Errorf("profile slot %d out of range", slot)
	}
	return buildPacketEx(0x10, 0, 0, 1, 0, []byte{byte(slot)})
}

func profileNamePacket(slot int, name string) ([]byte, error) {
	enc := []byte(name)
	if slot < 0 || slot > 2 || len(enc) > 55 {
		return nil, fmt.Errorf("invalid profile name/slot")
	}
	data := make([]byte, 1+len(enc))
	data[0] = byte(len(enc))
	copy(data[1:], enc)
	return buildPacketEx(0x1a, byte(slot), 0, 1, 0, data)
}

func decodeProfileName(data []byte) string {
	if len(data) == 0 || data[0] == 0xff {
		return ""
	}
	n := int(data[0])
	if n > 55 || 1+n > len(data) {
		return ""
	}
	return string(data[1 : 1+n])
}

// --- Other settings: cmd 0x04 write / 0x84 read, zone selects setting.
// 17 OS mode (0 Win,1 Mac), 21 Win lock, 19 sleep seconds (u16be,
// 0=Never), 23 polling code, 29 debounce mode, 30 debounce time
// (u16be microseconds, UI range 1..50 ms).
var pollingRates = []int{125, 250, 500, 1000, 2000, 4000, 8000}

// Polling codes are not in display order: 1K=0, 500=1, 250=2, 125=3,
// 8K=4, 4K=5, 2K=6. This slice is indexed by the UI display order above.
var pollingCodesByDisplayIndex = []int{3, 2, 1, 0, 6, 5, 4}

func pollingCodeForDisplayIndex(index int) (int, error) {
	if index < 0 || index >= len(pollingCodesByDisplayIndex) {
		return 0, fmt.Errorf("polling index %d out of range", index)
	}
	return pollingCodesByDisplayIndex[index], nil
}

func pollingDisplayIndexForCode(code int) int {
	for i, c := range pollingCodesByDisplayIndex {
		if c == code {
			return i
		}
	}
	return -1
}

var sleepOptions = []string{"30s", "1min", "2min", "5min", "10min", "15min", "30min", "1h", "2h", "Never"}
var sleepSecondsByDisplayIndex = []int{30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 0}

func sleepSecondsForDisplayIndex(index int) (int, error) {
	if index < 0 || index >= len(sleepSecondsByDisplayIndex) {
		return 0, fmt.Errorf("sleep index %d out of range", index)
	}
	return sleepSecondsByDisplayIndex[index], nil
}

func sleepDisplayIndexForSeconds(seconds int) int {
	for i, s := range sleepSecondsByDisplayIndex {
		if s == seconds {
			return i
		}
	}
	return -1
}

func settingPacket(zone int, data []byte) ([]byte, error) {
	return buildPacketEx(0x04, byte(zone), 0, 1, 0, data)
}
func settingReadQuery(zone int, what string) readQuery {
	return readQuery{Name: "settings", Cmd: 0x84, Zone: byte(zone), Data: []byte{0}, What: what}
}

// Lighting effect names as shown on the original site (screenshot order
// mapped to documented mode ids 0..19 where known).
var effectNamesEN = []string{
	"Off", "Custom (Static)", "Always On (Static)", "Breathing", "Dream Rainbow",
	"Instant Trigger", "Walking in Rain", "Rainbow Wheel", "Ripple",
	"Starry Night", "Snow Trail", "Endless Flow", "Drifting Waves",
	"Shadow Follow", "Sine Wave", "Left-Right Scan", "Spinning Windmill",
	"Rainbow Waterfall", "Blossom", "Spinning Storm",
}
var effectNamesFA = []string{
	"خاموش", "سفارشی (ثابت)", "همیشه روشن (ثابت)", "تنفسی", "رنگین‌کمان رؤیایی",
	"واکنش فوری", "قدم در باران", "چرخ رنگین‌کمان", "موجک",
	"شب پرستاره", "رد برف", "جریان بی‌پایان", "موج‌های شناور",
	"سایه‌ی دنبال‌کننده", "موج سینوسی", "اسکن چپ-راست", "آسیاب چرخان",
	"آبشار رنگین‌کمان", "شکوفه", "طوفان چرخان",
}

// effectModeOrder maps the original-site tile order to device mode IDs.
// The second tile is Custom (mode 19); the remaining tiles follow the
// device enum order 0,19,1,2,...18.
var effectModeOrder = []int{0, 19, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18}
