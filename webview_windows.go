//go:build windows

package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	webview "github.com/jchv/go-webview2"
)

//go:embed web/index.html
var webIndexHTML string

// Bavi's own ARK animations, optimized to 428x142 / 8fps / 96 colors
// (each under the 3 MiB device limit) and embedded so the Display
// preview and Custom library work out of the box.
//
// The actual K98 Pro keyboard baseplate render from the site's public
// assets (chrome frame, baked TFT + knob slot top-right), used as the
// keyboard visual background with clickable key overlays on top.
//
//go:embed web/assets/keyboard-baseplate.png
var keyboardBaseplatePNG []byte

//go:embed web/assets/logo.svg
var logoSVG []byte

// Site-look fonts (Poppins for Latin, Vazirmatn for Persian; both OFL),
// embedded so the app works fully offline.
//
//go:embed web/assets/fonts/poppins-400.ttf
var fontPoppins400 []byte

//go:embed web/assets/fonts/poppins-600.ttf
var fontPoppins600 []byte

//go:embed web/assets/fonts/poppins-700.ttf
var fontPoppins700 []byte

//go:embed web/assets/fonts/poppins-800.ttf
var fontPoppins800 []byte

//go:embed web/assets/fonts/vazirmatn-400.ttf
var fontVazir400 []byte

//go:embed web/assets/fonts/vazirmatn-600.ttf
var fontVazir600 []byte

//go:embed web/assets/fonts/vazirmatn-700.ttf
var fontVazir700 []byte

//go:embed web/assets/fonts/vazirmatn-800.ttf
var fontVazir800 []byte

func fontDataURL(b []byte) string {
	return "data:font/ttf;base64," + base64.StdEncoding.EncodeToString(b)
}

//go:embed web/assets/ark-carcha-riding.gif
var builtinRidingGIF []byte

//go:embed web/assets/ark-carcha-night.gif
var builtinNightGIF []byte

//go:embed web/assets/ark-survivor.gif
var builtinSurvivorGIF []byte

var builtinDisplayFiles = []struct {
	name string
	data []byte
}{
	{"ark-carcha-riding.gif", builtinRidingGIF},
	{"ark-carcha-night.gif", builtinNightGIF},
	{"ark-survivor.gif", builtinSurvivorGIF},
}

// seedBuiltinDisplay writes the embedded ARK GIFs into the display
// library beside the EXE (if missing), puts them first in the Custom
// list, drops stale paths, and defaults the selection to the riding
// Carcha GIF so the preview is animated immediately.
func (a *app) seedBuiltinDisplay() {
	dir := displayLibraryDir()
	_ = os.MkdirAll(dir, 0755)
	ordered := []string{}
	seen := map[string]bool{}
	for _, b := range builtinDisplayFiles {
		path := filepath.Join(dir, b.name)
		if st, err := os.Stat(path); err != nil || st.Size() != int64(len(b.data)) {
			if err := os.WriteFile(path, b.data, 0644); err != nil {
				a.logf("Display library: could not write built-in %s: %v", b.name, err)
				continue
			}
		}
		ordered = append(ordered, path)
		seen[path] = true
	}
	for _, f := range a.displayFiles {
		if seen[f] {
			continue
		}
		if _, err := os.Stat(f); err == nil {
			ordered = append(ordered, f)
			seen[f] = true
		}
	}
	a.displayFiles = ordered
	if a.selectedImage == "" || !seen[a.selectedImage] {
		if len(ordered) > 0 {
			a.selectedImage = ordered[0]
		}
	}
	a.showDisplayInfo()
	a.saveLocalState()
}

// The site's default display presets, fetched from the public web
// driver assets at Bavi's request for his personal app. Order matches
// the site (preset 4 first). Presets 1 and 4 are animated GIFs,
// 2 and 3 are static PNGs; each has a PNG thumbnail.
//
//go:embed web/assets/presets/preset-4.gif
var preset4GIF []byte

//go:embed web/assets/presets/preset-4.png
var preset4PNG []byte

//go:embed web/assets/presets/preset-1.gif
var preset1GIF []byte

//go:embed web/assets/presets/preset-1.png
var preset1PNG []byte

//go:embed web/assets/presets/preset-2.png
var preset2PNG []byte

//go:embed web/assets/presets/preset-3.png
var preset3PNG []byte

var presetDisplayFiles = []struct {
	mainName string
	main     []byte
	thumb    []byte
}{
	{"preset-4.gif", preset4GIF, preset4PNG},
	{"preset-1.gif", preset1GIF, preset1PNG},
	{"preset-2.png", preset2PNG, preset2PNG},
	{"preset-3.png", preset3PNG, preset3PNG},
}

// presetPath writes a preset's main file into the library (if needed)
// and returns its path, so Apply uploads it like any selected image.
func (a *app) presetPath(index int) (string, error) {
	if index < 0 || index >= len(presetDisplayFiles) {
		return "", fmt.Errorf("bad preset index")
	}
	p := presetDisplayFiles[index]
	dir := filepath.Join(displayLibraryDir(), "presets")
	_ = os.MkdirAll(dir, 0755)
	path := filepath.Join(dir, p.mainName)
	if st, err := os.Stat(path); err != nil || st.Size() != int64(len(p.main)) {
		if err := os.WriteFile(path, p.main, 0644); err != nil {
			return "", err
		}
	}
	return path, nil
}

func displayMime(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".gif":
		return "image/gif"
	case ".png":
		return "image/png"
	default:
		return "image/jpeg"
	}
}

// displayDataURL returns the full (animated) image as a data URL for
// the big preview. This is the missing piece that left the preview
// blank: the UI previously only ever received file names.
func (a *app) displayDataURL(index int) (string, error) {
	path := a.selectedImage
	if index >= 0 && index < len(a.displayFiles) {
		path = a.displayFiles[index]
	}
	if path == "" {
		return "", fmt.Errorf("no display image selected")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return "data:" + displayMime(path) + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// displayThumbURL returns a small first-frame JPEG data URL for a
// Custom-grid thumbnail.
func (a *app) displayThumbURL(index int) (string, error) {
	if index < 0 || index >= len(a.displayFiles) {
		return "", fmt.Errorf("bad display index")
	}
	f, err := os.Open(a.displayFiles[index])
	if err != nil {
		return "", err
	}
	defer f.Close()
	var img image.Image
	switch displayMime(a.displayFiles[index]) {
	case "image/gif":
		g, err := gif.DecodeAll(f)
		if err != nil || len(g.Image) == 0 {
			return "", fmt.Errorf("decode gif: %v", err)
		}
		img = g.Image[0]
	case "image/png":
		img, err = png.Decode(f)
	default:
		img, err = jpeg.Decode(f)
	}
	if err != nil {
		return "", err
	}
	const tw, th = 214, 71
	thumb := image.NewRGBA(image.Rect(0, 0, tw, th))
	sb := img.Bounds()
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			sx := sb.Min.X + x*sb.Dx()/tw
			sy := sb.Min.Y + y*sb.Dy()/th
			thumb.Set(x, y, color.RGBAModel.Convert(img.At(sx, sy)))
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: 72}); err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// main runs the native window with an embedded WebView2 rendering our own
// HTML/CSS/JS UI (pixel-faithful to the original site's layout). No
// external browser opens and no localhost server runs; the Go HID
// backend is exposed to JS through the goCall binding. Windows 11 ships
// the Edge WebView2 runtime, so nothing extra needs installing.
func main() {
	initStartupLog()
	defer guardStartup()
	startupLogf("init: creating app state (WebView2 UI)")
	a := newAppState()
	a.loadLocalState()
	a.seedBuiltinDisplay()

	startupLogf("init: creating WebView2 window")
	w := webview.New(false)
	if w == nil {
		panic(fmt.Errorf("WebView2 window could not be created; the Microsoft Edge WebView2 runtime may be missing"))
	}
	defer w.Destroy()
	w.SetTitle(a.tr("title"))
	winW, winH := a.windowW, a.windowH
	if winW < 1100 || winW > 3840 {
		winW = 1500
	}
	if winH < 700 || winH > 2160 {
		winH = 900
	}
	w.SetSize(winW, winH, webview.HintNone)
	setWindowIcon(w)

	a.onEvent = func(ev map[string]interface{}) {
		b, err := json.Marshal(ev)
		if err != nil {
			return
		}
		w.Dispatch(func() {
			w.Eval("window.onGoEvent && window.onGoEvent(" + string(b) + ")")
		})
	}
	if err := w.Bind("goCall", func(action, payload string) string {
		return a.dispatch(action, payload)
	}); err != nil {
		panic(fmt.Errorf("bind goCall: %w", err))
	}
	w.SetHtml(webIndexHTML)
	a.logf("Native app loaded (WebView2 UI). No localhost; network only for Google Drive cloud profiles and the automatic official firmware check.")
	go a.checkForUpdates()
	go a.monitorTransports()
	a.logf("Connect the keyboard by USB cable, then press Connect.")
	startupLogf("init: entering WebView2 message loop")
	w.Run()
	startupLogf("exit: WebView2 loop ended")
}

// setWindowIcon applies the embedded GravaStar icon (rsrc group) to the
// window/taskbar via WM_SETICON.
func setWindowIcon(w webview.WebView) {
	hwnd := uintptr(w.Window())
	if hwnd == 0 {
		return
	}
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	hInst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	// rsrc places the icon group at ID 2 (see app.ico embedding).
	icon, _, _ := user32.NewProc("LoadIconW").Call(hInst, uintptr(2))
	if icon == 0 {
		// Fall back to the first icon resource id commonly used by rsrc.
		icon, _, _ = user32.NewProc("LoadIconW").Call(hInst, uintptr(1))
	}
	if icon != 0 {
		send := user32.NewProc("SendMessageW")
		send.Call(hwnd, 0x0080, 0, icon) // WM_SETICON, ICON_SMALL
		send.Call(hwnd, 0x0080, 1, icon) // WM_SETICON, ICON_BIG
		startupLogf("init: window icon set from embedded resource")
	} else {
		startupLogf("init: window icon resource not found")
	}
	_ = unsafe.Pointer(nil)
}

// ---- Cloud profiles via Bavi's own Google Drive ----

var shell32 = syscall.NewLazyDLL("shell32.dll")

// openExternal opens a Google Drive URL (or an existing local path) in
// the default browser/Explorer. Only Drive links and existing paths
// are allowed.
func openExternal(target string) error {
	if !strings.HasPrefix(target, "https://drive.google.com/") &&
		!strings.HasPrefix(target, "https://support.gravastar.com/") {
		if _, err := os.Stat(target); err != nil {
			return fmt.Errorf("refusing to open %q", target)
		}
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	file, _ := syscall.UTF16PtrFromString(target)
	r, _, err := shell32.NewProc("ShellExecuteW").Call(0,
		uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, 1) // SW_SHOWNORMAL
	if r <= 32 {
		return fmt.Errorf("ShellExecute %s failed: %v", target, err)
	}
	return nil
}

var driveSyncCache *string

// driveSyncFolder finds a local Google Drive sync folder ("My Drive"
// / "Google Drive") if Drive for Desktop is installed, else "".
func driveSyncFolder() string {
	if driveSyncCache != nil {
		return *driveSyncCache
	}
	found := ""
	isDir := func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && st.IsDir()
	}
	if home, err := os.UserHomeDir(); err == nil {
		for _, name := range []string{"My Drive", "Google Drive", "GoogleDrive"} {
			if p := filepath.Join(home, name); isDir(p) {
				found = p
				break
			}
		}
		if found == "" {
			if entries, err := os.ReadDir(home); err == nil {
				for _, e := range entries {
					n := strings.ToLower(e.Name())
					if e.IsDir() && (strings.Contains(n, "google drive") || n == "my drive") {
						found = filepath.Join(home, e.Name())
						break
					}
				}
			}
		}
	}
	if found == "" {
		for c := 'C'; c <= 'Z' && found == ""; c++ {
			for _, name := range []string{"My Drive", "Google Drive"} {
				if p := fmt.Sprintf(`%c:\%s`, c, name); isDir(p) {
					found = p
					break
				}
			}
		}
	}
	driveSyncCache = &found
	return found
}

// currentProfileJSON exports the current profile as JSON: the last
// full device backup when available, otherwise a snapshot of the
// current in-app settings (lighting, other settings, macros).
// profileDisplayName is the onboard profile's name (renamed name if
// set, else "Onboard Profile N" like the site).
func (a *app) profileDisplayName(slot int) string {
	if slot >= 0 && slot < 3 && a.profileNames[slot] != "" {
		return a.profileNames[slot]
	}
	return fmt.Sprintf("Onboard Profile %d", slot+1)
}

func (a *app) currentProfileJSON(slot int) ([]byte, string) {
	now := time.Now()
	name := "GravaStar-K98-Pro-Profile-" + now.Format("20060102-150405") + ".json"
	var doc map[string]interface{}
	if a.backup != nil {
		doc = map[string]interface{}{}
		for k, v := range a.backup {
			doc[k] = v
		}
	} else {
		macros := []map[string]interface{}{}
		for _, m := range a.macros {
			macros = append(macros, map[string]interface{}{"name": m.Name, "events": m.Events})
		}
		doc = map[string]interface{}{
			"kind": "gravastar-native-profile", "version": 1,
			"activeProfile": a.activeProfile, "firmware": a.firmwareVer,
			"battery": a.batteryPct,
			"lighting": map[string]interface{}{
				"zone": a.lightZone, "mode": a.effectMode,
				"r": a.lightRGB[0], "g": a.lightRGB[1], "b": a.lightRGB[2],
				"brightPct": a.brightPct, "speedPct": a.speedPct,
				"syncSide": a.syncSide, "randomColor": a.randomColor,
			},
			"other": map[string]interface{}{
				"macMode": a.macMode, "winLock": a.winLock,
				"debounceMode": a.debounceModeI, "debounceMs": a.debounceMs,
				"sleepIdx": a.sleepIdx, "pollingIdx": a.pollingIdx,
			},
			"macros":       macros,
			"displayImage": filepath.Base(a.selectedImage),
			"note":         "Snapshot of current in-app settings; press Read All + Backup for a full device backup before uploading.",
		}
	}
	doc["cloudProvider"] = "Google Drive"
	doc["profileSlot"] = slot
	doc["profileName"] = a.profileDisplayName(slot)
	doc["exportedAt"] = now.Format(time.RFC3339)
	data, _ := json.MarshalIndent(doc, "", "  ")
	return data, name
}

// cloudUpload exports the current profile JSON for Google Drive: into
// the local Drive sync folder when present (Drive then uploads it
// automatically), otherwise into a cloud-profiles folder beside the
// EXE and opens Google Drive in the browser for manual upload. The
// file is listed in the Cloud profiles card either way.
func (a *app) cloudUpload(slot int) (map[string]interface{}, error) {
	data, name := a.currentProfileJSON(slot)
	sync := driveSyncFolder()
	dir := ""
	detail := "Google Drive"
	if sync != "" {
		dir = filepath.Join(sync, "GravaStar K98 Pro Profiles")
		detail = "Google Drive sync folder"
	} else {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(filepath.Dir(exe), "cloud-profiles")
		detail = "Exported for Google Drive upload"
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0644); err != nil {
		return nil, err
	}
	entry := cloudProfileEntry{
		Name: a.profileDisplayName(slot), Detail: detail, Path: path,
		UploadedAt: time.Now().Format("2006-01-02 15:04:05"),
		Data:       string(data),
	}
	kept := []cloudProfileEntry{entry}
	for _, e := range a.cloudProfiles {
		if cloudEntryKey(e) != cloudEntryKey(entry) {
			kept = append(kept, e)
		}
	}
	a.cloudProfiles = kept
	a.saveLocalState()
	opened := false
	if sync == "" {
		if err := openExternal(driveHomeURL); err != nil {
			a.logf("Cloud profile exported to %s; could not open Google Drive: %v", path, err)
		} else {
			opened = true
		}
		// Also reveal the exported file so it can be dragged into Drive.
		_ = openExternal(dir)
	}
	a.logf("Cloud profile uploaded/exported: %s (%s)", path, detail)
	a.notifyState()
	return map[string]interface{}{
		"name": name, "path": path, "sync": sync != "", "openedDrive": opened,
	}, nil
}

// applyProfileDoc writes a cloud/imported profile onto an onboard
// slot: switch to the slot, then apply its lighting, other settings
// and macros in one device operation (direct apply, read-back where
// the existing flows verify).
func (a *app) applyProfileDoc(doc map[string]interface{}, slot int, name string) {
	if slot < 0 || slot > 2 {
		slot = a.activeProfile
	}
	getMap := func(k string) map[string]interface{} {
		if m, ok := doc[k].(map[string]interface{}); ok {
			return m
		}
		return nil
	}
	getInt := func(m map[string]interface{}, k string, def int) int {
		if m != nil {
			if v, ok := m[k].(float64); ok {
				return int(v)
			}
		}
		return def
	}
	getBool := func(m map[string]interface{}, k string, def bool) bool {
		if m != nil {
			if v, ok := m[k].(bool); ok {
				return v
			}
		}
		return def
	}
	light := getMap("lighting")
	other := getMap("other")
	if light != nil {
		a.lightZone = getInt(light, "zone", a.lightZone)
		a.effectMode = getInt(light, "mode", a.effectMode)
		a.lightRGB = [3]int{getInt(light, "r", a.lightRGB[0]), getInt(light, "g", a.lightRGB[1]), getInt(light, "b", a.lightRGB[2])}
		a.brightPct = getInt(light, "brightPct", a.brightPct)
		a.speedPct = getInt(light, "speedPct", a.speedPct)
		a.syncSide = getBool(light, "syncSide", a.syncSide)
		a.randomColor = getBool(light, "randomColor", a.randomColor)
	}
	if other != nil {
		a.macMode = getBool(other, "macMode", a.macMode)
		a.winLock = getBool(other, "winLock", a.winLock)
		a.debounceModeI = getInt(other, "debounceMode", a.debounceModeI)
		a.debounceMs = getInt(other, "debounceMs", a.debounceMs)
		a.sleepIdx = getInt(other, "sleepIdx", a.sleepIdx)
		a.pollingIdx = getInt(other, "pollingIdx", a.pollingIdx)
	}
	if raw, ok := doc["macros"]; ok {
		if b, err := json.Marshal(raw); err == nil {
			var macros []macroDef
			if json.Unmarshal(b, &macros) == nil && len(macros) > 0 {
				a.macros = macros
				a.saveLocalState()
			}
		}
	}
	if pn, ok := doc["profileName"].(string); ok && pn != "" {
		a.profileNames[slot] = pn
		a.saveLocalState()
	}
	a.profileSel = slot
	a.notifyState()
	if a.conn == nil {
		a.logf("Cloud profile %q loaded into the app; connect the keyboard to write it onboard slot %d.", name, slot+1)
		return
	}
	macros := append([]macroDef(nil), a.macros...)
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		// 1) Switch to the target onboard slot and verify.
		tx, err := profileSelectPacket(slot)
		if err != nil {
			return err
		}
		a.sendWrite(conn, tx, fmt.Sprintf("select profile %d (write onboard)", slot+1))
		data, _, err := conn.readQuery(readQuery{Name: "profile", Cmd: 0x90, Zone: 0, Data: []byte{0}, What: "active profile"})
		if err == nil && len(data) >= 1 {
			a.activeProfile = int(data[0])
		}
		if a.activeProfile != slot {
			return fmt.Errorf("profile read-back mismatch: active=%d want=%d", a.activeProfile+1, slot+1)
		}
		// 2) Lighting.
		if light != nil {
			if a.syncSide && a.lightZone == 1 && !syncFxAllowed(a.effectMode) {
				a.effectMode = mainModeForSync(a.effectMode)
			}
			maxBright := 20
			if a.lightZone == 6 {
				maxBright = 4
			}
			rec := lightingRecord{Mode: a.effectMode, Mix: lightingMixFor(a.effectMode, a.randomColor, a.lightZone), RGB: a.lightRGB,
				Brightness: pctToStep(a.brightPct, maxBright), Speed: pctToStep(a.speedPct, 4)}
			if err := validateLighting(rec, a.lightZone, false); err == nil {
				var original map[int]lightingRecord
				if orig, err := a.readLightingZones(conn); err == nil {
					original = orig
					a.originalLight = original
				}
				if err := a.writeLightingZone(conn, a.lightZone, rec); err != nil {
					return err
				}
				if a.syncSide && a.lightZone == 1 {
					side := syncedSideRecord(rec, a.brightPct, a.sideRandomSetting(original))
					if err := a.writeLightingZone(conn, 6, side); err != nil {
						return err
					}
				}
			}
		}
		// 3) Other settings.
		if other != nil {
			if original, err := a.readOther(conn, false); err == nil {
				a.originalOther = original
			}
			type write struct {
				zone int
				data []byte
				what string
			}
			writes := []write{
				{17, []byte{boolByte(a.macMode)}, "OS mode"},
				{21, []byte{boolByte(a.winLock)}, "Win lock"},
				{29, []byte{byte(a.debounceModeI)}, "debounce mode"},
				{30, u16be(a.debounceMs * 1000), "debounce time (us)"},
			}
			if seconds, err := sleepSecondsForDisplayIndex(a.sleepIdx); err == nil {
				writes = append(writes, write{19, u16be(seconds), "sleep seconds"})
			}
			if code, err := pollingCodeForDisplayIndex(a.pollingIdx); err == nil {
				writes = append(writes, write{23, []byte{byte(code)}, "polling code"})
			}
			for _, w := range writes {
				tx, err := settingPacket(w.zone, w.data)
				if err != nil {
					return err
				}
				a.sendWrite(conn, tx, w.what)
			}
			_, _ = a.readOther(conn, true)
		}
		// 4) Macros.
		if len(macros) > 0 {
			packets, err := macroPackets(macros)
			if err != nil {
				return err
			}
			for i, tx := range packets {
				sent := false
				for attempt := 0; attempt < 5 && !sent; attempt++ {
					rx, err := conn.query(tx, 1000*time.Millisecond)
					if err == nil && len(rx) == len(tx) {
						same := true
						for j := range tx {
							if rx[j] != tx[j] {
								same = false
							}
						}
						sent = same
					}
					if !sent {
						time.Sleep(20 * time.Millisecond)
					}
				}
				if !sent {
					return fmt.Errorf("macro chunk %d/%d not acknowledged (exact echo missing)", i+1, len(packets))
				}
			}
		}
		a.updateTopBar()
		a.refreshProfileRows()
		a.notifyState()
		a.logf("Cloud profile %q written onboard slot %d.", name, slot+1)
		return nil
	})
}

type dispatchPayload struct {
	Zone       int          `json:"zone"`
	Mode       int          `json:"mode"`
	R          int          `json:"r"`
	G          int          `json:"g"`
	B          int          `json:"b"`
	Bright     int          `json:"bright"`
	Speed      int          `json:"speed"`
	Sync       bool         `json:"sync"`
	Random     bool         `json:"random"`
	SideRandom bool         `json:"sideRandom"`
	Live       bool         `json:"live"`
	Final      bool         `json:"final"`
	Layer      int          `json:"layer"`
	OSMac      bool         `json:"osMac"`
	KeyID      int          `json:"keyId"`
	All        bool         `json:"all"`
	Cat        string       `json:"cat"`
	Name       string       `json:"name"`
	Value      uint32       `json:"value"`
	Macro      int          `json:"macro"`
	Kind       string       `json:"kind"`
	KeyID2     int          `json:"keyId2"`
	Collapsed  bool         `json:"collapsed"`
	ActionIdx  int          `json:"actionIdx"`
	Action2Idx int          `json:"action2Idx"`
	Delay      int          `json:"delay"`
	Seq        string       `json:"seq"`
	Index      int          `json:"index"`
	Slot       int          `json:"slot"`
	Data       string       `json:"data"`
	Lang       int          `json:"lang"`
	MacMode    bool         `json:"macMode"`
	WinLock    bool         `json:"winLock"`
	DebMode    int          `json:"debounceMode"`
	DebMs      int          `json:"debounceMs"`
	SleepIdx   int          `json:"sleepIdx"`
	PollIdx    int          `json:"pollingIdx"`
	URL        string       `json:"url"`
	Events     []macroEvent `json:"events"`
	Loop       int          `json:"loop"`
	Trigger    string       `json:"trigger"`
	DefDelay   bool         `json:"defaultDelay"`
	W          int          `json:"w"`
	H          int          `json:"h"`
}

func (a *app) dispatch(action, payload string) string {
	var p dispatchPayload
	if payload != "" {
		_ = json.Unmarshal([]byte(payload), &p)
	}
	out := map[string]interface{}{"ok": true}
	switch action {
	case "getStatic":
		palettes := map[string][]paletteAction{"Basic": basicPalette()}
		for cat, items := range paletteByCategory {
			palettes[cat] = items
		}
		return mustJSON(map[string]interface{}{
			"strings": stringsTable, "layout": layoutKeys,
			"effectOrder": effectModeOrder, "effectNamesEN": effectNamesEN,
			"effectNamesFA": effectNamesFA, "categories": paletteCategories,
			"palettes":    palettes,
			"keyboardImg": "data:image/png;base64," + base64.StdEncoding.EncodeToString(keyboardBaseplatePNG),
			"logoImg":     "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(logoSVG),
			"fonts": map[string]string{
				"poppins400": fontDataURL(fontPoppins400), "poppins600": fontDataURL(fontPoppins600),
				"poppins700": fontDataURL(fontPoppins700), "poppins800": fontDataURL(fontPoppins800),
				"vazir400": fontDataURL(fontVazir400), "vazir600": fontDataURL(fontVazir600),
				"vazir700": fontDataURL(fontVazir700), "vazir800": fontDataURL(fontVazir800),
			},
		})
	case "getState":
		out["state"] = a.stateEvent()
	case "saveWindowSize":
		if p.W >= 900 && p.W <= 3840 && p.H >= 600 && p.H <= 2160 {
			a.windowW, a.windowH = p.W, p.H
			a.saveLocalState()
		}
	case "setLang":
		a.lang = p.Lang
		a.notifyState()
	case "setContext":
		changed := a.layer != p.Layer || a.osMac != p.OSMac
		a.layer, a.selectedKeyID = p.Layer, p.KeyID
		a.setOS(p.OSMac)
		a.notifyState()
		// Layer/OS switch: if this combination was never read from
		// the device, fetch it so legends match the real keymap.
		if changed && a.conn != nil {
			if _, ok := a.keymaps[keymapCacheKey(p.Layer, p.OSMac)]; !ok {
				layer, osMac := p.Layer, p.OSMac
				a.runAsync(func() error {
					conn, err := a.requireConn()
					if err != nil {
						return err
					}
					var ids []int
					for _, k := range layoutKeys {
						ids = append(ids, k.ID)
					}
					vals, err := a.readKeyValues(conn, layer, osMac, ids)
					if err != nil {
						return err
					}
					a.storeKeymap(layer, osMac, vals)
					a.notifyState()
					return nil
				})
			}
		}
	case "connect":
		a.onConnect()
	case "selectTransport":
		a.onSelectTransport(p.Name)
	case "disconnect":
		a.onDisconnect()
	case "readInfo":
		a.onRead([]string{"info"})
	case "readBattery":
		a.onRead([]string{"power"})
	case "readAll":
		a.onReadAll()
	case "readLighting":
		if p.Zone == 1 || p.Zone == 6 {
			a.setLightZone(p.Zone)
		}
		a.onReadLighting()
	case "lighting":
		// Capture this zone's settings exactly as sent; brightness,
		// speed and Random Color Shift are per-zone and must not be
		// read back from shared fields after a tab switch.
		set := lightingSettings{Mode: p.Mode, RGB: [3]int{p.R, p.G, p.B},
			BrightPct: p.Bright, SpeedPct: p.Speed, Random: p.Random}
		a.lightZone, a.effectMode = p.Zone, p.Mode
		a.lightRGB = set.RGB
		a.brightPct, a.speedPct = p.Bright, p.Speed
		a.syncSide, a.randomColor = p.Sync, p.Random
		a.storeLightingSettings(p.Zone, set)
		if p.Mode >= 99 {
			// Software effect ids (99-143) are not native modes;
			// map them per zone (and to the side zone when Sync
			// is on) instead of failing validation.
			a.applySoftwareEffect(p.Mode, p.Zone, p.Bright, p.Speed, p.Sync, [3]int{p.R, p.G, p.B}, p.Random, p.SideRandom)
			break
		}
		if a.conn != nil {
			if p.Live {
				// Color drag: apply live while dragging, final
				// verified write on release.
				a.scheduleLightingApplyLiveSettings(p.Final, p.Zone, set, p.Sync)
			} else {
				a.scheduleLightingApplySettings(p.Zone, set, p.Sync)
			}
		}
	case "restoreLighting":
		a.onRestoreLighting()
	case "syncTime":
		a.onSyncTime()
	case "displayAdd":
		data, err := base64.StdEncoding.DecodeString(p.Data)
		if err != nil {
			out["ok"] = false
			out["error"] = err.Error()
			break
		}
		dir := displayLibraryDir()
		_ = os.MkdirAll(dir, 0755)
		name := filepath.Base(p.Name)
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0644); err != nil {
			out["ok"] = false
			out["error"] = err.Error()
			break
		}
		found := false
		for _, f := range a.displayFiles {
			if f == path {
				found = true
			}
		}
		if !found {
			a.displayFiles = append(a.displayFiles, path)
		}
		a.selectedImage = path
		a.saveLocalState()
		a.showDisplayInfo()
		a.logf("Display library: added %s (press Apply to write it to the keyboard display)", path)
		a.notifyState()
	case "displaySelect":
		if p.Index >= 0 && p.Index < len(a.displayFiles) {
			a.selectedImage = a.displayFiles[p.Index]
			a.showDisplayInfo()
			a.notifyState()
			if url, err := a.displayDataURL(p.Index); err == nil {
				out["dataUrl"] = url
				out["name"] = filepath.Base(a.selectedImage)
			} else {
				out["ok"] = false
				out["error"] = err.Error()
			}
		}
	case "displayPreview":
		if url, err := a.displayDataURL(p.Index); err == nil {
			out["dataUrl"] = url
		} else {
			out["ok"] = false
			out["error"] = err.Error()
		}
	case "displayThumb":
		if url, err := a.displayThumbURL(p.Index); err == nil {
			out["dataUrl"] = url
		} else {
			out["ok"] = false
			out["error"] = err.Error()
		}
	case "presetThumb":
		if p.Index >= 0 && p.Index < len(presetDisplayFiles) {
			out["dataUrl"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(presetDisplayFiles[p.Index].thumb)
		} else {
			out["ok"] = false
		}
	case "presetSelect":
		path, err := a.presetPath(p.Index)
		if err != nil {
			out["ok"] = false
			out["error"] = err.Error()
			break
		}
		a.selectedImage = path
		a.showDisplayInfo()
		a.notifyState()
		out["dataUrl"] = "data:" + displayMime(path) + ";base64," + base64.StdEncoding.EncodeToString(presetDisplayFiles[p.Index].main)
		out["name"] = presetDisplayFiles[p.Index].mainName
	case "displayApply":
		a.onApplyDisplay()
	case "displayConvert":
		a.onConvertDisplay()
	case "remap":
		if p.Macro >= 0 && p.Cat == "Macro" {
			a.macroSel = p.Macro
			if a.conn != nil {
				a.onAssignMacro()
			}
			break
		}
		a.paletteItems = []paletteAction{{Name: p.Name, Value: p.Value}}
		a.paletteSel = 0
		if a.conn != nil {
			a.onApplyRemap()
		} else {
			a.logf("Remap selected %s; connect the keyboard to apply it directly.", p.Name)
		}
	case "comboAdd":
		// Persist the custom combo so it stays as a tile in the
		// right-hand Combos menu (per Win/Mac) across restarts.
		var added bool
		a.customCombos, added = addCustomCombo(a.customCombos, customCombo{Name: p.Name, Value: p.Value, Mac: p.OSMac})
		if added {
			a.saveLocalState()
			a.logf("Custom combo saved to menu: %s (value 0x%08x, mac=%v)", p.Name, p.Value, p.OSMac)
		}
		a.notifyState()
	case "comboDelete":
		var removed bool
		a.customCombos, removed = removeCustomCombo(a.customCombos, customCombo{Name: p.Name, Value: p.Value, Mac: p.OSMac})
		if removed {
			a.saveLocalState()
			a.logf("Custom combo deleted from menu: %s (mac=%v)", p.Name, p.OSMac)
		}
		a.notifyState()
	case "readKeymap":
		a.onReadKeymap()
	case "restoreKey":
		a.onRestoreKey()
	case "resetLayers":
		a.onResetLayers(p.All)
	case "advanced":
		a.advKind, a.advActionIdx, a.advAction2Idx, a.advDelayMs = p.Kind, p.ActionIdx, p.Action2Idx, p.Delay
		a.advKeyID, a.advKeyID2, a.advMode = p.KeyID, p.KeyID2, p.Mode
		a.onAddAdvanced()
	case "setSidebar":
		a.sidebarCollapsed = p.Collapsed
		a.saveLocalState()
	case "checkUpdates":
		go a.checkForUpdates()
		go a.monitorTransports()

	case "softwareEffect":
		// Record Sync (and the current zone/mode) in backend state:
		// without this, the next state event carried the old
		// syncSide=false and the UI toggle snapped back off, so
		// Side Light Sync could never be turned on with a
		// Redragon/Epo/Light Dance effect selected.
		a.lightZone, a.effectMode = p.Zone, p.Mode
		a.lightRGB = [3]int{p.R, p.G, p.B}
		a.brightPct, a.speedPct = p.Bright, p.Speed
		a.syncSide, a.randomColor = p.Sync, p.Random
		a.storeLightingSettings(p.Zone, lightingSettings{Mode: p.Mode, RGB: a.lightRGB,
			BrightPct: p.Bright, SpeedPct: p.Speed, Random: p.Random})
		a.applySoftwareEffect(p.Mode, p.Zone, p.Bright, p.Speed, p.Sync, a.lightRGB, p.Random, p.SideRandom)
	case "factoryReset":
		a.runAsync(func() error {
			conn, err := a.requireConn()
			if err != nil {
				return err
			}
			tx, err := factoryResetPacket()
			if err != nil {
				return err
			}
			a.logf("Factory reset confirmed in UI; sending cmd 0x11 type 0")
			a.sendWrite(conn, tx, "factory reset")
			return nil
		})
	case "downloadUpdate":
		go a.downloadAndLaunchUpdate()
	case "openFirmwarePage":
		if err := openExternal(officialK98ProURL); err != nil {
			out["ok"] = false
			out["error"] = err.Error()
		}
	case "readAdvanced":
		a.onReadAdvanced()
	case "deleteAdvanced":
		if p.KeyID > 0 {
			a.selectedKeyID = p.KeyID
		}
		a.onDeleteAdvanced()
	case "macroAdd":
		a.macroName, a.macroSeq = p.Name, p.Seq
		a.onAddMacroLocal()
	case "macroRecordSave":
		if len(p.Events) == 0 {
			out["ok"] = false
			out["error"] = "empty macro"
			break
		}
		loop := p.Loop
		if loop < 1 {
			loop = 1
		}
		if loop > 100 {
			loop = 100
		}
		var events []macroEvent
		for i := 0; i < loop && len(events) < 2000; i++ {
			for _, ev := range p.Events {
				if p.DefDelay {
					ev.DelayMs = 10
				}
				if ev.DelayMs < 0 {
					ev.DelayMs = 0
				}
				if ev.DelayMs > 60000 {
					ev.DelayMs = 60000
				}
				ev.DeviceType = macroDeviceType(ev.Usage)
				events = append(events, ev)
			}
		}
		name := p.Name
		if name == "" {
			name = fmt.Sprintf("Macro %d", len(a.macros)+1)
		}
		a.macros = append(a.macros, macroDef{Name: name, Events: events})
		a.macroSel = len(a.macros) - 1
		a.saveLocalState()
		a.notifyState()
		a.logf("Macro recorded and saved: %s (%d events, loop %d, trigger %s).", name, len(events), loop, p.Trigger)
		if a.conn != nil {
			a.onWriteMacros()
		}
	case "macroRename":
		if p.Index >= 0 && p.Index < len(a.macros) && p.Name != "" {
			a.macros[p.Index].Name = p.Name
			a.saveLocalState()
			a.notifyState()
			a.logf("Macro renamed: %s", p.Name)
			if a.conn != nil {
				a.onWriteMacros()
			}
		} else {
			out["ok"] = false
			out["error"] = "invalid macro index or empty name"
		}
	case "macroDelete":
		if p.Index >= 0 && p.Index < len(a.macros) {
			name := a.macros[p.Index].Name
			a.macros = append(a.macros[:p.Index], a.macros[p.Index+1:]...)
			if a.macroSel >= len(a.macros) {
				a.macroSel = len(a.macros) - 1
			}
			if a.macroSel < 0 {
				a.macroSel = 0
			}
			a.saveLocalState()
			a.notifyState()
			a.logf("Macro deleted: %s (%d left)", name, len(a.macros))
			if a.conn != nil && len(a.macros) > 0 {
				a.onWriteMacros()
			}
		} else {
			out["ok"] = false
			out["error"] = "invalid macro index"
		}
	case "macroWrite":
		a.onWriteMacros()
	case "macroAssign":
		a.macroSel = p.Index
		a.onAssignMacro()
	case "profileSwitch":
		a.profileSel = p.Slot
		a.onSwitchProfile()
	case "profileRename":
		a.profileSel, a.profileName = p.Slot, p.Name
		a.onRenameProfile()
	case "profileImport":
		data, err := base64.StdEncoding.DecodeString(p.Data)
		if err != nil {
			out["ok"] = false
			out["error"] = err.Error()
			break
		}
		var v map[string]interface{}
		if err := json.Unmarshal(data, &v); err != nil {
			a.logf("ERROR import: invalid JSON: %v", err)
			out["ok"] = false
			out["error"] = err.Error()
			break
		}
		a.backup = v
		a.logf("Profile/backup imported locally (not written to keyboard automatically).")
		a.notifyState()
	case "cloudUpload":
		res, err := a.cloudUpload(p.Slot)
		if err != nil {
			out["ok"] = false
			out["error"] = err.Error()
			a.logf("ERROR cloud upload: %v", err)
			break
		}
		for k, v := range res {
			out[k] = v
		}
	case "cloudOpen":
		// Open a cloud entry: its Drive link, or Drive home for a
		// locally exported file. Index -1 / empty = the Drive backup.
		target := driveBackupURL
		if p.URL != "" {
			target = p.URL
		} else if p.Index >= 0 {
			if list := a.cloudProfileList(); p.Index < len(list) {
				if list[p.Index].URL != "" {
					target = list[p.Index].URL
				} else {
					target = driveHomeURL
				}
			}
		}
		if err := openExternal(target); err != nil {
			out["ok"] = false
			out["error"] = err.Error()
		} else {
			a.logf("Opened Google Drive: %s", target)
		}

	case "profileExport":
		data, name := a.currentProfileJSON(p.Slot)
		out["text"] = string(data)
		out["name"] = name
		a.logf("Profile %d exported as %s.", p.Slot+1, name)
	case "cloudDownload":
		entry, ok := a.cloudEntryAt(p.Index)
		if !ok {
			out["ok"] = false
			out["error"] = "no such cloud profile"
			break
		}
		if entry.Data != "" {
			out["text"] = entry.Data
			out["name"] = entry.Name + ".json"
		} else if entry.Path != "" {
			if b, err := os.ReadFile(entry.Path); err == nil {
				out["text"] = string(b)
				out["name"] = filepath.Base(entry.Path)
			} else if entry.URL != "" {
				_ = openExternal(entry.URL)
				out["opened"] = true
			} else {
				out["ok"] = false
				out["error"] = a.tr("cloud_no_data")
			}
		} else if entry.URL != "" {
			if err := openExternal(entry.URL); err != nil {
				out["ok"] = false
				out["error"] = err.Error()
			} else {
				out["opened"] = true
			}
		} else {
			// Seeded entry whose file lives on Drive (e.g. "reza"):
			// open Drive so it can be downloaded there.
			_ = openExternal(driveHomeURL)
			out["opened"] = true
		}
	case "cloudDelete":
		entry, ok := a.cloudEntryAt(p.Index)
		if !ok {
			out["ok"] = false
			out["error"] = "no such cloud profile"
			break
		}
		key := cloudEntryKey(entry)
		kept := []cloudProfileEntry{}
		for _, e := range a.cloudProfiles {
			if cloudEntryKey(e) != key {
				kept = append(kept, e)
			}
		}
		a.cloudProfiles = kept
		found := false
		for _, k := range a.deletedCloud {
			if k == key {
				found = true
			}
		}
		if !found {
			a.deletedCloud = append(a.deletedCloud, key)
		}
		a.saveLocalState()
		a.notifyState()
		a.logf("Cloud profile deleted from list: %s", entry.Name)
	case "cloudWriteOnboard":
		entry, ok := a.cloudEntryAt(p.Index)
		if !ok {
			out["ok"] = false
			out["error"] = "no such cloud profile"
			break
		}
		data := entry.Data
		if data == "" && entry.Path != "" {
			if b, err := os.ReadFile(entry.Path); err == nil {
				data = string(b)
			}
		}
		if data == "" {
			out["ok"] = false
			out["error"] = a.tr("cloud_no_data")
			if entry.URL != "" {
				_ = openExternal(entry.URL)
			} else {
				_ = openExternal(driveHomeURL)
			}
			break
		}
		var doc map[string]interface{}
		if err := json.Unmarshal([]byte(data), &doc); err != nil {
			out["ok"] = false
			out["error"] = err.Error()
			break
		}
		a.backup = doc
		a.applyProfileDoc(doc, p.Slot, entry.Name)
	case "cloudOpenDrive":
		if err := openExternal(driveHomeURL); err != nil {
			out["ok"] = false
			out["error"] = err.Error()
		}
	case "other":
		a.macMode, a.winLock = p.MacMode, p.WinLock
		a.debounceModeI, a.debounceMs = p.DebMode, p.DebMs
		a.sleepIdx, a.pollingIdx = p.SleepIdx, p.PollIdx
		a.setOS(p.MacMode)
		a.scheduleOtherApply(p.Zone)
	case "readOther":
		a.onReadOther()
	case "restoreOther":
		a.onRestoreOther()
	case "backup":
		if a.backup != nil {
			b, _ := json.MarshalIndent(a.backup, "", "  ")
			out["text"] = string(b)
		}
	case "logText":
		a.mu.Lock()
		out["text"] = strings.Join(a.logLines, "\r\n")
		a.mu.Unlock()
	default:
		out["ok"] = false
		out["error"] = "unknown action " + action
	}
	return mustJSON(out)
}

func mustJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"ok":false}`
	}
	return string(b)
}

func displayLibraryDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "display-library"
	}
	return filepath.Join(filepath.Dir(exe), "display-library")
}

// applySoftwareEffect maps a software effect id (99-143) onto the
// closest native effect and writes it; with Side Light Sync on from
// the key zone, the side zone gets its own mapped native mode too
// (e.g. 115 -> keys mode 13, side mode 1), never the raw id.
// rgb/random are the Lighting Settings of the originating zone;
// sideRandom is the Side Light zone's own Random Color Shift, kept
// independent under Sync like the site. Redragon effects stay in
// the chosen single colour until their zone's Random is on.
func (a *app) applySoftwareEffect(mode, zone, bright, speed int, syncSide bool, rgb [3]int, random, sideRandom bool) {
	a.syncSide = syncSide
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		rec, err := softwareEffectNative(mode, zone, bright, speed, rgb, random)
		if err != nil {
			return err
		}
		a.logf("Software effect %d -> native zone %d mode %d rgb=%v random=%v", mode, zone, rec.Mode, rec.RGB, random)
		if err := a.writeLightingZone(conn, zone, rec); err != nil {
			return err
		}
		if syncSide && zone == 1 {
			side, err := softwareEffectNative(mode, 6, bright, speed, rgb, sideRandom)
			if err != nil {
				return err
			}
			a.logf("Software effect %d sync -> native zone 6 mode %d", mode, side.Mode)
			return a.writeLightingZone(conn, 6, side)
		}
		return nil
	})
}
