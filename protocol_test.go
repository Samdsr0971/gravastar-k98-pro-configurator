package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Bavi's v4 hardware bytes.
func TestChecksumAndPackets(t *testing.T) {
	pkt, err := buildPacket(0x82, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pkt[payloadSize-1] != 0x72 {
		t.Fatalf("info checksum = %02x, want 72 (v4 TX)", pkt[payloadSize-1])
	}
	pkt, _ = buildPacket(0x87, 0, nil)
	if pkt[payloadSize-1] != 0x6e {
		t.Fatalf("power checksum = %02x, want 6e (v4 TX)", pkt[payloadSize-1])
	}
}

func TestClassifyRealVsEcho(t *testing.T) {
	tx, _ := buildPacket(0x82, 1, nil)
	// v4 real response: 82 01 00 01 00 06 14 00 00 00 00 0c ... 4c
	rx := make([]byte, payloadSize)
	copy(rx, []byte{0x82, 0x01, 0, 1, 0, 6, 0x14, 0, 0, 0, 0, 0x0c})
	rx[payloadSize-1] = 0x4c
	real, echo := classifyResponse(tx, rx)
	if !real || echo {
		t.Fatalf("real response classified real=%v echo=%v", real, echo)
	}
	if got := decodeRead(readQuery{Cmd: 0x82, Zone: 1}, responseData(rx)); got != "uuid=14000000000c" {
		t.Fatalf("decode = %q", got)
	}
	// v3 echo: header only, zero data, device checksum 0x68 for old framing.
	echoRx := make([]byte, payloadSize)
	copy(echoRx, []byte{0x82, 0x01, 0, 1, 0, 0x0a})
	echoRx[payloadSize-1] = checksum(echoRx)
	real, echo = classifyResponse(tx, echoRx)
	if real || !echo {
		t.Fatalf("echo classified real=%v echo=%v", real, echo)
	}
	// Unsolicited status push must not match.
	push := make([]byte, payloadSize)
	copy(push, []byte{0xfe, 0x05, 0x64, 0x11})
	push[payloadSize-1] = checksum(push)
	if real, _ := classifyResponse(tx, push); real {
		t.Fatal("unsolicited fe report classified as response")
	}
}

func TestBatteryAndFirmwareDecode(t *testing.T) {
	if got := decodeRead(readQuery{Cmd: 0x87}, []byte{0x64, 0x11}); got != "battery=100% raw=64 11" {
		t.Fatalf("battery decode = %q", got)
	}
	if got := decodeRead(readQuery{Cmd: 0x82, Zone: 2}, []byte{0x28, 0x01}); got != "firmware=1.2.8" {
		t.Fatalf("firmware decode = %q", got)
	}
	if got := decodeRead(readQuery{Cmd: 0x90}, []byte{0x02}); got != "activeProfile=2" {
		t.Fatalf("profile decode = %q", got)
	}
}

func TestLightingRoundTrip(t *testing.T) {
	// Bavi's zone 1: 0b 06 96 ae e3 0c 01 ; zone 6: 03 06 ff ff ff 03 01
	rec, err := decodeLighting([]byte{0x0b, 0x06, 0x96, 0xae, 0xe3, 0x0c, 0x01}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Mode != 11 || rec.Brightness != 12 || rec.Speed != 1 {
		t.Fatalf("decoded %+v", rec)
	}
	enc, err := encodeLighting(rec, 1)
	if err != nil {
		t.Fatal(err)
	}
	pkt, err := buildPacket(0x04, 1, enc)
	if err != nil {
		t.Fatal(err)
	}
	if !validChecksum(pkt) || pkt[5] != 7 {
		t.Fatalf("write packet invalid: %s", hexBytes(pkt))
	}
	side, err := decodeLighting([]byte{0x03, 0x06, 0xff, 0xff, 0xff, 0x03, 0x01}, 6)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := encodeLighting(side, 6); err != nil {
		t.Fatal(err)
	}
	bad := rec
	bad.Brightness = 99
	if _, err := encodeLighting(bad, 1); err == nil {
		t.Fatal("out-of-range brightness accepted")
	}
}

func TestRemapPacket(t *testing.T) {
	pkts, err := remapPackets(0, [][2]interface{}{{1, uint32(0x29)}})
	if err != nil || len(pkts) != 1 {
		t.Fatalf("remapPackets: %v %d", err, len(pkts))
	}
	if pkts[0][0] != 0x03 || pkts[0][1] != 0 || !validChecksum(pkts[0]) {
		t.Fatalf("bad remap packet %s", hexBytes(pkts[0]))
	}
	vals := parseRemapRecords([]byte{0, 1, 0, 0, 0, 0x29})
	if vals[1] != 0x29 {
		t.Fatalf("parseRemapRecords %v", vals)
	}
}

func TestMacroBlobAndPackets(t *testing.T) {
	events, err := parseMacroSequence("Ctrl+C, Enter", 10)
	if err != nil || len(events) != 6 {
		t.Fatalf("parseMacroSequence %v %d", err, len(events))
	}
	pkts, err := macroPackets([]macroDef{{Name: "Copy", Events: events}})
	if err != nil || len(pkts) != 1 || pkts[0][0] != 0x05 || !validChecksum(pkts[0]) {
		t.Fatalf("macroPackets %v", err)
	}
	v, err := macroRemapValue(0, "circle", 1)
	if err != nil || v != 0x03000100 {
		t.Fatalf("macroRemapValue %x %v", v, err)
	}
}

func TestAdvancedAndProfilePackets(t *testing.T) {
	for _, kind := range []string{"SOCD", "TGL", "MT", "END", "DELETE"} {
		p, err := advancedPacket(0, kind, 10, 11, 0x04, 0x16, 200, 1)
		if err != nil || p[0] != 0x12 || !validChecksum(p) {
			t.Fatalf("advanced %s: %v", kind, err)
		}
	}
	p, err := profileNamePacket(2, "Game")
	if err != nil || p[0] != 0x1a || p[5] != 5 || !validChecksum(p) {
		t.Fatalf("profileName %v", err)
	}
	if decodeProfileName(append([]byte{4}, []byte("Game")...)) != "Game" {
		t.Fatal("decodeProfileName")
	}
	s, err := profileSelectPacket(2)
	if err != nil || s[0] != 0x10 || s[6] != 2 {
		t.Fatalf("profileSelect %v", err)
	}
}

func TestLayoutIDs(t *testing.T) {
	if layoutKeys[0].Label != "Esc" || layoutKeys[0].ID != 1 || layoutKeys[1].Usage != 0x3a {
		t.Fatalf("layout start %+v %+v", layoutKeys[0], layoutKeys[1])
	}
	if len(layoutKeys) < 95 {
		t.Fatalf("layout keys %d", len(layoutKeys))
	}
	// Real device IDs (site layout): S=44, D=45 (not visual order),
	// INS=98, DEL=99, PGUP=102, PGDN=103, END=101, Fn=72.
	for label, id := range map[string]int{"S": 44, "D": 45, "INS": 98, "DEL": 99, "PGUP": 102, "PGDN": 103, "END": 101, "Fn": 72} {
		if layoutByID[id].Label != label {
			t.Fatalf("id %d = %q, want %q", id, layoutByID[id].Label, label)
		}
	}
	seen := map[int]bool{}
	for _, k := range layoutKeys {
		if seen[k.ID] {
			t.Fatalf("duplicate key id %d", k.ID)
		}
		seen[k.ID] = true
	}
}

func TestLayerSystemZoneAndCorrections(t *testing.T) {
	if zone, err := layerSystemZone(2, true); err != nil || zone != 6 {
		t.Fatalf("layerSystemZone mac layer2 = %d %v, want 6", zone, err)
	}
	pkts, err := remapPacketsSystem(1, true, [][2]interface{}{{1, uint32(0x29)}})
	if err != nil || pkts[0][1] != 5 {
		t.Fatalf("mac remap zone = %v %v", pkts, err)
	}
	del, err := advancedPacketSystem(0, true, "DELETE", 10, 0, 0, 0, 0, 0)
	if err != nil || del[1] != 4 || del[5] != 2 {
		t.Fatalf("advanced delete = %s %v", hexBytes(del), err)
	}
	reset, err := keyResetPacket(1, false)
	if err != nil || reset[0] != 0x11 || reset[1] != 1 || reset[6] != 1 || !validChecksum(reset) {
		t.Fatalf("key reset = %s %v", hexBytes(reset), err)
	}
	if code, _ := pollingCodeForDisplayIndex(0); code != 3 {
		t.Fatalf("125Hz polling code = %d, want 3", code)
	}
	if code, _ := pollingCodeForDisplayIndex(5); code != 5 {
		t.Fatalf("4K polling code = %d, want 5", code)
	}
	if pollingDisplayIndexForCode(0) != 3 {
		t.Fatal("polling code 0 should display as 1K index 3")
	}
	if seconds, _ := sleepSecondsForDisplayIndex(9); seconds != 0 {
		t.Fatalf("never sleep seconds = %d, want 0", seconds)
	}
	if sleepDisplayIndexForSeconds(1800) != 6 {
		t.Fatal("1800s sleep should display at index 6")
	}
	if effectModeOrder[1] != 19 || effectModeOrder[2] != 1 || effectModeOrder[19] != 18 {
		t.Fatalf("effect order %v", effectModeOrder)
	}
}

func TestMacroModifierDeviceType(t *testing.T) {
	events, err := parseMacroSequence("Ctrl+C", 10)
	if err != nil {
		t.Fatal(err)
	}
	if events[0].DeviceType != 1 || events[3].DeviceType != 1 {
		t.Fatalf("modifier device types %+v", events)
	}
	blob, err := encodeMacroBlob([]macroDef{{Name: "Copy", Events: events}})
	if err != nil {
		t.Fatal(err)
	}
	// Header 4 bytes + nameLen/name (5) -> first event at offset 9.
	if blob[9]&0xf0 != 0x10 {
		t.Fatalf("ctrl down event byte = %02x, want deviceType modifier", blob[9])
	}
	// Last event is Ctrl up: 0x80 | modifier<<4.
	last := blob[len(blob)-4]
	if last&0xf0 != 0x90 {
		t.Fatalf("ctrl up event byte = %02x, want up+modifier", last)
	}
}

func TestSyncTimePacket(t *testing.T) {
	// 2026-12-18 was a Friday; construct the date directly and check
	// the documented byte layout rather than relying on weekday math.
	when := time.Date(2026, 12, 18, 4, 47, 5, 0, time.UTC)
	pkt, err := syncTimePacket(when)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0, 0, 0, 0xea, 0x07, 12, 18, 4, 47, 5, byte(int(when.Weekday())), 12, 12, 12}
	if pkt[0] != 0x0b || pkt[1] != 0 || pkt[5] != 14 || !bytes.Equal(pkt[6:20], want) || !validChecksum(pkt) {
		t.Fatalf("sync time packet %s", hexBytes(pkt))
	}
}

func TestDisplayPacketsAndHeader(t *testing.T) {
	start, err := displayDynamicStartPacket(1, 0)
	if err != nil || start[0] != 0x20 || start[1] != 6 || !bytes.Equal(start[6:10], []byte{67, 0, 1, 0}) {
		t.Fatalf("display start %s %v", hexBytes(start), err)
	}
	end, err := displayDynamicEndPacket(1)
	if err != nil || !bytes.Equal(end[6:9], []byte{3, 0, 1}) {
		t.Fatalf("display end %s %v", hexBytes(end), err)
	}
	img := preparedDisplayImage{GIF: []byte("GIF89a-test"), Width: 428, Height: 142, FPS: 15, FrameCount: 1}
	header, err := buildDisplayDynamicHeader(img)
	if err != nil || len(header) != 18 {
		t.Fatal(err)
	}
	md, err := parseDisplayDynamicHeader(header)
	if err != nil || md.FrameCount != 1 || md.FPS != 15 || md.Width != 428 || md.Height != 142 || md.BitDepth != 24 || md.FileSize != len(img.GIF) {
		t.Fatalf("metadata %+v %v", md, err)
	}
	payload := append(append([]byte(nil), header...), make([]byte, 100)...)
	packets, err := displayBulkPackets(displayCmdDataWrite, payload)
	if err != nil || len(packets) != 3 {
		t.Fatalf("bulk packets %d %v", len(packets), err)
	}
	for i, pkt := range packets {
		if pkt[0] != 0x1f || pkt[1] != 0 || pkt[2] != 3 || pkt[3] != 0 || pkt[4] != byte(i) || !validChecksum(pkt) {
			t.Fatalf("bulk packet %d %s", i, hexBytes(pkt))
		}
	}
	if packets[2][5] != 6 {
		t.Fatalf("last bulk chunk len = %d, want 6", packets[2][5])
	}
	w, h, err := parseDisplayProfileSize(append([]byte{0, 0, 0, 31}, []byte(`{"displaySize":{"w":428,"h":142}}`)...))
	if err != nil || w != 428 || h != 142 {
		t.Fatalf("profile size %dx%d %v", w, h, err)
	}
}

func TestDisplayMetadataMismatches(t *testing.T) {
	img := preparedDisplayImage{GIF: make([]byte, 1234), Width: 428, Height: 142, FPS: 15, FrameCount: 1}
	exact := displayMetadata{FrameCount: 1, FPS: 15, Width: 428, Height: 142, BitDepth: 24, FileSize: 1234}
	if got := displayMetadataMismatches(exact, img); len(got) != 0 {
		t.Fatalf("exact metadata mismatches = %v, want none", got)
	}
	// A keyboard that normalizes stored metadata must produce an exact,
	// loggable list (the upload itself is still treated as successful).
	normalized := displayMetadata{FrameCount: 1, FPS: 12, Width: 428, Height: 142, BitDepth: 24, FileSize: 1200}
	got := displayMetadataMismatches(normalized, img)
	want := []string{"fps got=12 want=15", "fileSize got=1200 want=1234"}
	if len(got) != len(want) {
		t.Fatalf("mismatches = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("mismatches = %v, want %v", got, want)
		}
	}
}

func TestPrepareDisplayStaticAndGIF(t *testing.T) {
	dir := t.TempDir()
	// Static PNG with the wrong aspect ratio -> contain-fit 428x142 GIF.
	src := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			src.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	pngPath := filepath.Join(dir, "red.png")
	f, err := os.Create(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, src); err != nil {
		t.Fatal(err)
	}
	f.Close()
	prepared, err := prepareDisplayImage(pngPath, 428, 142)
	if err != nil {
		t.Fatal(err)
	}
	if prepared.FPS != 1 || prepared.FrameCount != 1 || len(prepared.GIF) == 0 || len(prepared.GIF) > displayMaxGIFBytes {
		t.Fatalf("prepared static %+v", prepared)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(prepared.GIF))
	if err != nil || decoded.Config.Width != 428 || decoded.Config.Height != 142 {
		t.Fatalf("decoded static GIF %+v %v", decoded.Config, err)
	}

	// Exact-size GIF is passed through unchanged, fps from avg delay.
	frame := image.NewPaletted(image.Rect(0, 0, 428, 142), palette332())
	for i := range frame.Pix {
		frame.Pix[i] = 0xe0
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{5, 5}, LoopCount: 0}); err != nil {
		t.Fatal(err)
	}
	gifPath := filepath.Join(dir, "exact.gif")
	if err := os.WriteFile(gifPath, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	prepared, err = prepareDisplayImage(gifPath, 428, 142)
	if err != nil {
		t.Fatal(err)
	}
	if prepared.Reencoded || prepared.FPS != 20 || prepared.SourceFrames != 2 || !bytes.Equal(prepared.GIF, buf.Bytes()) {
		t.Fatalf("prepared exact GIF fps=%d frames=%d reencoded=%v", prepared.FPS, prepared.SourceFrames, prepared.Reencoded)
	}
}

func TestAddCustomCombo(t *testing.T) {
	list, added := addCustomCombo(nil, customCombo{Name: "Ctrl+U+J", Value: 0x0001180d})
	if !added || len(list) != 1 {
		t.Fatalf("first add: added=%v len=%d", added, len(list))
	}
	list, added = addCustomCombo(list, customCombo{Name: "Ctrl+U+J", Value: 0x0001180d})
	if added || len(list) != 1 {
		t.Fatalf("duplicate add: added=%v len=%d", added, len(list))
	}
	// Same combo under Mac is a separate menu entry.
	list, added = addCustomCombo(list, customCombo{Name: "Control+U+J", Value: 0x0001180d, Mac: true})
	if !added || len(list) != 2 {
		t.Fatalf("mac add: added=%v len=%d", added, len(list))
	}
	if _, added = addCustomCombo(list, customCombo{Name: "", Value: 1}); added {
		t.Fatal("empty name accepted")
	}
	if _, added = addCustomCombo(list, customCombo{Name: "Ctrl+X", Value: 0}); added {
		t.Fatal("zero value accepted")
	}
}

func TestSideLightModesAndMix(t *testing.T) {
	// Site-exact mix: Dream Rainbow forces Random off, so it writes
	// colorIndex 0 with the user colour in both zones; mix 7 is
	// only Random Color Shift on effects that allow it.
	if lightingMixFor(3, true, 1) != 0 || lightingMixFor(2, true, 6) != 0 ||
		lightingMixFor(1, false, 1) != 0 || lightingMixFor(1, true, 1) != 7 ||
		lightingMixFor(3, true, 6) != 7 {
		t.Fatal("lightingMixFor wrong")
	}
	// Sync mapping into the site side enum (not tile order):
	// Off 0, Endless Flow 1, Dream Rainbow 2, Always On 3,
	// Breathing 4, Marquee 5.
	for main, want := range map[int]int{0: 0, 1: 3, 2: 4, 3: 2, 10: 1, 19: 3, 11: 2, 18: 2} {
		if got := sideModeForMain(main); got != want {
			t.Fatalf("sideModeForMain(%d)=%d want %d", main, got, want)
		}
	}
	// Side Light Sync on (site photo): only Off, Always On,
	// Breathing, Dream Rainbow and Endless Flow stay enabled in
	// Key Backlight; every other effect is greyed out and a synced
	// apply falls back instead of writing it.
	for _, mode := range []int{0, 1, 2, 3, 10} {
		if !syncFxAllowed(mode) || mainModeForSync(mode) != mode {
			t.Fatalf("mode %d should stay enabled synced", mode)
		}
	}
	for mode, want := range map[int]int{19: 1, 4: 3, 5: 3, 6: 3, 7: 3, 8: 3, 9: 3,
		11: 3, 12: 3, 13: 3, 14: 3, 15: 3, 16: 3, 17: 3, 18: 3} {
		if syncFxAllowed(mode) {
			t.Fatalf("mode %d should be greyed out synced", mode)
		}
		if got := mainModeForSync(mode); got != want {
			t.Fatalf("mainModeForSync(%d)=%d want %d", mode, got, want)
		}
	}
	// Main mode must not be written to side zone.
	if _, err := encodeLighting(lightingRecord{Mode: 11, Brightness: 2, Speed: 1}, 6); err == nil {
		t.Fatal("main mode 11 accepted for side zone")
	}
	// Reza's factory side record (mode 3 = Always On, mix 6) encodes fine.
	if _, err := encodeLighting(lightingRecord{Mode: 3, Mix: 6, RGB: [3]int{255, 255, 255}, Brightness: 3, Speed: 1}, 6); err != nil {
		t.Fatal(err)
	}
	// Brightness rounding: 60% side = 2 (not truncated), >0 never 0.
	if pctToStep(60, 4) != 2 || pctToStep(10, 4) != 1 || pctToStep(0, 4) != 0 || pctToStep(100, 20) != 20 {
		t.Fatal("pctToStep wrong")
	}
	// Dream Rainbow record sent to both zones: mode 3 (keys) /
	// mode 2 (side), mix 0, user colour.
	kr := lightingSettings{Mode: 3, RGB: [3]int{255, 230, 0}, BrightPct: 50, SpeedPct: 25, Random: true}.record(1)
	sr := lightingSettings{Mode: 2, RGB: [3]int{255, 230, 0}, BrightPct: 50, SpeedPct: 25, Random: true}.record(6)
	if kr.Mode != 3 || kr.Mix != 0 || sr.Mode != 2 || sr.Mix != 0 {
		t.Fatalf("Dream Rainbow records key=%+v side=%+v", kr, sr)
	}
	// Read-back tolerance for factory palette normalization.
	got := lightingRecord{Mode: 3, Mix: 6, RGB: [3]int{255, 255, 255}, Brightness: 3, Speed: 1}
	want := lightingRecord{Mode: 3, Mix: 7, RGB: [3]int{150, 174, 227}, Brightness: 3, Speed: 1}
	if !sameLightingVerified(got, want) {
		t.Fatal("palette read-back should verify")
	}
}

func TestPerZoneLightingSettings(t *testing.T) {
	// Reza's photos: Key 50%/25%/Random off, Side 50%/25%/Random on.
	key := lightingSettings{Mode: 3, RGB: [3]int{150, 174, 227}, BrightPct: 50, SpeedPct: 25, Random: false}
	side := lightingSettings{Mode: 3, RGB: [3]int{255, 255, 255}, BrightPct: 50, SpeedPct: 25, Random: true}
	kr, sr := key.record(1), side.record(6)
	if kr.Brightness != 10 || kr.Speed != 1 || sr.Brightness != 2 || sr.Speed != 1 {
		t.Fatalf("steps key=%+v side=%+v", kr, sr)
	}
	if sr.Mix != 7 {
		t.Fatalf("side Random on must use palette mix, got %d", sr.Mix)
	}
	// Synced side write keeps the side zone's own Random state.
	main := lightingSettings{Mode: 1, RGB: [3]int{10, 20, 30}, BrightPct: 50, SpeedPct: 25, Random: false}.record(1)
	if got := syncedSideRecord(main, 50, true); got.Mix != 7 || got.Brightness != 2 {
		t.Fatalf("sync must preserve side Random on: %+v", got)
	}
	main = lightingSettings{Mode: 1, RGB: [3]int{10, 20, 30}, BrightPct: 50, SpeedPct: 25, Random: true}.record(1)
	if got := syncedSideRecord(main, 50, false); got.Mix != 0 {
		t.Fatalf("sync must preserve side Random off: %+v", got)
	}
	// Dream Rainbow forces Random off on read-back, both zones.
	if randomFromRecord(lightingRecord{Mode: 3, Mix: 7}, 1) {
		t.Fatal("main Dream Rainbow Random must read off")
	}
	if randomFromRecord(lightingRecord{Mode: 2, Mix: 7}, 6) {
		t.Fatal("side Dream Rainbow Random must read off")
	}
	if !randomFromRecord(lightingRecord{Mode: 1, Mix: 7}, 1) {
		t.Fatal("mode 1 mix 7 is Random on")
	}
}

func TestTransportSelector(t *testing.T) {
	if transportForPID(keyboardPID) != "wired" || transportForPID(receiverPID) != "2.4G" {
		t.Fatal("PID to transport mapping wrong")
	}
	if got := transportOrder("wired"); got[0] != "wired" || got[1] != "2.4G" {
		t.Fatalf("USB choice must try USB first, dongle fallback: %v", got)
	}
	if got := transportOrder("2.4G"); got[0] != "2.4G" || got[1] != "wired" {
		t.Fatalf("dongle choice must try dongle first, USB fallback: %v", got)
	}
	if got := transportOrder(""); got[0] != "wired" {
		t.Fatalf("default must be USB priority: %v", got)
	}
}

func TestSoftwareEffectNative(t *testing.T) {
	chosen := [3]int{10, 200, 90}
	for id := range softwareEffectMap {
		for _, zone := range []int{1, 6} {
			for _, random := range []bool{false, true} {
				rec, err := softwareEffectNative(id, zone, 50, 50, chosen, random)
				if err != nil {
					t.Fatalf("effect %d zone %d random %v: %v", id, zone, random, err)
				}
				if zone == 6 && rec.Mode > 5 {
					t.Fatalf("effect %d side mode %d out of side enum", id, rec.Mode)
				}
				if isRedragonEffect(id) && rec.RGB != chosen {
					t.Fatalf("Redragon effect %d zone %d must use chosen colour, got %v", id, zone, rec.RGB)
				}
				if isRedragonEffect(id) && !random && rec.Mix != 0 {
					t.Fatalf("Redragon effect %d zone %d single-colour must have mix 0, got %d", id, zone, rec.Mix)
				}
			}
		}
	}
	// Reza's log: effect 115 with Side Light Sync errored as a raw
	// native mode; with Random on it maps to keys 10 / side 1.
	if rec, err := softwareEffectNative(115, 1, 50, 50, chosen, true); err != nil || rec.Mode != 10 {
		t.Fatalf("effect 115 keys random: mode %d err %v", rec.Mode, err)
	}
	if rec, err := softwareEffectNative(115, 6, 50, 50, chosen, true); err != nil || rec.Mode != 1 {
		t.Fatalf("effect 115 side random: mode %d err %v", rec.Mode, err)
	}
	// Single-colour (Random off): rainbow modes become single-colour
	// modes in the chosen colour, both zones.
	if rec, _ := softwareEffectNative(115, 1, 50, 50, chosen, false); rec.Mode != 14 || rec.Mix != 0 || rec.RGB != chosen {
		t.Fatalf("effect 115 keys single: %+v", rec)
	}
	if rec, _ := softwareEffectNative(115, 6, 50, 50, chosen, false); rec.Mode != 5 || rec.Mix != 0 || rec.RGB != chosen {
		t.Fatalf("effect 115 side single: %+v", rec)
	}
	// Spectrum Cycle (125 -> Dream Rainbow) single-colour = Breathing
	// in the chosen colour; Random on keeps Dream Rainbow.
	if rec, _ := softwareEffectNative(125, 1, 100, 25, chosen, false); rec.Mode != 2 || rec.Brightness != 20 || rec.Speed != 1 {
		t.Fatalf("effect 125 single/bright/speed: %+v", rec)
	}
	if rec, _ := softwareEffectNative(125, 6, 100, 100, chosen, false); rec.Mode != 4 || rec.Brightness != 4 || rec.Speed != 4 {
		t.Fatalf("effect 125 side single/bright/speed: %+v", rec)
	}
	if rec, _ := softwareEffectNative(125, 1, 50, 50, chosen, true); rec.Mode != 3 {
		t.Fatalf("effect 125 random must stay colourful: %+v", rec)
	}
	if _, err := softwareEffectNative(999, 1, 50, 50, chosen, false); err == nil {
		t.Fatal("unknown software effect accepted")
	}
}
