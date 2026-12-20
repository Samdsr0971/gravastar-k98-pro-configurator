//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lxn/walk"
)

// Palette recreated from Bavi's screenshots of the original site.
var (
	colBG       = walk.RGB(0x10, 0x18, 0x1a)
	colSidebar  = walk.RGB(0x23, 0x38, 0x3d)
	colSidebar2 = walk.RGB(0x24, 0x39, 0x3e)
	colPanel    = walk.RGB(0x2b, 0x42, 0x47)
	colCard     = walk.RGB(0x33, 0x4c, 0x52)
	colTrack    = walk.RGB(0x45, 0x5c, 0x61)
	colPanel2   = walk.RGB(0x33, 0x4a, 0x50)
	colAccent   = walk.RGB(0xd9, 0xf5, 0x27)
	colText     = walk.RGB(0xf2, 0xf5, 0xf5)
	colMuted    = walk.RGB(0x9f, 0xb3, 0xb8)
	colDarkText = walk.RGB(0x14, 0x1c, 0x1e)
	colDanger   = walk.RGB(0xe5, 0x4d, 0x4d)
)

func brush(c walk.Color) *walk.SolidColorBrush {
	b, _ := walk.NewSolidColorBrush(c)
	return b
}

var stringsTable = map[string][2]string{
	"title":             {"GravaStar Mercury K98 Pro", "GravaStar Mercury K98 Pro"},
	"profile":           {"پروفایل داخلی", "Onboard Profile"},
	"menu_settings":     {"تنظیمات کیبورد", "Keyboard Settings"},
	"menu_lighting":     {"نورپردازی", "Lighting"},
	"menu_display":      {"تنظیمات نمایشگر", "Display Settings"},
	"menu_remap":        {"تغییر کلیدها", "Key Remapping"},
	"menu_advanced":     {"کلیدهای پیشرفته", "Advanced Keys"},
	"menu_macros":       {"ماکروها", "Macros"},
	"menu_profiles":     {"پروفایل‌ها", "Profiles"},
	"menu_other":        {"تنظیمات دیگر", "Other Settings"},
	"menu_log":          {"گزارش", "Log"},
	"connect":           {"اتصال کیبورد", "Connect Keyboard"},
	"disconnect":        {"قطع اتصال", "Disconnect"},
	"not_connected":     {"کیبورد وصل نیست", "Keyboard not connected"},
	"connected":         {"وصل است", "Connected"},
	"wired":             {"سیمی", "Wired"},
	"device_info":       {"اطلاعات دستگاه", "Device Info"},
	"battery":           {"باتری", "Battery"},
	"read_all":          {"خواندن همه + ساخت پشتیبان", "Read All + Backup"},
	"save_backup":       {"ذخیره‌ی پشتیبان JSON", "Save Backup JSON"},
	"save_log":          {"ذخیره‌ی گزارش", "Save Log"},
	"copy_log_hint":     {"گزارش کامل را ذخیره کن و برای ادامه‌ی کار بفرست.", "Save the full log and send it for the next step."},
	"read_lighting":     {"خواندن نورپردازی فعلی", "Read Current Lighting"},
	"restore_light":     {"بازگردانی نورپردازی قبلی", "Restore Previous Lighting"},
	"key_backlight":     {"نور کلیدها", "Key Backlight"},
	"side_light":        {"نور کناری", "Side Light"},
	"side_sync":         {"همگام‌سازی نور کناری", "Side Light Sync"},
	"random_color":      {"تغییر رنگ تصادفی", "Random Color Shift"},
	"effect":            {"افکت نورپردازی", "Lighting Effect"},
	"color_settings":    {"تنظیمات رنگ", "Color Settings"},
	"color_presets":     {"رنگ‌های آماده", "Color Presets"},
	"brightness":        {"روشنایی", "Brightness"},
	"speed":             {"سرعت", "Speed"},
	"current":           {"وضعیت فعلی", "Current"},
	"sync_time":         {"همگام‌سازی ساعت", "Sync Time"},
	"apply":             {"اعمال", "Apply"},
	"applying_screen":   {"در حال اعمال روی نمایشگر، لطفاً صبر کن…", "Applying to the screen, please wait..."},
	"applying_failed":   {"اعمال روی نمایشگر ناموفق بود", "Applying to the screen failed"},
	"close":             {"بستن", "Close"},
	"presets":           {"پیش‌فرض‌ها", "Presets"},
	"custom":            {"سفارشی", "Custom"},
	"upload_file":       {"بارگذاری فایل (GIF/PNG/JPG، نسبت ۴۲۸×۱۴۲)", "Upload File (GIF/PNG/JPG, Ratio 428*142)"},
	"convert_png":       {"تبدیل به PNG با اندازه‌ی ۴۲۸×۱۴۲", "Convert to 428x142 PNG"},
	"display_stub":      {"فایل GIF/PNG/JPG را انتخاب کن و «اعمال» را بزن تا روی نمایشگر کیبورد نوشته شود؛ «همگام‌سازی ساعت» ساعت کامپیوتر را روی کیبورد می‌فرستد. پیش‌فرض‌های سایت و گیف‌های خودت در فهرست زیر هستند.", "Select a GIF/PNG/JPG file and press Apply to write it to the keyboard display; Sync Time sends the computer clock to the keyboard. Site presets and your own GIFs are in the lists below."},
	"reset_layer":       {"بازنشانی این لایه", "Reset This Layer"},
	"reset_all":         {"بازنشانی همه‌ی لایه‌ها", "Reset All Layers"},
	"search":            {"جست‌وجو…", "Search…"},
	"selected_key":      {"کلید انتخاب‌شده (روی کیبورد کلیک کن)", "Selected key (click on the keyboard)"},
	"restore_key":       {"بازگردانی کلید قبلی", "Restore Previous Key"},
	"read_keymap":       {"خواندن نقشه‌ی کلیدها", "Read Keymap"},
	"add_advanced":      {"افزودن کلید پیشرفته", "Add Advanced Key"},
	"configured_adv":    {"کلیدهای پیشرفته‌ی تنظیم‌شده", "Configured Advanced Keys"},
	"key_test":          {"تست کلید", "Key Test"},
	"read_advanced":     {"خواندن کلیدهای پیشرفته", "Read Advanced Keys"},
	"delete_adv":        {"حذف کلید پیشرفته‌ی انتخاب‌شده", "Delete Advanced Key for Selected Key"},
	"macro_list":        {"فهرست ماکروها", "Macro List"},
	"macro_empty":       {"ماکرو خالی است؛ برای افزودن کلیک کن", "Macro is empty, click to add"},
	"add_macro":         {"+ افزودن ماکرو", "+ Add Macro"},
	"macro_name":        {"نام ماکرو", "Macro name"},
	"macro_seq":         {"توالی (مثل Ctrl+C, Enter)", "Sequence (e.g. Ctrl+C, Enter)"},
	"write_macros":      {"نوشتن ماکروها روی کیبورد", "Write Macros to Keyboard"},
	"assign_macro":      {"اختصاص ماکرو به کلید انتخاب‌شده", "Assign Macro to Selected Key"},
	"local_profiles":    {"پروفایل‌های محلی", "Local Profiles"},
	"import_profile":    {"وارد کردن پروفایل", "Import Profile"},
	"export_profile":    {"خروجی گرفتن از پروفایل", "Export Profile"},
	"cloud_profiles":    {"پروفایل‌های ابری", "Cloud Profiles"},
	"no_cloud":          {"هنوز پروفایلی نیست (آفلاین)", "No profiles yet (offline)"},
	"cloud_desc":        {"پروفایل‌ها روی گوگل درایو خودت ذخیره می‌شوند، نه ابر گراوستار. «آپلود پروفایل» پروفایل فعلی را به‌صورت JSON خروجی می‌گیرد؛ اگر پوشه‌ی همگام‌سازی گوگل درایو روی کامپیوتر باشد همان‌جا ذخیره می‌شود، وگرنه گوگل درایو باز می‌شود تا فایل را آپلود کنی.", "Profiles are stored on your own Google Drive, not GravaStar's cloud. Upload Profile exports the current profile as JSON; if a Google Drive sync folder exists on this PC it is saved there, otherwise Google Drive opens so you can upload the exported file."},
	"upload_cloud":      {"⬆ آپلود پروفایل", "⬆ Upload Profile"},
	"download_profile":  {"دانلود", "Download"},
	"open_drive":        {"باز کردن گوگل درایو", "Open Google Drive"},
	"cloud_backup":      {"پشتیبان پروفایل در گوگل درایو", "Profile backup on Google Drive"},
	"cloud_sync_saved":  {"در پوشه‌ی همگام‌سازی گوگل درایو ذخیره شد و خودش آپلود می‌شود.", "Saved into your Google Drive sync folder; it will upload automatically."},
	"cloud_exported":    {"فایل پروفایل خروجی گرفته شد و گوگل درایو باز شد؛ فایل را آنجا آپلود کن.", "Profile file exported and Google Drive opened; upload the file there."},
	"cloud_import_hint": {"برای برگرداندن یک پروفایل، اول از گوگل درایو دانلودش کن، بعد «وارد کردن پروفایل» را بزن.", "To restore a profile, download it from Google Drive first, then press Import Profile."},
	"applying":          {"در حال استفاده", "Applying"},
	"rename_profile":    {"تغییر نام پروفایل", "Rename Profile"},
	"rename":            {"تغییر نام", "Rename"},
	"upload_to_cloud":   {"آپلود در ابر", "Upload to cloud"},
	"uploaded_profiles": {"پروفایل‌های آپلودشده", "Uploaded profiles"},
	"write_onboard":     {"نوشتن روی پروفایل داخلی", "Write onboard"},
	"delete":            {"حذف", "Delete"},
	"cloud_deleted":     {"پروفایل ابری حذف شد.", "Cloud profile deleted."},
	"cloud_no_data":     {"داده‌ی این پروفایل اینجا نیست؛ اول دانلودش کن، بعد واردش کن.", "This profile's data is not stored here; download it first, then import it."},
	"basic_settings":    {"تنظیمات پایه", "Basic Settings"},
	"mac_mode":          {"حالت مک", "Mac Mode"},
	"win_lock":          {"قفل کلید ویندوز", "Win Key Lock"},
	"debounce":          {"زمان دیبانس", "Debounce Time"},
	"sleep_timer":       {"تایمر خواب", "Sleep Timer"},
	"polling":           {"نرخ نمونه‌برداری", "Polling Rate"},
	"device_overview":   {"نمای کلی دستگاه", "Device Overview"},
	"firmware":          {"نسخه‌ی فریمور کیبورد", "Keyboard Firmware Version"},
	"update_fw":         {"به‌روزرسانی فریمور", "Update Firmware"},
	"factory_reset":     {"بازنشانی کارخانه‌ای", "Factory Reset"},
	"factory_warn":      {"هشدار: همه‌ی تنظیمات پاک می‌شود. فرمانش پیدا شده، ولی این دکمه عمداً غیرفعال است تا خودت صریح بگویی با چه محافظی فعال شود؛ چون گفتی پنجره‌ی تأیید نمی‌خواهی.", "Caution: this erases all settings. The command is known, but this button stays deliberately disabled until you explicitly choose how it should be guarded, because you asked for no confirmation prompts."},
	"read_other":        {"خواندن تنظیمات دیگر", "Read Other Settings"},
	"restore_other":     {"بازگردانی تنظیمات قبلی", "Restore Previous Settings"},
	"need_connect":      {"اول کیبورد را با کابل USB وصل کن و روی «اتصال کیبورد» بزن.", "First connect the keyboard by USB cable and press Connect."},
	"done":              {"انجام شد.", "Done."},
	"working":           {"در حال انجام… (برنامه پاسخ‌گوست، صبر کن)", "Working… (app stays responsive, please wait)"},
	"failed":            {"خطا", "Error"},
	"language":          {"English", "فارسی"},
	"hint_wired":        {"کیبورد را با کابل USB وصل کن (نه بلوتوث). روی هر کلید در نمای کیبورد کلیک کن تا انتخاب شود.", "Connect the keyboard by USB cable (not Bluetooth). Click any key in the keyboard visual to select it."},
	"lighting_settings": {"تنظیمات نورپردازی", "Lighting Settings"},
	"recently_used":     {"اخیراً استفاده‌شده", "Recently Used"},
	"onboard_profiles":  {"پروفایل‌های داخلی", "Onboard Profiles"},
	"adv_hint":          {"یک نوع کلید پیشرفته را از فهرست انتخاب کن", "Select an advanced key type from the list below"},
	"configured_hint":   {"کلیدهای پیشرفته‌ی فعال اینجا نشان داده می‌شوند", "Active advanced keys are shown here"},
	"choose_adv":        {"برای شروع یک کلید پیشرفته از سمت چپ انتخاب کن", "Choose an advanced key on the left to get started"},
	"key_test_hint":     {"کلیدهای پیشرفته‌ی تنظیم‌شده را تست کن", "Test your configured advanced keys"},
	"click_key_test":    {"برای تست روی یک کلید کلیک کن", "Click a key to test it"},
	"mac_desc":          {"در حالت مک، کلیدهای سیستمی مثل Win/Alt به Option/Command تبدیل می‌شوند.", "In Mac mode, system keys such as Win/Alt are remapped to Option/Command."},
	"win_desc":          {"وقتی فعال باشد کلید Win قفل است؛ برای جلوگیری از فشار اتفاقی هنگام بازی.", "When enabled, the Win key is locked — useful for preventing accidental presses during gaming."},
	"debounce_desc":     {"راهبرد فیلتر تریگر متناسب با سوییچ و سبک تایپت را انتخاب کن.", "Choose the trigger filtering strategy that suits your switches and typing style."},
	"sleep_desc":        {"کیبورد در حالت بی‌سیم بعد از مدتی بی‌کاری خودکار می‌خوابد تا باتری کمتر مصرف شود.", "The keyboard sleeps automatically after a period of inactivity to reduce power consumption in wireless mode."},
	"polling_desc":      {"ممکن است دستگاه بعد از تغییر نرخ نمونه‌برداری لحظه‌ای دوباره وصل شود؛ طبیعی است.", "The device may briefly reconnect after the polling rate is changed — this is normal."},
	"firmware_latest":   {"آخرین نسخه است و نیازی به به‌روزرسانی نیست", "Latest version — already up to date, no update needed"},
	"factory_desc":      {"همه‌ی تنظیمات کیبورد را به حالت کارخانه برمی‌گرداند. با احتیاط.", "Resets all keyboard settings to their factory state. Proceed with caution."},
	"search_key":        {"جست‌وجوی کلید", "Search key"},
	"not_yet":           {"این بخش هنوز فعال نشده است.", "This section is not enabled yet."},
}

type app struct {
	mw        *walk.MainWindow
	lang      int
	relabel   []func()
	sections  map[string]*walk.Composite
	menuBtns  map[string]*darkButton
	panelHost *walk.ScrollView
	current   string

	statusLabel  *walk.Label
	topConnLabel *walk.Label
	batteryLabel *walk.Label
	profileLabel *darkButton
	infoLabel    *walk.Label
	logEdit      *walk.TextEdit
	kbWidget     *walk.CustomWidget
	tabsBar      *walk.Composite
	layerTabs    []*darkButton
	osTabs       []*darkButton

	// lighting
	lightZone           int
	effectMode          int
	lightByZone         map[int]lightingRecord // last device read, per zone (1 keys, 6 side)
	effectBtns          []*darkButton
	zoneTabs            []*darkButton
	rEdit, gEdit, bEdit *walk.NumberEdit
	hexEdit             *walk.LineEdit
	brightSlider        *darkSlider
	speedSlider         *darkSlider
	brightLabel         *walk.Label
	speedLabel          *walk.Label
	syncCheck           *darkCheck
	randomCheck         *darkCheck

	// display
	displayList     *walk.ListBox
	displayPreview  *walk.CustomWidget
	displayInfo     *walk.Label
	displayFiles    []string
	selectedImage   string
	displayStatus   *walk.Label
	originalDisplay *displayMetadata

	// remap / advanced / macros
	layer          int
	osMac          bool
	selectedKeyID  int
	selectedKeyLbl *walk.Label
	paletteCat     *segmented
	paletteSearch  *walk.LineEdit
	paletteTiles   []*darkButton
	paletteSel     int
	paletteItems   []paletteAction
	remapLabel     *walk.Label
	advKind        string
	advKindBtns    map[string]*darkButton
	advAction      *darkCombo
	advAction2     *darkCombo
	advDelay       *walk.NumberEdit
	advLabel       *walk.Label
	macroList      *walk.ListBox
	macroNameEdit  *walk.LineEdit
	macroSeqEdit   *walk.LineEdit
	macros         []macroDef
	macroLabel     *walk.Label

	// profiles
	profileRows   []*darkButton
	profileSel    int
	profileNameEd *walk.LineEdit
	profilesLabel *walk.Label

	// other settings
	macCheck       *darkCheck
	winLockCheck   *darkCheck
	debounceMode   *segmented
	debounceSlider *darkSlider
	debounceLabel  *walk.Label
	sleepCombo     *segmented
	pollingCombo   *segmented
	otherLabel     *walk.Label
	firmwareLabel  *walk.Label
	sectionLabels  map[string]*walk.Label

	mu            sync.Mutex
	conn          *hidConn
	busy          bool
	batteryPct    int
	firmwareVer   string
	activeProfile int
	originalLight map[int]lightingRecord
	originalKey   *keyBackup
	originalOther map[int][]byte
	pendingOther  map[int]bool
	backup        map[string]interface{}
	// Per-zone desired lighting settings + debounce timers. One
	// shared set/timer meant switching tabs inside the debounce
	// window sent the other zone's brightness/speed/Random (or
	// dropped the first zone's edit entirely).
	lightSettings map[int]lightingSettings
	lightTimers   map[int]*time.Timer
	lightTimerGen map[int]int
	lightApplying int // zone whose write is in flight, 0 = none
	otherTimer    *time.Timer
	// Live color-drag apply (WebView UI): coalesced, throttled writes
	// while dragging, one verified final write on release.
	lightLiveTimer   *time.Timer
	lightLiveQueued  bool
	lightLiveFinal   bool
	lightLiveZone    int
	lightLiveSet     lightingSettings
	lightLiveSync    bool
	lightLiveSession bool
	lastLightLive    time.Time
	suppressPal      bool
	logLines         []string

	// WebView UI state (mirrors the walk widgets; the web UI is the
	// primary interface now, walk panels are no longer built).
	onEvent          func(map[string]interface{})
	lightRGB         [3]int
	brightPct        int
	speedPct         int
	syncSide         bool
	randomColor      bool
	advActionIdx     int
	advAction2Idx    int
	advDelayMs       int
	macroName        string
	macroSeq         string
	macroSel         int
	profileName      string
	cloudProfiles    []cloudProfileEntry
	customCombos     []customCombo
	deletedCloud     []string
	profileNames     [3]string
	windowW          int
	windowH          int
	macMode          bool
	winLock          bool
	debounceModeI    int
	debounceMs       int
	sleepIdx         int
	pollingIdx       int
	infoText         string
	remapText        string
	advText          string
	otherText        string
	displayText      string
	statusKey        string
	transport        string // "wired" or "2.4G" (receiver), empty when disconnected
	connPref         string // selector choice: "wired" (USB) or "2.4G" (dongle)
	availWired       bool   // USB configurator interface currently present
	availDongle      bool   // 2.4G receiver configurator interface present
	prevAvailUSB     bool
	pendingAutoUSB   bool
	wiredMiss        int
	userDisconnected bool
	monitorStarted   bool

	// Sidebar + online firmware check (WebView UI).
	sidebarCollapsed bool
	latestFirmware   string
	updateChecked    bool
	updateAvailable  bool
	updateBusy       bool
	updateStatus     string
	advKeyID         int
	advKeyID2        int
	advMode          int
	// keymaps caches device-read key values per "os_layer"
	// (os: 0=Win, 1=Mac; layer: 0=Default, 1=Fn, 2=Fn1) so the
	// keyboard visual can render each layer's real legends.
	keymaps map[string]map[int]uint32
}

func newAppState() *app {
	return &app{
		sections: map[string]*walk.Composite{}, menuBtns: map[string]*darkButton{},
		sectionLabels: map[string]*walk.Label{}, advKindBtns: map[string]*darkButton{},
		batteryPct: -1, activeProfile: 2, lightZone: 1, effectMode: 11,
		selectedKeyID: 1, advKind: "SOCD", profileSel: 2, pendingOther: map[int]bool{},
		lightRGB: [3]int{150, 174, 227}, brightPct: 60, speedPct: 25,
		lightSettings: map[int]lightingSettings{}, lightTimers: map[int]*time.Timer{},
		lightTimerGen: map[int]int{},
		advDelayMs:    200, macroName: "Macro 1", macroSeq: "Ctrl+C",
		debounceMs: 10, sleepIdx: 1, pollingIdx: 3, statusKey: "not_connected", connPref: "wired",
		keymaps: map[string]map[int]uint32{},
	}
}

func (a *app) notify(ev map[string]interface{}) {
	if a.onEvent != nil {
		a.onEvent(ev)
	}
}

func (a *app) stateEvent() map[string]interface{} {
	macros := []map[string]interface{}{}
	for _, m := range a.macros {
		macros = append(macros, map[string]interface{}{"name": m.Name, "events": len(m.Events)})
	}
	files := []string{}
	for _, f := range a.displayFiles {
		files = append(files, filepath.Base(f))
	}
	return map[string]interface{}{
		"type": "state", "connected": a.conn != nil, "battery": a.batteryPct, "transport": a.transport,
		"connPref": a.connPref, "availWired": a.availWired, "availDongle": a.availDongle,
		"firmware": a.firmwareVer, "activeProfile": a.activeProfile, "lang": a.lang,
		"statusKey": a.statusKey, "busy": a.busy,
		"lightZone": a.lightZone, "effectMode": a.effectMode,
		"r": a.lightRGB[0], "g": a.lightRGB[1], "b": a.lightRGB[2],
		"brightPct": a.brightPct, "speedPct": a.speedPct,
		"syncSide": a.syncSide, "randomColor": a.randomColor,
		"lightZones": a.lightZonesState(),
		"layer":      a.layer, "osMac": a.osMac, "selectedKeyID": a.selectedKeyID,
		"macMode": a.macMode, "winLock": a.winLock,
		"debounceMode": a.debounceModeI, "debounceMs": a.debounceMs,
		"sleepIdx": a.sleepIdx, "pollingIdx": a.pollingIdx,
		"macros": macros, "displayFiles": files,
		"selectedImage": filepath.Base(a.selectedImage),
		"infoText":      a.infoText, "remapText": a.remapText, "advText": a.advText,
		"otherText": a.otherText, "displayText": a.displayText,
		"backupReady":   a.backup != nil,
		"cloudProfiles": a.cloudProfileList(), "profileNames": a.profileNames,
		"customCombos":     a.customCombos,
		"driveSyncFolder":  driveSyncFolder(),
		"sidebarCollapsed": a.sidebarCollapsed,
		"keymaps":          a.keymaps,
		"latestFirmware":   a.latestFirmware,
		"updateChecked":    a.updateChecked,
		"updateAvailable":  a.updateAvailable,
		"updateBusy":       a.updateBusy, "updateStatus": a.updateStatus,
	}
}

func (a *app) notifyState() { a.notify(a.stateEvent()) }

// uiSync runs fn on the walk UI thread when walk exists, else inline
// (WebView mode: state is plain fields + event notification).
func (a *app) uiSync(fn func()) {
	if a.mw != nil {
		go a.mw.Synchronize(fn)
	} else {
		fn()
	}
}

type keyBackup struct {
	Layer int
	OSMac bool
	KeyID int
	Value uint32
}

func (a *app) tr(key string) string {
	if s, ok := stringsTable[key]; ok {
		return s[a.lang]
	}
	return key
}

func (a *app) logf(format string, args ...interface{}) {
	line := fmt.Sprintf("[%s] %s", time.Now().UTC().Format(time.RFC3339), fmt.Sprintf(format, args...))
	a.mu.Lock()
	a.logLines = append(a.logLines, line)
	a.mu.Unlock()
	startupLogf("%s", line)
	a.notify(map[string]interface{}{"type": "log", "line": line})
	if a.mw != nil && a.logEdit != nil {
		// Never call Synchronize synchronously: from the UI thread it can
		// deadlock and freeze the window (Bavi's hang). Post it async.
		go a.mw.Synchronize(func() {
			if a.logEdit != nil {
				a.logEdit.AppendText(line + "\r\n")
			}
		})
	}
}

func (a *app) setStatus(key string) {
	a.statusKey = key
	a.notifyState()
	if a.mw == nil {
		return
	}
	go a.mw.Synchronize(func() {
		if a.statusLabel != nil {
			a.statusLabel.SetText(a.tr(key))
		}
	})
}

func (a *app) label(parent walk.Container, key string, color walk.Color, size int) *walk.Label {
	l, _ := walk.NewLabel(parent)
	l.SetTextColor(color)
	if f, err := walk.NewFont("Segoe UI", size, 0); err == nil {
		l.SetFont(f)
	}
	set := func() { l.SetText(a.tr(key)) }
	set()
	a.relabel = append(a.relabel, set)
	return l
}

func (a *app) rawLabel(parent walk.Container, text string, color walk.Color, size int) *walk.Label {
	l, _ := walk.NewLabel(parent)
	l.SetText(text)
	l.SetTextColor(color)
	if f, err := walk.NewFont("Segoe UI", size, 0); err == nil {
		l.SetFont(f)
	}
	return l
}

func (a *app) button(parent walk.Container, key string, onClick func()) *darkButton {
	b := newDarkButton(parent, onClick)
	set := func() { b.SetText(a.tr(key)) }
	set()
	a.relabel = append(a.relabel, set)
	return b
}

func (a *app) rawButton(parent walk.Container, text string, onClick func()) *darkButton {
	b := newDarkButton(parent, onClick)
	b.SetText(text)
	return b
}

func composite(parent walk.Container, bg walk.Color, vertical bool) *walk.Composite {
	c, _ := walk.NewComposite(parent)
	c.SetBackground(brush(bg))
	var layout *walk.BoxLayout
	if vertical {
		layout = walk.NewVBoxLayout()
	} else {
		layout = walk.NewHBoxLayout()
	}
	layout.SetMargins(walk.Margins{HNear: 8, VNear: 6, HFar: 8, VFar: 6})
	layout.SetSpacing(6)
	c.SetLayout(layout)
	return c
}

// card is a bordered-look panel like the original site's setting cards.
func card(parent walk.Container) *walk.Composite {
	c := composite(parent, colCard, true)
	return c
}

// heading is a bold white section title.
func (a *app) heading(parent walk.Container, key string, size int) *walk.Label {
	l, _ := walk.NewLabel(parent)
	l.SetTextColor(colText)
	if f, err := walk.NewFont("Segoe UI", size, walk.FontBold); err == nil {
		l.SetFont(f)
	}
	set := func() { l.SetText(a.tr(key)) }
	set()
	a.relabel = append(a.relabel, set)
	return l
}

// desc is a muted description line under a heading.
func (a *app) desc(parent walk.Container, key string) *walk.Label {
	return a.label(parent, key, colMuted, 9)
}

// tabLabel is a clickable pill tab like the original site.
func (a *app) tabLabel(parent walk.Container, text string, active bool, onClick func()) *darkButton {
	b := newDarkButton(parent, onClick)
	b.SetText(text)
	b.SetMinMaxSize(walk.Size{Width: 110, Height: 28}, walk.Size{Width: 150, Height: 28})
	styleTab(b, active)
	return b
}

// Selected tab: yellow background with BLACK text (readable).
func styleTab(b *darkButton, active bool) {
	b.SetSelected(active)
}

// showSection makes exactly one page visible. Every panel is toggled
// unconditionally: walk's Visible() is IsWindowVisible, which is false
// for every panel while the main window is still hidden at startup, so
// the old "only toggle if Visible() differs" check never hid the other
// pages and all of them showed stacked together (Bavi: "همه به هم ریخته
// شدن"). Never gate SetVisible on Visible() here.
func (a *app) showSection(id string) {
	if a.sections[id] == nil {
		return
	}
	a.current = id
	// Suspend redraw while toggling panels so switching pages does
	// not flicker through intermediate layouts.
	if a.mw != nil {
		a.mw.SetSuspended(true)
	}
	for name, panel := range a.sections {
		panel.SetVisible(name == id)
	}
	for name, btn := range a.menuBtns {
		btn.SetSelected(name == id)
	}
	// The keyboard visual + Win/Mac/layer tabs belong only to the pages
	// that show them on the original site; hiding them elsewhere keeps
	// each menu fully separate instead of bleeding into other pages.
	showKB := id == "lighting" || id == "remap" || id == "advanced" || id == "macros"
	if a.kbWidget != nil {
		a.kbWidget.SetVisible(showKB)
	}
	if a.tabsBar != nil {
		a.tabsBar.SetVisible(showKB)
	}
	if a.mw != nil {
		a.mw.SetSuspended(false)
	}
	// Re-layout the host so the newly shown page gets the full content
	// area and no leftover geometry from the previous page remains.
	if a.panelHost != nil {
		a.panelHost.RequestLayout()
		a.panelHost.Invalidate()
	}
	if p := a.sections[id]; p != nil {
		p.RequestLayout()
		p.Invalidate()
	}
	if a.mw != nil {
		a.mw.RequestLayout()
	}
	a.logf("Page shown: %s (only this page visible)", id)
}

func (a *app) toggleLang() {
	a.lang = 1 - a.lang
	for _, f := range a.relabel {
		f()
	}
	a.refreshEffectButtons()
	a.updateTopBar()
	a.refreshProfileRows()
	a.updateSelectedKeyLabel()
	if a.kbWidget != nil {
		a.kbWidget.Invalidate()
	}
}

func (a *app) updateTopBar() {
	a.notifyState()
	if a.topConnLabel == nil {
		return
	}
	if a.conn != nil {
		a.topConnLabel.SetText("K98 Pro   ⌨ " + a.tr("wired"))
	} else {
		a.topConnLabel.SetText("K98 Pro")
	}
	if a.batteryLabel != nil {
		if a.batteryPct >= 0 {
			a.batteryLabel.SetText(fmt.Sprintf("▰ %d%%", a.batteryPct))
		} else {
			a.batteryLabel.SetText("--%")
		}
	}
	if a.profileLabel != nil {
		a.profileLabel.SetText(fmt.Sprintf("%s %d  ›", a.tr("profile"), a.activeProfile+1))
	}
	if a.firmwareLabel != nil && a.firmwareVer != "" {
		a.firmwareLabel.SetText(a.tr("firmware") + ": V" + a.firmwareVer)
	}
}

// runAsync runs fn off the UI thread; it returns false (and runs
// nothing) when another device operation is already in flight, so
// callers that must not lose the latest state can retry.
func (a *app) runAsync(fn func() error) bool {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		a.logf("Busy: previous device operation still running, ignoring click.")
		return false
	}
	a.busy = true
	a.mu.Unlock()
	a.setStatus("working")
	a.notifyState()
	go func() {
		// Watchdog: log every 5s while an operation runs so a stall is
		// pinpointed in Bavi's log instead of a silent freeze.
		done := make(chan struct{})
		go func() {
			start := time.Now()
			for {
				select {
				case <-done:
					return
				case <-time.After(5 * time.Second):
					a.logf("WATCHDOG: device operation still running after %s", time.Since(start).Round(time.Second))
				}
			}
		}()
		defer close(done)
		defer func() {
			a.mu.Lock()
			a.busy = false
			a.mu.Unlock()
			a.notifyState()
			if r := recover(); r != nil {
				a.logf("PANIC in action: %v", r)
			}
		}()
		start := time.Now()
		a.logf("OP start")
		err := fn()
		a.logf("OP end after %s err=%v", time.Since(start).Round(time.Millisecond), err)
		if err != nil {
			a.logf("ERROR: %v", err)
			a.setStatus("failed")
		} else {
			a.setStatus("connected")
		}
	}()
	return true
}

func (a *app) requireConn() (*hidConn, error) {
	if a.conn == nil {
		return nil, fmt.Errorf("%s", a.tr("need_connect"))
	}
	return a.conn, nil
}

func mainWalk() {
	initStartupLog()
	defer guardStartup()
	startupLogf("init: creating app state (full original-site UI)")
	a := newAppState()
	a.loadLocalState()
	startupLogf("init: walk.NewMainWindow")
	mw, err := walk.NewMainWindow()
	if err != nil {
		panic(fmt.Errorf("walk.NewMainWindow: %w", err))
	}
	a.mw = mw
	// Window/taskbar icon from the icon group embedded by rsrc (group ID 2).
	if icon, err := walk.NewIconFromResourceId(2); err == nil {
		mw.SetIcon(icon)
	} else {
		startupLogf("init: window icon not set: %v", err)
	}
	mw.SetTitle(a.tr("title"))
	mw.SetSize(walk.Size{Width: 1180, Height: 760})
	mw.SetMinMaxSize(walk.Size{Width: 980, Height: 620}, walk.Size{})
	mw.SetBackground(brush(colBG))
	rootLayout := walk.NewHBoxLayout()
	rootLayout.SetMargins(walk.Margins{})
	rootLayout.SetSpacing(0)
	mw.SetLayout(rootLayout)

	startupLogf("init: building sidebar")
	a.buildSidebar(mw)
	startupLogf("init: building main area and all pages")
	a.buildMain(mw)
	a.showSection("lighting")
	a.logf("Native app loaded. No browser, no localhost, no network.")
	a.logf("Connect the keyboard by USB cable, then press Connect.")
	startupLogf("init: showing main window")
	mw.Show()
	startupLogf("init: entering message loop (window visible=%v)", mw.Visible())
	code := mw.Run()
	startupLogf("exit: message loop ended, code=%d", code)
}

func (a *app) buildSidebar(parent walk.Container) {
	sidebar := composite(parent, colSidebar, true)
	sidebar.SetMinMaxSize(walk.Size{Width: 222, Height: 0}, walk.Size{Width: 222, Height: 0})
	brand := a.rawLabel(sidebar, "GravaStar", colText, 18)
	brand.SetMinMaxSize(walk.Size{Height: 34}, walk.Size{Height: 34})
	// Black onboard-profile selector with yellow text, like the site.
	a.profileLabel = a.rawButton(sidebar, "", func() { a.showSection("profiles") })
	a.profileLabel.align = walk.TextLeft
	a.profileLabel.fontSize = 11
	a.profileLabel.SetMinMaxSize(walk.Size{Width: 200, Height: 34}, walk.Size{Width: 214, Height: 34})
	a.label(sidebar, "menu_settings", colMuted, 10)
	menu := []struct{ id, key, icon string }{
		{"lighting", "menu_lighting", "bulb"},
		{"display", "menu_display", "monitor"},
		{"remap", "menu_remap", "remap"},
		{"advanced", "menu_advanced", "advanced"},
		{"macros", "menu_macros", "macro"},
		{"profiles", "menu_profiles", "profiles"},
		{"other", "menu_other", "gear"},
		{"settings", "menu_settings", "settings"},
		{"log", "menu_log", "log"},
	}
	for _, item := range menu {
		id := item.id
		btn := a.button(sidebar, item.key, func() { a.showSection(id) })
		btn.align = walk.TextLeft
		btn.icon = item.icon
		btn.fontSize = 11
		btn.SetMinMaxSize(walk.Size{Width: 200, Height: 38}, walk.Size{Width: 214, Height: 38})
		a.menuBtns[id] = btn
	}
	spacer, _ := walk.NewLabel(sidebar)
	spacer.SetText("")
	a.button(sidebar, "language", func() { a.toggleLang() })
	a.statusLabel = a.label(sidebar, "not_connected", colMuted, 10)
}

func (a *app) buildMain(parent walk.Container) {
	mainCol := composite(parent, colBG, true)
	topBar := composite(mainCol, colBG, false)
	a.topConnLabel = a.rawLabel(topBar, "K98 Pro", colText, 14)
	a.topConnLabel.SetMinMaxSize(walk.Size{Width: 180}, walk.Size{Width: 220})
	a.batteryLabel = a.rawLabel(topBar, "--%", colAccent, 14)
	a.batteryLabel.SetMinMaxSize(walk.Size{Width: 70}, walk.Size{Width: 90})
	connectBtn := a.button(topBar, "connect", a.onConnect)
	connectBtn.SetPrimary(true)
	connectBtn.align = walk.TextLeft
	connectBtn.icon = "plug"
	a.button(topBar, "disconnect", a.onDisconnect)

	kb, err := walk.NewCustomWidget(mainCol, 0, a.paintKeyboard)
	if err == nil {
		a.kbWidget = kb
		kb.SetMinMaxSize(walk.Size{Height: 205}, walk.Size{Height: 205})
		kb.SetBackground(brush(colBG))
		kb.SetInvalidatesOnResize(true)
		kb.SetPaintMode(walk.PaintBuffered)
		kb.MouseDown().Attach(a.onKeyboardClick)
	}

	// Win/Mac + layer tabs under the keyboard, like the original.
	tabs := composite(mainCol, colBG, false)
	a.tabsBar = tabs
	osTrack := composite(tabs, colTrack, false)
	a.osTabs = []*darkButton{
		a.tabLabel(osTrack, "Win", true, func() { a.setOS(false) }),
		a.tabLabel(osTrack, "Mac", false, func() { a.setOS(true) }),
	}
	layerTrack := composite(tabs, colTrack, false)
	for i, name := range []string{"Default Layer", "FnLayer", "Fn1Layer"} {
		layer := i
		a.layerTabs = append(a.layerTabs,
			a.tabLabel(layerTrack, name, i == 0, func() { a.setLayer(layer) }))
	}
	a.selectedKeyLbl = a.rawLabel(tabs, "", colAccent, 10)
	a.updateSelectedKeyLabel()

	// Scrollable panel host: page content taller than the window scrolls
	// instead of overflowing/clipping.
	panelHost, _ := walk.NewScrollView(mainCol)
	a.panelHost = panelHost
	panelHost.SetBackground(brush(colPanel))
	panelHost.SetScrollbars(false, true)
	hostLayout := walk.NewVBoxLayout()
	hostLayout.SetMargins(walk.Margins{HNear: 4, VNear: 4, HFar: 4, VFar: 4})
	hostLayout.SetSpacing(0)
	panelHost.SetLayout(hostLayout)
	a.buildLightingPanel(panelHost)
	a.buildDisplayPanel(panelHost)
	a.buildRemapPanel(panelHost)
	a.buildAdvancedPanel(panelHost)
	a.buildMacrosPanel(panelHost)
	a.buildProfilesPanel(panelHost)
	a.buildOtherPanel(panelHost)
	a.buildSettingsPanel(panelHost)
	a.buildLogPanel(panelHost)
}

func (a *app) setOS(mac bool) {
	a.osMac = mac
	a.macMode = mac
	if len(a.osTabs) == 2 {
		styleTab(a.osTabs[0], !mac)
		styleTab(a.osTabs[1], mac)
	}
	if a.macCheck != nil {
		a.macCheck.SetChecked(mac)
	}
}

func (a *app) setLayer(layer int) {
	a.layer = layer
	for i, t := range a.layerTabs {
		styleTab(t, i == layer)
	}
	a.logf("Layer selected: %d", layer)
}

func (a *app) updateSelectedKeyLabel() {
	if a.selectedKeyLbl == nil {
		return
	}
	k := layoutByID[a.selectedKeyID]
	a.selectedKeyLbl.SetText(fmt.Sprintf("%s: %s (id %d)", a.tr("selected_key"), k.Label, k.ID))
}

func (a *app) newPanel(host walk.Container, id string) *walk.Composite {
	p := composite(host, colPanel, true)
	// Every page starts hidden; showSection reveals exactly one.
	// Building all pages visible and relying on a later toggle is what
	// left them stacked on top of each other.
	p.SetVisible(false)
	a.sections[id] = p
	return p
}

func numberEdit(parent walk.Container, min, max, val float64) *walk.NumberEdit {
	ne, _ := walk.NewNumberEdit(parent)
	ne.SetRange(min, max)
	ne.SetDecimals(0)
	ne.SetValue(val)
	ne.SetMinMaxSize(walk.Size{Width: 70}, walk.Size{Width: 70})
	styleDarkNumberEdit(ne)
	return ne
}

// ---------------- Lighting page ----------------

func (a *app) buildLightingPanel(host walk.Container) {
	p := a.newPanel(host, "lighting")
	tabs := composite(p, colPanel, false)
	zoneTrack := composite(tabs, colTrack, false)
	a.zoneTabs = []*darkButton{
		a.tabLabel(zoneTrack, a.tr("key_backlight"), true, func() { a.setLightZone(1) }),
		a.tabLabel(zoneTrack, a.tr("side_light"), false, func() { a.setLightZone(6) }),
	}
	a.relabel = append(a.relabel, func() {
		a.zoneTabs[0].SetText(a.tr("key_backlight"))
		a.zoneTabs[1].SetText(a.tr("side_light"))
	})
	// Lighting Effect card with the 20-effect tile grid.
	ec := card(p)
	a.heading(ec, "effect", 11)
	for row := 0; row < 4; row++ {
		r := composite(ec, colCard, false)
		for col := 0; col < 5; col++ {
			mode := effectModeOrder[row*5+col]
			m := mode
			b := a.rawButton(r, "", func() { a.setEffect(m) })
			if m == 19 {
				// Per-key custom colours are documented but not yet
				// implemented/tested; do not send a guessed record.
				b.SetEnabled(false)
			}
			b.fontSize = 9
			b.SetMinMaxSize(walk.Size{Width: 132, Height: 34}, walk.Size{Width: 176, Height: 34})
			a.effectBtns = append(a.effectBtns, b)
		}
	}
	a.refreshEffectButtons()
	// Side Light Sync toggle card.
	sc := card(p)
	a.syncCheck = newDarkCheck(sc)
	a.syncCheck.SetMinMaxSize(walk.Size{Width: 300, Height: 34}, walk.Size{Width: 760, Height: 34})
	// Lighting Settings card: yellow sliders + Random Color Shift toggle.
	lc := card(p)
	a.heading(lc, "lighting_settings", 11)
	bRow := composite(lc, colCard, false)
	a.label(bRow, "brightness", colText, 10).SetMinMaxSize(walk.Size{Width: 90}, walk.Size{Width: 90})
	a.brightSlider = newDarkSlider(bRow, 0, 100, 60)
	a.brightLabel = a.rawLabel(bRow, "60%", colAccent, 11)
	a.brightSlider.onChange = func() {
		a.brightLabel.SetText(fmt.Sprintf("%d%%", a.brightSlider.Value()))
		a.scheduleLightingApply()
	}
	sRow := composite(lc, colCard, false)
	a.label(sRow, "speed", colText, 10).SetMinMaxSize(walk.Size{Width: 90}, walk.Size{Width: 90})
	a.speedSlider = newDarkSlider(sRow, 0, 100, 25)
	a.speedLabel = a.rawLabel(sRow, "25%", colAccent, 11)
	a.speedSlider.onChange = func() {
		a.speedLabel.SetText(fmt.Sprintf("%d%%", a.speedSlider.Value()))
		a.scheduleLightingApply()
	}
	a.randomCheck = newDarkCheck(lc)
	a.randomCheck.SetMinMaxSize(walk.Size{Width: 300, Height: 34}, walk.Size{Width: 760, Height: 34})
	setChecks := func() {
		a.syncCheck.SetText(a.tr("side_sync"))
		a.randomCheck.SetText(a.tr("random_color"))
	}
	setChecks()
	a.relabel = append(a.relabel, setChecks)
	a.syncCheck.onChange = func() { a.scheduleLightingApply() }
	a.randomCheck.onChange = func() { a.scheduleLightingApply() }
	// Color Settings card: hue gradient, HEX/RGB, presets, recently used.
	cc := card(p)
	a.heading(cc, "color_settings", 11)
	newHueBar(cc, func(r, g, b int) {
		a.rEdit.SetValue(float64(r))
		a.gEdit.SetValue(float64(g))
		a.bEdit.SetValue(float64(b))
		a.hexEdit.SetText(fmt.Sprintf("%02X%02X%02X", r, g, b))
		a.scheduleLightingApply()
	})
	colRow := composite(cc, colCard, false)
	a.rawLabel(colRow, "HEX", colMuted, 10).SetMinMaxSize(walk.Size{Width: 36}, walk.Size{Width: 36})
	hex, _ := walk.NewLineEdit(colRow)
	styleDarkLineEdit(hex)
	hex.SetText("96AEE3")
	hex.SetMinMaxSize(walk.Size{Width: 90}, walk.Size{Width: 90})
	a.hexEdit = hex
	a.rawLabel(colRow, "R", colMuted, 10)
	a.rEdit = numberEdit(colRow, 0, 255, 150)
	a.rawLabel(colRow, "G", colMuted, 10)
	a.gEdit = numberEdit(colRow, 0, 255, 174)
	a.rawLabel(colRow, "B", colMuted, 10)
	a.bEdit = numberEdit(colRow, 0, 255, 227)
	a.rawButton(colRow, "HEX→RGB", func() {
		v, err := strconv.ParseUint(strings.TrimPrefix(a.hexEdit.Text(), "#"), 16, 32)
		if err == nil {
			a.rEdit.SetValue(float64((v >> 16) & 0xff))
			a.gEdit.SetValue(float64((v >> 8) & 0xff))
			a.bEdit.SetValue(float64(v & 0xff))
			a.scheduleLightingApply()
		}
	})
	a.label(cc, "color_presets", colMuted, 10)
	presetRow := composite(cc, colCard, false)
	for _, c := range [][3]int{{255, 0, 0}, {0, 255, 0}, {0, 0, 255}, {255, 255, 0},
		{0, 255, 255}, {255, 0, 255}, {255, 255, 255}, {216, 245, 38},
		{255, 128, 0}, {128, 0, 255}, {0, 200, 160}, {150, 174, 227}} {
		rgb := c
		b := a.rawButton(presetRow, "", func() {
			a.rEdit.SetValue(float64(rgb[0]))
			a.gEdit.SetValue(float64(rgb[1]))
			a.bEdit.SetValue(float64(rgb[2]))
			a.hexEdit.SetText(fmt.Sprintf("%02X%02X%02X", rgb[0], rgb[1], rgb[2]))
			a.scheduleLightingApply()
		})
		b.SetFillColor(walk.RGB(byte(rgb[0]), byte(rgb[1]), byte(rgb[2])))
		b.SetMinMaxSize(walk.Size{Width: 44, Height: 28}, walk.Size{Width: 56, Height: 28})
	}
	a.label(cc, "recently_used", colMuted, 10)
	recentRow := composite(cc, colCard, false)
	for _, c := range [][3]int{{150, 174, 227}, {255, 255, 255}, {216, 245, 38}} {
		rgb := c
		b := a.rawButton(recentRow, "", func() {
			a.rEdit.SetValue(float64(rgb[0]))
			a.gEdit.SetValue(float64(rgb[1]))
			a.bEdit.SetValue(float64(rgb[2]))
			a.hexEdit.SetText(fmt.Sprintf("%02X%02X%02X", rgb[0], rgb[1], rgb[2]))
			a.scheduleLightingApply()
		})
		b.SetFillColor(walk.RGB(byte(rgb[0]), byte(rgb[1]), byte(rgb[2])))
		b.SetMinMaxSize(walk.Size{Width: 44, Height: 28}, walk.Size{Width: 56, Height: 28})
	}
	btnRow := composite(p, colPanel, false)
	a.button(btnRow, "read_lighting", a.onReadLighting)
	a.button(btnRow, "restore_light", a.onRestoreLighting)
	// No technical readout on the Lighting page (Bavi asked to remove
	// it completely); lighting state goes to the log file only.
}

func (a *app) setLightZone(zone int) {
	a.lightZone = zone
	if set, ok := a.lightSettings[zone]; ok {
		a.effectMode, a.lightRGB = set.Mode, set.RGB
		a.brightPct, a.speedPct, a.randomColor = set.BrightPct, set.SpeedPct, set.Random
	}
	if len(a.zoneTabs) == 2 {
		styleTab(a.zoneTabs[0], zone == 1)
		styleTab(a.zoneTabs[1], zone == 6)
	}
}

func (a *app) setEffect(mode int) {
	if mode == 19 {
		a.logf("Custom per-key lighting is not implemented yet; no bytes sent.")
		return
	}
	a.effectMode = mode
	a.refreshEffectButtons()
	a.scheduleLightingApply()
}

// currentLightingSettings snapshots the fields the UI is showing.
func (a *app) currentLightingSettings() lightingSettings {
	return lightingSettings{Mode: a.effectMode, RGB: a.lightRGB,
		BrightPct: a.brightPct, SpeedPct: a.speedPct, Random: a.randomColor}
}

func (a *app) storeLightingSettings(zone int, set lightingSettings) {
	if a.lightSettings == nil {
		a.lightSettings = map[int]lightingSettings{}
	}
	a.lightSettings[zone] = set
}

// sideRandomSetting is the Side Light zone's own Random Color Shift
// state: the remembered desired setting when known, else whatever
// the last device record says.
func (a *app) sideRandomSetting(original map[int]lightingRecord) bool {
	if set, ok := a.lightSettings[6]; ok {
		return set.Random
	}
	if original != nil {
		return randomFromRecord(original[6], 6)
	}
	return false
}

// scheduleLightingApply applies lighting directly on change (effect or
// color click, slider release, toggle) — no Apply button, no
// confirmation. Debounced so slider drags send one write.
func (a *app) scheduleLightingApply() {
	a.scheduleLightingApplySettings(a.lightZone, a.currentLightingSettings(), a.syncSide)
}

// scheduleLightingApplySettings debounces per zone with the values
// captured at the moment of the change, so switching between Key
// Backlight and Side Light inside the debounce window neither sends
// the other zone's settings nor drops this zone's edit. If another
// device operation is busy when the timer fires, the same snapshot
// is retried instead of being dropped.
func (a *app) scheduleLightingApplySettings(zone int, set lightingSettings, syncSide bool) {
	a.storeLightingSettings(zone, set)
	if a.conn == nil {
		return
	}
	a.mu.Lock()
	// A normal apply supersedes a queued live-drag write for the
	// SAME zone only; the other zone's pending write is untouched.
	if a.lightLiveQueued && a.lightLiveZone == zone {
		if a.lightLiveTimer != nil {
			a.lightLiveTimer.Stop()
			a.lightLiveTimer = nil
		}
		a.lightLiveQueued = false
		a.lightLiveFinal = false
	}
	if a.lightTimers == nil {
		a.lightTimers = map[int]*time.Timer{}
		a.lightTimerGen = map[int]int{}
	}
	if t := a.lightTimers[zone]; t != nil {
		t.Stop()
	}
	a.lightTimerGen[zone]++
	gen := a.lightTimerGen[zone]
	var fire func()
	fire = func() {
		a.mu.Lock()
		if a.lightTimerGen[zone] != gen {
			a.mu.Unlock()
			return // superseded by a newer edit for this zone
		}
		a.lightTimers[zone] = nil
		a.mu.Unlock()
		if !a.applyLightingSnapshot(false, true, zone, set, syncSide) {
			// Busy with a previous operation: retry this zone's
			// snapshot shortly instead of dropping the edit.
			a.mu.Lock()
			if a.lightTimerGen[zone] == gen && a.lightTimers[zone] == nil {
				a.lightTimers[zone] = time.AfterFunc(250*time.Millisecond, fire)
			}
			a.mu.Unlock()
		}
	}
	a.lightTimers[zone] = time.AfterFunc(450*time.Millisecond, fire)
	a.mu.Unlock()
}

// scheduleLightingApplyLive applies color changes live while Reza
// holds left-click and drags in the Color Settings gradient/hue bar,
// like the site. Writes are coalesced (only the latest color is ever
// pending) and throttled to one start per 100ms; final=true on
// release guarantees the last color is written and verified, even if
// a previous operation was still busy.
func (a *app) scheduleLightingApplyLive(final bool) {
	a.scheduleLightingApplyLiveSettings(final, a.lightZone, a.currentLightingSettings(), a.syncSide)
}

func (a *app) scheduleLightingApplyLiveSettings(final bool, zone int, set lightingSettings, syncSide bool) {
	a.storeLightingSettings(zone, set)
	if a.conn == nil {
		return
	}
	a.mu.Lock()
	if t := a.lightTimers[zone]; t != nil {
		t.Stop()
		a.lightTimers[zone] = nil
		a.lightTimerGen[zone]++
	}
	a.lightLiveQueued = true
	a.lightLiveZone = zone
	a.lightLiveSet = set
	a.lightLiveSync = syncSide
	if final {
		a.lightLiveFinal = true
	}
	if a.lightLiveTimer == nil {
		delay := time.Duration(0)
		if since := time.Since(a.lastLightLive); !a.lastLightLive.IsZero() && since < 100*time.Millisecond {
			delay = 100*time.Millisecond - since
		}
		a.lightLiveTimer = time.AfterFunc(delay, a.fireLightingLive)
	}
	a.mu.Unlock()
}

func (a *app) fireLightingLive() {
	a.mu.Lock()
	a.lightLiveTimer = nil
	if !a.lightLiveQueued {
		a.mu.Unlock()
		return
	}
	if since := time.Since(a.lastLightLive); !a.lastLightLive.IsZero() && since < 100*time.Millisecond {
		a.lightLiveTimer = time.AfterFunc(100*time.Millisecond-since, a.fireLightingLive)
		a.mu.Unlock()
		return
	}
	final := a.lightLiveFinal
	zone, set, syncSide := a.lightLiveZone, a.lightLiveSet, a.lightLiveSync
	a.lightLiveQueued = false
	a.lightLiveFinal = false
	a.lastLightLive = time.Now()
	a.mu.Unlock()
	if !a.applyLightingSnapshot(true, final, zone, set, syncSide) {
		// Busy with a previous operation: requeue the latest color
		// (keeping the final flag) instead of dropping it.
		a.mu.Lock()
		a.lightLiveQueued = true
		a.lightLiveZone, a.lightLiveSet, a.lightLiveSync = zone, set, syncSide
		if final {
			a.lightLiveFinal = true
		}
		if a.lightLiveTimer == nil {
			a.lightLiveTimer = time.AfterFunc(100*time.Millisecond, a.fireLightingLive)
		}
		a.mu.Unlock()
	}
}

func (a *app) scheduleOtherApply(zone int) {
	if a.conn == nil {
		return
	}
	if a.pendingOther == nil {
		a.pendingOther = map[int]bool{}
	}
	a.pendingOther[zone] = true
	if a.otherTimer != nil {
		a.otherTimer.Stop()
	}
	a.otherTimer = time.AfterFunc(450*time.Millisecond, func() {
		a.tryApplyOther()
	})
}

func (a *app) tryApplyOther() {
	a.mu.Lock()
	busy := a.busy
	a.mu.Unlock()
	if busy {
		// Keep the pending zones and retry shortly instead of dropping
		// a direct-apply change made during another device operation.
		a.otherTimer = time.AfterFunc(500*time.Millisecond, func() {
			if a.mw != nil {
				a.mw.Synchronize(a.tryApplyOther)
			}
		})
		return
	}
	a.onApplyOther()
}

func (a *app) refreshEffectButtons() {
	names := effectNamesFA
	if a.lang == 1 {
		names = effectNamesEN
	}
	for i, b := range a.effectBtns {
		if i >= len(names) || i >= len(effectModeOrder) {
			break
		}
		b.SetText(names[i])
		b.SetSelected(effectModeOrder[i] == a.effectMode)
	}
}

// ---------------- Display page ----------------

func (a *app) buildDisplayPanel(host walk.Container) {
	p := a.newPanel(host, "display")
	// Large 428x142 preview with knob, like the original.
	preview, err := walk.NewCustomWidget(p, 0, a.paintDisplayPreview)
	if err == nil {
		a.displayPreview = preview
		preview.SetMinMaxSize(walk.Size{Height: 150}, walk.Size{Height: 150})
		preview.SetBackground(brush(colBG))
		preview.SetInvalidatesOnResize(true)
		preview.SetPaintMode(walk.PaintBuffered)
	}
	btnRow := composite(p, colPanel, false)
	a.button(btnRow, "sync_time", a.onSyncTime)
	applyBtn := a.button(btnRow, "apply", a.onApplyDisplay)
	applyBtn.SetPrimary(true)
	a.displayStatus = a.rawLabel(p, "", colAccent, 11)
	// Presets grid card.
	pc := card(p)
	a.heading(pc, "presets", 11)
	for row := 0; row < 2; row++ {
		r := composite(pc, colCard, false)
		for col := 0; col < 4; col++ {
			names := []string{"Clock", "Battery", "Logo", "Wave", "Stars", "Rainbow", "Matrix", "Pulse"}
			n := names[row*4+col]
			b := a.rawButton(r, n, func() { a.logf("Display preset %s is disabled: vendor preset media is not copied into this app.", n) })
			b.SetEnabled(false)
			b.SetMinMaxSize(walk.Size{Width: 150, Height: 52}, walk.Size{Width: 210, Height: 52})
		}
	}
	// Custom library card: upload tile + converter + file list.
	cuc := card(p)
	a.heading(cuc, "custom", 11)
	upRow := composite(cuc, colCard, false)
	up := a.button(upRow, "upload_file", a.onUploadDisplayFile)
	up.align = walk.TextLeft
	up.icon = "upload"
	up.SetMinMaxSize(walk.Size{Width: 260, Height: 52}, walk.Size{Width: 360, Height: 52})
	a.button(upRow, "convert_png", a.onConvertDisplay)
	lb, _ := walk.NewListBox(cuc)
	styleDarkListBox(lb)
	lb.SetMinMaxSize(walk.Size{Height: 90}, walk.Size{Height: 90})
	a.displayList = lb
	lb.CurrentIndexChanged().Attach(func() {
		if i := lb.CurrentIndex(); i >= 0 && i < len(a.displayFiles) {
			a.selectedImage = a.displayFiles[i]
			a.showDisplayInfo()
			if a.displayPreview != nil {
				a.displayPreview.Invalidate()
			}
		}
	})
	a.displayInfo = a.rawLabel(cuc, "", colText, 11)
	a.desc(p, "display_stub")
	a.refreshDisplayList()
}

func (a *app) paintDisplayPreview(canvas *walk.Canvas, updateBounds walk.Rectangle) error {
	// walk passes only the update region; paint the full preview area.
	bounds := updateBounds
	if a.displayPreview != nil {
		bounds = a.displayPreview.ClientBounds()
	}
	bg := brush(colBG)
	defer bg.Dispose()
	canvas.FillRectangle(bg, bounds)
	w := bounds.Width * 2 / 3
	if w > 640 {
		w = 640
	}
	rect := walk.Rectangle{X: bounds.X + (bounds.Width-w)/2, Y: bounds.Y + 10, Width: w, Height: bounds.Height - 20}
	scr := brush(walk.RGB(0x0a, 0x12, 0x18))
	defer scr.Dispose()
	canvas.FillRoundedRectangle(scr, rect, walk.Size{Width: 10, Height: 10})
	pen, _ := walk.NewCosmeticPen(walk.PenSolid, colAccent)
	if pen != nil {
		defer pen.Dispose()
		canvas.DrawRoundedRectangle(pen, rect, walk.Size{Width: 10, Height: 10})
	}
	font, _ := walk.NewFont("Segoe UI", 11, 0)
	if font != nil {
		defer font.Dispose()
		batt := "--%"
		if a.batteryPct >= 0 {
			batt = fmt.Sprintf("%d%%", a.batteryPct)
		}
		text := fmt.Sprintf("%s   ▰ %s", time.Now().Format("15:04:05"), batt)
		if a.selectedImage != "" {
			text = filepath.Base(a.selectedImage) + "   " + text
		}
		canvas.DrawText(text, font, colAccent, rect, walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
	}
	// Knob at right.
	knob := walk.Rectangle{X: rect.X + rect.Width + 18, Y: rect.Y + 8, Width: 54, Height: 54}
	kb := brush(colPanel2)
	defer kb.Dispose()
	canvas.FillEllipse(kb, knob)
	return nil
}

func (a *app) refreshDisplayList() {
	if a.displayList == nil {
		return
	}
	names := make([]string, len(a.displayFiles))
	for i, f := range a.displayFiles {
		names[i] = filepath.Base(f)
	}
	a.displayList.SetModel(names)
}

func (a *app) showDisplayInfo() {
	f, err := os.Open(a.selectedImage)
	if err != nil {
		a.displayText = err.Error()
		a.notifyState()
		return
	}
	defer f.Close()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		a.displayText = fmt.Sprintf("%s: %v", filepath.Base(a.selectedImage), err)
		a.notifyState()
		return
	}
	a.displayText = fmt.Sprintf("%s — %s %dx%d", filepath.Base(a.selectedImage), format, cfg.Width, cfg.Height)
	a.notifyState()
	if a.kbWidget != nil {
		a.kbWidget.Invalidate()
	}
}

func (a *app) onUploadDisplayFile() {
	dlg := new(walk.FileDialog)
	dlg.Title = a.tr("upload_file")
	dlg.Filter = "GIF/PNG/JPG (*.gif;*.png;*.jpg;*.jpeg)|*.gif;*.png;*.jpg;*.jpeg"
	ok, err := dlg.ShowOpen(a.mw)
	if err != nil || !ok {
		return
	}
	a.displayFiles = append(a.displayFiles, dlg.FilePath)
	a.selectedImage = dlg.FilePath
	a.refreshDisplayList()
	a.showDisplayInfo()
	a.saveLocalState()
	a.logf("Display library: added %s (press Apply to write it to the keyboard display)", dlg.FilePath)
}

func (a *app) onConvertDisplay() {
	if a.selectedImage == "" {
		a.logf("Convert: select a display file first.")
		return
	}
	src := a.selectedImage
	a.runAsync(func() error {
		f, err := os.Open(src)
		if err != nil {
			return err
		}
		defer f.Close()
		img, format, err := image.Decode(f)
		if err != nil {
			return fmt.Errorf("decode %s: %w", format, err)
		}
		out := containFitImage(img, displayDefaultWidth, displayDefaultHeight)
		dst := strings.TrimSuffix(src, filepath.Ext(src)) + "-428x142.png"
		of, err := os.Create(dst)
		if err != nil {
			return err
		}
		defer of.Close()
		if err := png.Encode(of, out); err != nil {
			return err
		}
		a.logf("Converted %s -> %s (428x142 PNG, first frame for GIF)", src, dst)
		a.displayFiles = append(a.displayFiles, dst)
		a.selectedImage = dst
		a.refreshDisplayList()
		a.notifyState()
		return nil
	})
}

// ---------------- display actions ----------------

func (a *app) setDisplayStatus(text string) {
	a.logf("DISPLAY %s", text)
	a.updateDisplayStatusLabel(text)
}

func (a *app) updateDisplayStatusLabel(text string) {
	a.displayText = text
	a.notifyState()
	if a.mw != nil {
		go a.mw.Synchronize(func() {
			if a.displayStatus != nil {
				a.displayStatus.SetText(text)
			}
		})
	}
}

func (a *app) onSyncTime() {
	now := time.Now()
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		tx, err := syncTimePacket(now)
		if err != nil {
			return err
		}
		a.logf("WRITE sync time %s: %s", now.Format("2006-01-02 15:04:05 Mon"), hexBytes(tx))
		rx, err := conn.query(tx, 1200*time.Millisecond)
		if err != nil {
			// The packet was written; some firmware may not ACK this
			// command. Report it as sent-but-unverified rather than
			// pretending the clock definitely changed.
			a.setDisplayStatus(fmt.Sprintf("Sync Time sent %s (no ACK; check keyboard clock)", now.Format("15:04:05")))
			a.logf("Sync Time: no ACK within timeout (%v); packet was sent, verify on the keyboard display", err)
			return nil
		}
		a.logf("Sync Time ACK: %s", hexBytes(rx))
		a.setDisplayStatus(fmt.Sprintf("Sync Time ✓ %s", now.Format("15:04:05")))
		return nil
	})
}

func (a *app) readDisplaySupport(conn *hidConn) {
	tx, err := buildPacket(displaySupportCmd, displaySupportZone, nil)
	if err != nil {
		return
	}
	rx, err := conn.query(tx, 1200*time.Millisecond)
	if err != nil {
		a.logf("Display support read failed (continuing with profile/fallback): %v", err)
		return
	}
	data := responseData(rx)
	if len(data) == 0 {
		a.logf("Display support read returned no data (continuing)")
		return
	}
	a.logf("Display support bits=0x%02x lcd=%v led=%v", data[0],
		data[0]&(1<<displaySupportLCDBit) != 0,
		data[0]&(1<<displaySupportLEDBit) != 0)
}

func (a *app) readDisplayProfileSize(conn *hidConn) (int, int) {
	width, height := displayDefaultWidth, displayDefaultHeight
	tx, err := buildPacket(displayCmdStatusRead, displayProfileZone, nil)
	if err != nil {
		return width, height
	}
	rx, err := conn.query(tx, 1200*time.Millisecond)
	if err != nil {
		a.logf("Display profile length read failed, using %dx%d: %v", width, height, err)
		return width, height
	}
	length, err := parseDisplayFileSize(responseData(rx))
	if err != nil || length <= 0 || length > displayProfileMaxBytes {
		a.logf("Display profile length invalid (%d, err=%v), using %dx%d", length, err, width, height)
		return width, height
	}
	packets, err := normalChunkPackets(displayCmdStatusRead, displayProfileZone, make([]byte, length))
	if err != nil {
		a.logf("Display profile packet build failed, using %dx%d: %v", width, height, err)
		return width, height
	}
	data, err := conn.queryNormalPackets(packets, 1200*time.Millisecond)
	if err != nil {
		a.logf("Display profile read failed, using %dx%d: %v", width, height, err)
		return width, height
	}
	w, h, err := parseDisplayProfileSize(data)
	if err != nil {
		a.logf("Display profile parse failed, using %dx%d: %v", width, height, err)
		return width, height
	}
	a.logf("Display profile size: %dx%d (profile bytes=%d)", w, h, length)
	return w, h
}

func (a *app) readDisplayMetadata(conn *hidConn) (displayMetadata, error) {
	statusTx, err := displayDynamicMetadataStatusPacket()
	if err != nil {
		return displayMetadata{}, err
	}
	rx, err := conn.query(statusTx, 1200*time.Millisecond)
	if err != nil {
		return displayMetadata{}, fmt.Errorf("display metadata status: %w", err)
	}
	fileSize, err := parseDisplayFileSize(responseData(rx))
	if err != nil {
		return displayMetadata{}, err
	}
	dataTx, err := displayMetadataReadPacket()
	if err != nil {
		return displayMetadata{}, err
	}
	rx, err = conn.queryMatch(dataTx, 1200*time.Millisecond, func(tx, rx []byte) bool {
		return len(rx) == payloadSize && validChecksum(rx) && rx[0] == tx[0] &&
			rx[1] == tx[1] && rx[2] == tx[2] && rx[3] == tx[3] && rx[4] == tx[4]
	}, false)
	if err != nil {
		return displayMetadata{}, fmt.Errorf("display metadata header: %w", err)
	}
	md, err := parseDisplayDynamicHeader(responseData(rx))
	if err != nil {
		return displayMetadata{}, err
	}
	// The status response is the authoritative stored file size; the
	// header copy is only present in the first 14 bytes when returned.
	md.FileSize = fileSize
	return md, nil
}

// notifyDisplayProgress drives the site-style "Applying to the
// screen, please wait..." loading dialog in the WebView UI. Phase is
// preparing/uploading/verifying/done/error; percent comes from real
// bulk packets sent/total during the upload.
func (a *app) notifyDisplayProgress(phase string, sent, total, percent int, text string) {
	a.notify(map[string]interface{}{
		"type": "displayProgress", "phase": phase,
		"sent": sent, "total": total, "percent": percent, "text": text,
	})
}

func (a *app) onApplyDisplay() {
	path := a.selectedImage
	if path == "" {
		msg := "Select a GIF/PNG/JPG file first / اول یک فایل انتخاب کن"
		a.setDisplayStatus(msg)
		a.notifyDisplayProgress("error", 0, 0, 0, msg)
		return
	}
	started := a.runAsync(func() error {
		err := func() error {
			a.notifyDisplayProgress("preparing", 0, 0, 0, "")
			conn, err := a.requireConn()
			if err != nil {
				return err
			}
			a.setDisplayStatus(fmt.Sprintf("Preparing %s …", filepath.Base(path)))
			a.readDisplaySupport(conn)
			width, height := a.readDisplayProfileSize(conn)
			if before, err := a.readDisplayMetadata(conn); err != nil {
				a.logf("Display original metadata capture unavailable (continuing): %v", err)
			} else {
				captured := before
				a.originalDisplay = &captured
				a.logf("Display original metadata captured: frames=%d fps=%d %dx%d bitDepth=%d fileSize=%d header=%s",
					before.FrameCount, before.FPS, before.Width, before.Height, before.BitDepth, before.FileSize, hexBytes(before.RawHeader))
			}
			img, err := prepareDisplayImage(path, width, height)
			if err != nil {
				return err
			}
			a.logf("Display prepared: source=%s %dx%d frames=%d bytes=%d exact=%v -> GIF %dx%d fps=%d avgDelay=%dcs bytes=%d reencoded=%v frameStep=%d",
				img.SourceFormat, img.SourceWidth, img.SourceHeight, img.SourceFrames, img.SourceBytes, img.OriginalExact,
				img.Width, img.Height, img.FPS, img.AverageDelay, len(img.GIF), img.Reencoded, img.FrameStep)
			header, err := buildDisplayDynamicHeader(img)
			if err != nil {
				return err
			}
			payload := append(append([]byte(nil), header...), img.GIF...)
			packets, err := displayBulkPackets(displayCmdDataWrite, payload)
			if err != nil {
				return err
			}
			startTx, err := displayDynamicStartPacket(img.FrameCount, 0)
			if err != nil {
				return err
			}
			endTx, err := displayDynamicEndPacket(img.FrameCount)
			if err != nil {
				return err
			}
			a.setDisplayStatus(fmt.Sprintf("Uploading %s (%d bytes, %d packets) …", filepath.Base(path), len(img.GIF), len(packets)))
			rx, err := conn.query(startTx, 1500*time.Millisecond)
			if err != nil {
				return fmt.Errorf("display transfer start not acknowledged: %w", err)
			}
			a.logf("Display transfer start ACK: %s", hexBytes(rx))
			started := true
			defer func() {
				if started {
					if _, err := conn.query(endTx, 1500*time.Millisecond); err != nil {
						a.logf("Display transfer end after error: no ACK (%v)", err)
					} else {
						a.logf("Display transfer end sent after error.")
					}
				}
			}()
			lastLoggedPercent := -10
			err = conn.bulkSend(packets, func(sent, total int) {
				percent := sent * 100 / total
				a.notifyDisplayProgress("uploading", sent, total, percent, "")
				a.updateDisplayStatusLabel(fmt.Sprintf("Uploading %s … %d%% (%d/%d packets)", filepath.Base(path), percent, sent, total))
				if percent >= lastLoggedPercent+10 || sent == total {
					lastLoggedPercent = percent
					a.logf("Display upload progress %d%% (%d/%d packets)", percent, sent, total)
				}
			})
			if err != nil {
				return err
			}
			// The bulk transfer is complete at this point. From here on,
			// only a failure to actually send the end status is a real
			// upload failure: a missing end ACK or a metadata read-back
			// mismatch/timeout happens on Bavi's keyboard even though the
			// GIF is applied and showing, so those are log warnings and
			// the dialog still closes with success.
			var endSent bool
			rx, endSent, err = conn.querySent(endTx, 1500*time.Millisecond)
			if !endSent {
				return fmt.Errorf("display transfer end could not be sent: %w", err)
			}
			started = false
			if err != nil {
				a.logf("WARNING: display transfer end status was sent but its ACK did not arrive (%v); bulk transfer of %d packets completed, treating upload as successful", err, len(packets))
			} else {
				a.logf("Display transfer end ACK: %s", hexBytes(rx))
			}
			a.notifyDisplayProgress("verifying", len(packets), len(packets), 100, "")
			after, err := a.readDisplayMetadata(conn)
			if err != nil {
				// The keyboard may still be busy storing/rendering the
				// new image; one short-delay retry before giving up on
				// verification (which is advisory only, see above).
				a.logf("WARNING: display metadata read-back failed after completed transfer (%v); retrying once", err)
				time.Sleep(700 * time.Millisecond)
				after, err = a.readDisplayMetadata(conn)
			}
			if err != nil {
				a.logf("WARNING: display metadata read-back failed after completed transfer: %v (want frames=%d fps=%d %dx%d bitDepth=24 fileSize=%d header=%s); treating upload as successful",
					err, img.FrameCount, img.FPS, img.Width, img.Height, len(img.GIF), hexBytes(header))
			} else {
				a.logf("Display metadata after upload: frames=%d fps=%d %dx%d bitDepth=%d fileSize=%d header=%s",
					after.FrameCount, after.FPS, after.Width, after.Height, after.BitDepth, after.FileSize, hexBytes(after.RawHeader))
				if mismatches := displayMetadataMismatches(after, img); len(mismatches) > 0 {
					a.logf("WARNING: display metadata mismatch after completed transfer: %s (got header=%s want header=%s); treating upload as successful",
						strings.Join(mismatches, ", "), hexBytes(after.RawHeader), hexBytes(header))
				} else {
					a.logf("Display metadata verified by read-back.")
				}
			}
			a.setDisplayStatus(fmt.Sprintf("Display upload ✓ %s (%dx%d, %d fps, %d bytes)", filepath.Base(path), img.Width, img.Height, img.FPS, len(img.GIF)))
			return nil
		}()
		if err != nil {
			a.notifyDisplayProgress("error", 0, 0, 0, err.Error())
		} else {
			a.notifyDisplayProgress("done", 0, 0, 100, "")
		}
		return err
	})
	if !started {
		msg := "Another device operation is still running / عملیات دیگری در حال انجام است"
		a.notifyDisplayProgress("error", 0, 0, 0, msg)
	}
}

// ---------------- Remap page ----------------

func (a *app) buildRemapPanel(host walk.Container) {
	p := a.newPanel(host, "remap")
	row := composite(p, colPanel, false)
	a.button(row, "reset_layer", func() { a.onResetLayers(false) })
	a.button(row, "reset_all", func() { a.onResetLayers(true) })
	a.button(row, "read_keymap", a.onReadKeymap)
	a.button(row, "restore_key", a.onRestoreKey)
	// Palette card: category segmented tabs + search, key-tile grid.
	pc := card(p)
	catRow := composite(pc, colCard, false)
	a.paletteCat = newSegmented(catRow, paletteCategories, 92)
	a.paletteCat.onChange = func() { a.refreshPalette() }
	search, _ := walk.NewLineEdit(catRow)
	styleDarkLineEdit(search)
	search.SetCueBanner("⌕ " + a.tr("search_key"))
	search.SetMinMaxSize(walk.Size{Width: 150}, walk.Size{Width: 190})
	a.paletteSearch = search
	search.TextChanged().Attach(func() { a.refreshPalette() })
	// Tile pool (Basic has ~103 keys): 12 per row, hidden when unused.
	for rowI := 0; rowI < 10; rowI++ {
		r := composite(pc, colCard, false)
		for colI := 0; colI < 12; colI++ {
			idx := rowI*12 + colI
			b := a.rawButton(r, "", func() {
				a.paletteSel = idx
				a.refreshPaletteSelection()
				if a.conn != nil {
					a.onApplyRemap()
				}
			})
			b.fontSize = 8
			b.SetMinMaxSize(walk.Size{Width: 58, Height: 34}, walk.Size{Width: 72, Height: 34})
			a.paletteTiles = append(a.paletteTiles, b)
		}
	}
	a.remapLabel = a.rawLabel(p, "", colText, 11)
	a.refreshPalette()
}

func (a *app) refreshPaletteSelection() {
	for i, b := range a.paletteTiles {
		b.SetSelected(i == a.paletteSel && i < len(a.paletteItems))
	}
}

func (a *app) refreshPalette() {
	if len(a.paletteTiles) == 0 {
		return
	}
	cat := "Basic"
	if a.paletteCat != nil && a.paletteCat.CurrentIndex() >= 0 {
		cat = paletteCategories[a.paletteCat.CurrentIndex()]
	}
	var items []paletteAction
	if cat == "Basic" {
		items = basicPalette()
	} else if cat == "Macro" {
		for i, m := range a.macros {
			v, _ := macroRemapValue(i, "circle", 1)
			items = append(items, paletteAction{fmt.Sprintf("Macro %d: %s", i, m.Name), v})
		}
		if len(items) == 0 {
			items = append(items, paletteAction{a.tr("macro_empty"), 0})
		}
	} else {
		items = paletteByCategory[cat]
	}
	query := ""
	if a.paletteSearch != nil {
		query = strings.ToLower(a.paletteSearch.Text())
	}
	a.paletteItems = nil
	for _, it := range items {
		if query == "" || strings.Contains(strings.ToLower(it.Name), query) {
			a.paletteItems = append(a.paletteItems, it)
		}
	}
	a.paletteSel = 0
	for i, b := range a.paletteTiles {
		if i < len(a.paletteItems) {
			b.SetText(a.paletteItems[i].Name)
			b.SetVisible(true)
		} else {
			b.SetVisible(false)
		}
	}
	a.refreshPaletteSelection()
}

// ---------------- Advanced page ----------------

func (a *app) buildAdvancedPanel(host walk.Container) {
	p := a.newPanel(host, "advanced")
	cols := composite(p, colPanel, false)
	// Left: Add Advanced Key cards.
	left := card(cols)
	left.SetMinMaxSize(walk.Size{Width: 330}, walk.Size{Width: 380})
	a.heading(left, "add_advanced", 12)
	a.desc(left, "adv_hint")
	kinds := []struct{ id, title, descFA, descEN string }{
		{"SOCD", "SOCD", "وقتی دو کلید با هم فشرده شوند، آخرین کلید اولویت دارد", "When two keys are pressed together, the last one wins"},
		{"END", "Release Trigger (END)", "یک کلید هنگام رها شدن عمل دیگری را انجام می‌دهد", "A single key can send another key when released"},
		{"MT", "Dual Action (MT)", "یک کلید دو کاره: ضربه و نگه‌داشتن متفاوت‌اند", "One key, two functions — hold and click do different things"},
		{"TGL", "Toggle (TGL)", "با یک کلیک روشن و با کلیک بعدی خاموش می‌شود", "Click to turn continuous triggering on or off"},
	}
	for _, k := range kinds {
		kind := k.id
		b := a.rawButton(left, k.title, func() { a.setAdvKind(kind) })
		b.align = walk.TextLeft
		b.icon = "advanced"
		b.fontSize = 11
		b.subtext = k.descFA
		b.SetMinMaxSize(walk.Size{Width: 300, Height: 52}, walk.Size{Width: 350, Height: 52})
		a.advKindBtns[kind] = b
		dFA, dEN := k.descFA, k.descEN
		a.relabel = append(a.relabel, func() {
			if a.lang == 1 {
				b.subtext = dEN
			} else {
				b.subtext = dFA
			}
			b.Invalidate()
		})
	}
	a.setAdvKind("SOCD")
	row := composite(left, colCard, false)
	a.rawLabel(row, "Action:", colMuted, 10)
	combo := newDarkCombo(row)
	var names []string
	for _, act := range basicPalette() {
		names = append(names, act.Name)
	}
	combo.SetModel(names)
	combo.SetCurrentIndex(0)
	a.advAction = combo
	a.rawLabel(row, "Delay ms:", colMuted, 10)
	a.advDelay = numberEdit(row, 0, 2000, 200)
	row2 := composite(left, colCard, false)
	a.rawLabel(row2, "MT click:", colMuted, 10)
	combo2 := newDarkCombo(row2)
	combo2.SetModel(names)
	combo2.SetCurrentIndex(0)
	a.advAction2 = combo2
	a.button(left, "add_advanced", a.onAddAdvanced).SetPrimary(true)
	a.button(left, "read_advanced", a.onReadAdvanced)
	a.button(left, "delete_adv", a.onDeleteAdvanced)
	// Middle: Configured Advanced Keys.
	mid := card(cols)
	mid.SetMinMaxSize(walk.Size{Width: 260}, walk.Size{Width: 330})
	a.heading(mid, "configured_adv", 12)
	a.desc(mid, "configured_hint")
	a.advLabel = a.rawLabel(mid, "0/40", colAccent, 12)
	a.desc(mid, "choose_adv")
	// Right: Key Test.
	right := card(cols)
	right.SetMinMaxSize(walk.Size{Width: 220}, walk.Size{Width: 300})
	a.heading(right, "key_test", 12)
	a.desc(right, "key_test_hint")
	a.rawLabel(right, "⬢", colMuted, 28)
	a.desc(right, "click_key_test")
}

func (a *app) setAdvKind(kind string) {
	a.advKind = kind
	for id, b := range a.advKindBtns {
		b.SetSelected(id == kind)
	}
}

// ---------------- Macros page ----------------

func (a *app) buildMacrosPanel(host walk.Container) {
	p := a.newPanel(host, "macros")
	row := composite(p, colPanel, false)
	a.button(row, "reset_layer", func() { a.onResetLayers(false) })
	a.button(row, "reset_all", func() { a.onResetLayers(true) })
	mc := card(p)
	a.heading(mc, "macro_list", 12)
	lb, _ := walk.NewListBox(mc)
	styleDarkListBox(lb)
	lb.SetMinMaxSize(walk.Size{Height: 110}, walk.Size{Height: 110})
	a.macroList = lb
	a.macroLabel = a.rawLabel(mc, a.tr("macro_empty"), colMuted, 11)
	addBtn := a.button(mc, "add_macro", a.onAddMacroLocal)
	addBtn.SetPrimary(true)
	ec := card(p)
	a.label(ec, "macro_name", colMuted, 10)
	name, _ := walk.NewLineEdit(ec)
	styleDarkLineEdit(name)
	name.SetText("Macro 1")
	a.macroNameEdit = name
	a.label(ec, "macro_seq", colMuted, 10)
	seq, _ := walk.NewLineEdit(ec)
	styleDarkLineEdit(seq)
	seq.SetText("Ctrl+C")
	a.macroSeqEdit = seq
	btnRow := composite(ec, colCard, false)
	a.button(btnRow, "write_macros", a.onWriteMacros)
	a.button(btnRow, "assign_macro", a.onAssignMacro)
	a.refreshMacroList()
}

func (a *app) refreshMacroList() {
	if a.macroList == nil {
		return
	}
	var names []string
	for i, m := range a.macros {
		names = append(names, fmt.Sprintf("%d: %s (%d events)", i, m.Name, len(m.Events)))
	}
	if len(names) == 0 {
		names = []string{a.tr("macro_empty")}
	}
	a.macroList.SetModel(names)
	a.macroList.SetCurrentIndex(0)
}

func (a *app) onAddMacroLocal() {
	events, err := parseMacroSequence(a.macroSeq, 10)
	if err != nil {
		a.logf("ERROR macro: %v", err)
		a.notify(map[string]interface{}{"type": "error", "text": err.Error()})
		return
	}
	name := strings.TrimSpace(a.macroName)
	if name == "" {
		name = fmt.Sprintf("Macro %d", len(a.macros)+1)
	}
	a.macros = append(a.macros, macroDef{Name: name, Events: events})
	a.refreshMacroList()
	a.saveLocalState()
	a.notifyState()
	a.logf("Macro added locally: %s (%d events). Write it to the keyboard next.", name, len(events))
}

// ---------------- Profiles page ----------------

func (a *app) buildProfilesPanel(host walk.Container) {
	p := a.newPanel(host, "profiles")
	cols := composite(p, colPanel, false)
	// Left: Local Profiles card.
	lc := card(cols)
	lc.SetMinMaxSize(walk.Size{Width: 560}, walk.Size{Width: 680})
	headRow := composite(lc, colCard, false)
	a.heading(headRow, "local_profiles", 12)
	a.button(headRow, "import_profile", a.onImportProfile)
	a.rawLabel(lc, a.tr("onboard_profiles")+"  ◆ 3/3", colMuted, 10)
	for i := 0; i < 3; i++ {
		slot := i
		lbl := a.rawButton(lc, "", func() {
			a.profileSel = slot
			a.refreshProfileRows()
			if a.conn != nil && slot != a.activeProfile {
				a.onSwitchProfile()
			}
		})
		lbl.align = walk.TextLeft
		lbl.icon = "profiles"
		lbl.rightText = "☁   ⬆   ✎"
		lbl.fontSize = 11
		lbl.SetMinMaxSize(walk.Size{Width: 520, Height: 40}, walk.Size{Width: 640, Height: 40})
		a.profileRows = append(a.profileRows, lbl)
	}
	nameRow := composite(lc, colCard, false)
	ne, _ := walk.NewLineEdit(nameRow)
	styleDarkLineEdit(ne)
	ne.SetCueBanner("Profile name")
	a.profileNameEd = ne
	a.button(nameRow, "rename_profile", a.onRenameProfile)
	btnRow := composite(lc, colCard, false)
	a.button(btnRow, "export_profile", a.onSaveBackup)
	a.button(btnRow, "read_all", a.onReadAll)
	// Right: Cloud profiles card (empty offline).
	cc := card(cols)
	cc.SetMinMaxSize(walk.Size{Width: 240}, walk.Size{Width: 320})
	a.heading(cc, "cloud_profiles", 12)
	a.rawLabel(cc, "⬢", colMuted, 28)
	a.desc(cc, "no_cloud")
	a.profilesLabel = a.rawLabel(p, "", colText, 11)
	a.refreshProfileRows()
}

func (a *app) refreshProfileRows() {
	for i, lbl := range a.profileRows {
		text := fmt.Sprintf("%s %d", a.tr("profile"), i+1)
		lbl.badge = ""
		if i == a.activeProfile {
			lbl.badge = a.tr("applying")
		}
		lbl.SetSelected(i == a.activeProfile)
		lbl.SetText(text)
	}
}

func (a *app) onImportProfile() {
	dlg := new(walk.FileDialog)
	dlg.Title = a.tr("import_profile")
	dlg.Filter = "JSON (*.json)|*.json"
	ok, err := dlg.ShowOpen(a.mw)
	if err != nil || !ok {
		return
	}
	data, err := os.ReadFile(dlg.FilePath)
	if err != nil {
		a.logf("ERROR import: %v", err)
		return
	}
	var v map[string]interface{}
	if err := json.Unmarshal(data, &v); err != nil {
		a.logf("ERROR import: invalid JSON: %v", err)
		return
	}
	a.backup = v
	a.logf("Profile/backup imported locally from %s (not written to keyboard automatically).", dlg.FilePath)
	a.profilesLabel.SetText(dlg.FilePath)
}

// ---------------- Other settings page ----------------

func (a *app) buildOtherPanel(host walk.Container) {
	p := a.newPanel(host, "other")
	a.heading(p, "basic_settings", 12)
	// Mac Mode / Win Key Lock toggle cards side by side.
	togRow := composite(p, colPanel, false)
	macCard := card(togRow)
	a.macCheck = newDarkCheck(macCard)
	a.macCheck.SetMinMaxSize(walk.Size{Width: 320, Height: 34}, walk.Size{Width: 430, Height: 34})
	a.desc(macCard, "mac_desc")
	winCard := card(togRow)
	a.winLockCheck = newDarkCheck(winCard)
	a.winLockCheck.SetMinMaxSize(walk.Size{Width: 320, Height: 34}, walk.Size{Width: 430, Height: 34})
	a.desc(winCard, "win_desc")
	setTog := func() {
		a.macCheck.SetText(a.tr("mac_mode"))
		a.winLockCheck.SetText(a.tr("win_lock"))
	}
	setTog()
	a.relabel = append(a.relabel, setTog)
	a.macCheck.onChange = func() { a.setOS(a.macCheck.Checked()); a.scheduleOtherApply(17) }
	a.winLockCheck.onChange = func() { a.scheduleOtherApply(21) }
	// Debounce card: segmented modes + yellow slider + - value + box.
	dc := card(p)
	a.heading(dc, "debounce", 11)
	a.desc(dc, "debounce_desc")
	a.debounceMode = newSegmented(dc, []string{"Normal", "Leading Edge", "Trailing Edge", "Auto Debounce"}, 130)
	a.debounceMode.onChange = func() { a.scheduleOtherApply(29) }
	dRow := composite(dc, colCard, false)
	a.rawLabel(dRow, "1ms", colMuted, 9)
	a.debounceSlider = newDarkSlider(dRow, 1, 50, 10)
	a.rawLabel(dRow, "50ms", colMuted, 9)
	a.rawButton(dRow, "−", func() {
		a.debounceSlider.SetValue(a.debounceSlider.Value() - 1)
		a.debounceLabel.SetText(fmt.Sprintf("%d ms", a.debounceSlider.Value()))
		a.scheduleOtherApply(30)
	}).SetMinMaxSize(walk.Size{Width: 36, Height: 28}, walk.Size{Width: 36, Height: 28})
	a.debounceLabel = a.rawLabel(dRow, "10 ms", colText, 11)
	a.debounceLabel.SetMinMaxSize(walk.Size{Width: 56}, walk.Size{Width: 56})
	a.rawButton(dRow, "+", func() {
		a.debounceSlider.SetValue(a.debounceSlider.Value() + 1)
		a.debounceLabel.SetText(fmt.Sprintf("%d ms", a.debounceSlider.Value()))
		a.scheduleOtherApply(30)
	}).SetMinMaxSize(walk.Size{Width: 36, Height: 28}, walk.Size{Width: 36, Height: 28})
	a.debounceSlider.onChange = func() {
		a.debounceLabel.SetText(fmt.Sprintf("%d ms", a.debounceSlider.Value()))
		a.scheduleOtherApply(30)
	}
	// Sleep Timer card: full segmented row.
	sc := card(p)
	a.heading(sc, "sleep_timer", 11)
	a.desc(sc, "sleep_desc")
	sleepLabels := []string{"30s", "1min", "2min", "5min", "10min", "15min", "30min", "1h", "2h", "Never sleep"}
	a.sleepCombo = newSegmented(sc, sleepLabels, 74)
	a.sleepCombo.SetCurrentIndex(1)
	a.sleepCombo.onChange = func() { a.scheduleOtherApply(19) }
	// Polling Rate card: full segmented row.
	pc := card(p)
	a.heading(pc, "polling", 11)
	a.desc(pc, "polling_desc")
	var rates []string
	for _, r := range pollingRates {
		if r >= 1000 {
			rates = append(rates, fmt.Sprintf("%dK", r/1000))
		} else {
			rates = append(rates, strconv.Itoa(r))
		}
	}
	a.pollingCombo = newSegmented(pc, rates, 96)
	a.pollingCombo.SetCurrentIndex(3)
	a.pollingCombo.onChange = func() { a.scheduleOtherApply(23) }
	btnRow := composite(p, colPanel, false)
	a.button(btnRow, "read_other", a.onReadOther)
	a.button(btnRow, "restore_other", a.onRestoreOther)
	a.otherLabel = a.rawLabel(p, "", colText, 11)
	// Device Overview + firmware + factory reset cards.
	a.heading(p, "device_overview", 12)
	oc := card(p)
	a.rawLabel(oc, "GravaStar Mercury K98 PRO", colText, 11)
	a.rawLabel(oc, "⌨ Wired   ▰ 100%", colMuted, 10)
	fc := card(p)
	a.firmwareLabel = a.rawLabel(fc, a.tr("firmware")+": —", colText, 11)
	a.desc(fc, "firmware_latest")
	fwBtn := a.button(fc, "update_fw", func() { a.logf("Firmware update: not implemented (offline, unverified).") })
	fwBtn.SetEnabled(false)
	frc := card(p)
	a.heading(frc, "factory_reset", 11)
	a.desc(frc, "factory_desc")
	frBtn := a.button(frc, "factory_reset", func() {})
	frBtn.SetEnabled(false)
	frBtn.SetDanger(true)
	a.label(frc, "factory_warn", colDanger, 9)
}

func (a *app) buildSettingsPanel(host walk.Container) {
	p := a.newPanel(host, "settings")
	a.label(p, "hint_wired", colMuted, 11)
	row := composite(p, colPanel, false)
	a.button(row, "device_info", func() { a.onRead([]string{"info"}) })
	a.button(row, "battery", func() { a.onRead([]string{"power"}) })
	a.button(row, "read_all", a.onReadAll)
	a.button(row, "save_backup", a.onSaveBackup)
	a.infoLabel = a.rawLabel(p, "", colText, 11)
}

func (a *app) buildLogPanel(host walk.Container) {
	p := a.newPanel(host, "log")
	a.label(p, "copy_log_hint", colMuted, 11)
	te, _ := walk.NewTextEdit(p)
	te.SetReadOnly(true)
	te.SetBackground(brush(colBG))
	te.SetTextColor(colText)
	if f, err := walk.NewFont("Consolas", 9, 0); err == nil {
		te.SetFont(f)
	}
	te.SetMinMaxSize(walk.Size{Height: 220}, walk.Size{Height: 320})
	a.logEdit = te
	a.button(p, "save_log", a.onSaveLog)
}

// ---------------- local state (macros + display library) ----------------

// cloudProfileEntry is one profile file listed in the Cloud profiles
// card. The cloud provider is Bavi's own Google Drive: entries either
// link to a Drive file or point at a file exported for Drive upload
// (ideally inside the local Google Drive sync folder).
type cloudProfileEntry struct {
	Name       string `json:"name"`
	Detail     string `json:"detail"`
	URL        string `json:"url,omitempty"`
	Path       string `json:"path,omitempty"`
	UploadedAt string `json:"uploadedAt,omitempty"`
	Data       string `json:"data,omitempty"`
}

const driveBackupURL = "https://drive.google.com/file/d/1UPVtqNdT3JRu3RexIBPP1gkZJfpTkHDx/view"
const driveHomeURL = "https://drive.google.com/drive/my-drive"

// defaultCloudProfiles seeds the card with Bavi's existing uploaded
// profiles: "reza" from his site photo (2026-12-18 09:10:17) and his
// profile backup already uploaded to his Google Drive.
func defaultCloudProfiles() []cloudProfileEntry {
	return []cloudProfileEntry{
		{
			Name:       "reza",
			Detail:     "Google Drive",
			UploadedAt: "2026-12-18 09:10:17",
		},
		{
			Name:   "GravaStar-K98-Pro-Profile-Backup.json",
			Detail: "Google Drive",
			URL:    driveBackupURL,
		},
	}
}

func cloudEntryKey(e cloudProfileEntry) string {
	return e.Name + "|" + e.UploadedAt + "|" + e.URL + "|" + e.Path
}

// cloudProfileList returns the entries to show: the user's uploaded
// profiles plus the seeded ones (unless deleted). Inline profile
// data is stripped so state events stay small.
func (a *app) cloudProfileList() []cloudProfileEntry {
	deleted := map[string]bool{}
	for _, k := range a.deletedCloud {
		deleted[k] = true
	}
	out := []cloudProfileEntry{}
	seen := map[string]bool{}
	for _, e := range a.cloudProfiles {
		k := cloudEntryKey(e)
		if deleted[k] || seen[k] {
			continue
		}
		seen[k] = true
		e.Data = ""
		out = append(out, e)
	}
	for _, e := range defaultCloudProfiles() {
		k := cloudEntryKey(e)
		if deleted[k] || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, e)
	}
	return out
}

// cloudEntryAt returns the full entry (with data) at a list index.
func (a *app) cloudEntryAt(index int) (cloudProfileEntry, bool) {
	list := a.cloudProfileList()
	if index < 0 || index >= len(list) {
		return cloudProfileEntry{}, false
	}
	want := cloudEntryKey(list[index])
	for _, e := range a.cloudProfiles {
		if cloudEntryKey(e) == want {
			return e, true
		}
	}
	return list[index], true
}

type localState struct {
	Macros           []macroDef          `json:"macros"`
	DisplayFiles     []string            `json:"displayFiles"`
	CloudProfiles    []cloudProfileEntry `json:"cloudProfiles,omitempty"`
	DeletedCloud     []string            `json:"deletedCloud,omitempty"`
	ProfileNames     [3]string           `json:"profileNames,omitempty"`
	WindowW          int                 `json:"windowW,omitempty"`
	WindowH          int                 `json:"windowH,omitempty"`
	MacrosCleared    bool                `json:"macrosCleared,omitempty"`
	SidebarCollapsed bool                `json:"sidebarCollapsed,omitempty"`
	CustomCombos     []customCombo       `json:"customCombos,omitempty"`
	ConnPref         string              `json:"connPref,omitempty"`
}

func localStatePath() string {
	exe, err := os.Executable()
	if err != nil {
		return "gravastar-local.json"
	}
	return filepath.Join(filepath.Dir(exe), "gravastar-local.json")
}

func (a *app) loadLocalState() {
	data, err := os.ReadFile(localStatePath())
	if err != nil {
		return
	}
	var s localState
	if json.Unmarshal(data, &s) == nil {
		// One-time cleanup Bavi asked for: drop the three preset/test
		// macro entries so the Macro List starts empty like the site.
		// Macros recorded after this are kept (flag persists).
		if s.MacrosCleared {
			a.macros = s.Macros
		} else {
			a.macros = nil
			defer a.saveLocalState()
		}
		a.displayFiles = s.DisplayFiles
		a.cloudProfiles = s.CloudProfiles
		a.deletedCloud = s.DeletedCloud
		a.profileNames = s.ProfileNames
		a.windowW, a.windowH = s.WindowW, s.WindowH
		a.sidebarCollapsed = s.SidebarCollapsed
		a.customCombos = s.CustomCombos
		if s.ConnPref == "wired" || s.ConnPref == "2.4G" {
			a.connPref = s.ConnPref
		}
	}
}

func (a *app) saveLocalState() {
	data, _ := json.MarshalIndent(localState{Macros: a.macros, DisplayFiles: a.displayFiles, CloudProfiles: a.cloudProfiles, DeletedCloud: a.deletedCloud, ProfileNames: a.profileNames, WindowW: a.windowW, WindowH: a.windowH, MacrosCleared: true, SidebarCollapsed: a.sidebarCollapsed, CustomCombos: a.customCombos, ConnPref: a.connPref}, "", "  ")
	if err := os.WriteFile(localStatePath(), data, 0644); err != nil {
		a.logf("WARNING: could not save local state: %v", err)
	}
}

// ---------------- device actions (all off UI thread via runAsync) ----------------

// transportOf maps a candidate device to its selector name.
func transportOf(d *hidDevice) string { return transportForPID(d.PID) }

// onConnect connects with USB priority: cable first, dongle fallback.
func (a *app) onConnect() {
	a.userDisconnected = false
	a.connectPreferred("wired")
}

// onSelectTransport is the top-bar USB / 2.4G selector. Manual choice
// connects that transport first (the other is only a fallback if the
// chosen one is absent or does not answer). Plugging the USB cable in
// afterwards still auto-switches to USB (see monitorTransports).
func (a *app) onSelectTransport(pref string) {
	if pref != "wired" && pref != "2.4G" {
		return
	}
	a.userDisconnected = false
	a.connPref = pref
	a.pendingAutoUSB = false
	a.saveLocalState()
	a.notifyState()
	if a.conn != nil && a.transport == pref {
		a.logf("Transport selector: already connected via %s.", pref)
		return
	}
	a.logf("Transport selector: switching to %s.", pref)
	a.connectPreferred(pref)
}

// connectPreferred finds the configurator interface for pref first,
// then the other transport as fallback, retrying enumeration a few
// times because a receiver/keyboard that just woke up can appear
// late. A candidate only counts as connected after a real
// info/power read, so the top bar mode + battery always reflect a
// live device. The previous connection stays open until the new one
// answers, so a failed switch never drops a working link.
func (a *app) connectPreferred(pref string) bool {
	return a.runAsync(func() error {
		var lastErr error
		for attempt := 1; attempt <= 3; attempt++ {
			devices, err := enumerateHID(func(m string) { a.logf("%s", m) })
			if err != nil {
				lastErr = err
			} else {
				a.availWired, a.availDongle = false, false
				var first, rest []*hidDevice
				for _, d := range devices {
					if d.Score <= 0 {
						continue
					}
					if transportOf(d) == "wired" {
						a.availWired = true
					} else {
						a.availDongle = true
					}
					if transportOf(d) == pref {
						first = append(first, d)
					} else {
						rest = append(rest, d)
					}
				}
				candidates := append(first, rest...)
				if len(candidates) == 0 {
					lastErr = fmt.Errorf("no GravaStar configurator interface found; connect by USB cable or 2.4G receiver (Bluetooth is typing-only)")
				}
				for _, cand := range candidates {
					if a.conn != nil && a.conn.dev != nil && a.conn.dev.Path == cand.Path {
						a.connPref = a.transport
						a.logf("Already connected via %s.", a.transport)
						a.setStatus("connected")
						a.updateTopBar()
						a.notifyState()
						return nil
					}
					conn, err := openDevice(cand, func(m string) { a.logf("%s", m) })
					if err != nil {
						lastErr = err
						a.logf("Connect candidate %s failed to open: %v", cand.Product, err)
						continue
					}
					oldConn, oldTransport, oldBattery := a.conn, a.transport, a.batteryPct
					a.conn = conn
					a.transport = transportOf(cand)
					a.batteryPct = -1
					_ = a.readGroups([]string{"info", "power", "profile"})
					if a.batteryPct >= 0 || a.firmwareVer != "" {
						if oldConn != nil {
							oldConn.close()
						}
						a.connPref = a.transport
						a.saveLocalState()
						a.refreshKeymaps(conn)
						a.logf("Connected via %s (attempt %d).", a.transport, attempt)
						a.setStatus("connected")
						a.updateTopBar()
						a.notifyState()
						return nil
					}
					lastErr = fmt.Errorf("%s interface opened but the keyboard did not answer (asleep or out of range?)", a.transport)
					a.logf("Connect candidate via %s did not answer; trying next candidate.", a.transport)
					conn.close()
					a.conn, a.transport, a.batteryPct = oldConn, oldTransport, oldBattery
				}
			}
			if attempt < 3 {
				a.logf("Connect attempt %d failed (%v); retrying...", attempt, lastErr)
				time.Sleep(700 * time.Millisecond)
			}
		}
		if a.conn == nil {
			a.setStatus("not_connected")
		}
		a.notifyState()
		return lastErr
	})
}

// monitorTransports polls which configurator interfaces are present
// (quiet enumeration, vendor VID only) so that:
//   - plugging the USB cable in auto-switches to USB, even from a
//     manual 2.4G selection (only on the plug-in edge, so choosing
//     2.4G while USB is already plugged in is respected);
//   - unplugging USB while connected wired falls back to the dongle;
//   - a keyboard appearing while disconnected auto-connects,
//     USB first.
//
// A manual disconnect is respected until the selector is used again.
func (a *app) monitorTransports() {
	a.mu.Lock()
	if a.monitorStarted {
		a.mu.Unlock()
		return
	}
	a.monitorStarted = true
	a.mu.Unlock()
	for {
		time.Sleep(2 * time.Second)
		devices, err := enumerateHIDQuiet()
		if err != nil {
			continue
		}
		availW, availD := false, false
		for _, d := range devices {
			if d.Score <= 0 {
				continue
			}
			if transportOf(d) == "wired" {
				availW = true
			} else {
				availD = true
			}
		}
		changed := availW != a.availWired || availD != a.availDongle
		a.availWired, a.availDongle = availW, availD
		if availW && !a.prevAvailUSB {
			// USB cable just appeared.
			a.pendingAutoUSB = true
			a.logf("USB keyboard appeared; auto-switching to USB.")
		}
		a.prevAvailUSB = availW
		if availW {
			a.wiredMiss = 0
		} else if a.conn != nil && a.transport == "wired" {
			a.wiredMiss++
		}
		if changed {
			a.notifyState()
		}
		if a.userDisconnected || a.busy {
			continue
		}
		switch {
		case a.pendingAutoUSB && availW && a.transport != "wired":
			if a.connectPreferred("wired") {
				a.pendingAutoUSB = false
			}
		case a.conn != nil && a.transport == "wired" && !availW && a.wiredMiss >= 2 && availD:
			a.logf("USB unplugged; falling back to 2.4G dongle.")
			a.wiredMiss = 0
			a.connectPreferred("2.4G")
		case a.conn == nil && (availW || availD):
			pref := "2.4G"
			if availW {
				pref = "wired"
			}
			a.connectPreferred(pref)
		}
		if a.transport == "wired" {
			a.pendingAutoUSB = false
		}
	}
}

func (a *app) onDisconnect() {
	a.userDisconnected = true
	a.pendingAutoUSB = false
	a.mu.Lock()
	if a.lightLiveTimer != nil {
		a.lightLiveTimer.Stop()
		a.lightLiveTimer = nil
	}
	a.lightLiveQueued = false
	a.lightLiveFinal = false
	a.lightLiveSession = false
	for zone, t := range a.lightTimers {
		if t != nil {
			t.Stop()
		}
		a.lightTimers[zone] = nil
		a.lightTimerGen[zone]++
	}
	a.mu.Unlock()
	if a.conn != nil {
		a.conn.close()
		a.conn = nil
	}
	a.batteryPct = -1
	a.transport = ""
	a.setStatus("not_connected")
	a.updateTopBar()
	a.logf("Disconnected.")
}

// sendWrite sends a write packet; ACK format is undocumented, so a
// matching response is logged if it arrives within 800ms, and callers
// verify by read-back either way. Never blocks longer than the timeout.
func (a *app) sendWrite(conn *hidConn, tx []byte, what string) {
	a.logf("WRITE %s: %s", what, hexBytes(tx))
	rx, err := conn.query(tx, 800*time.Millisecond)
	if err != nil {
		a.logf("WRITE %s: no ACK within timeout (%v); verifying by read-back", what, err)
	} else {
		a.logf("WRITE %s ACK: %s", what, hexBytes(rx))
	}
}

// sendWriteQuiet is sendWrite for intermediate live-drag writes: no
// per-write log lines and a shorter ACK wait so a missing ACK cannot
// stall the drag; the final write on release is logged and verified
// by read-back as usual.
func (a *app) sendWriteQuiet(conn *hidConn, tx []byte) {
	_, _ = conn.queryQuiet(tx, 300*time.Millisecond)
}

func (a *app) readGroups(groups []string) error {
	conn, err := a.requireConn()
	if err != nil {
		return err
	}
	var lines []string
	for _, q := range readQueries {
		match := false
		for _, g := range groups {
			if q.Name == g {
				match = true
			}
		}
		if !match {
			continue
		}
		data, decoded, err := conn.readQuery(q)
		if err != nil {
			a.logf("READ %s/%s failed: %v", q.Name, q.What, err)
			lines = append(lines, fmt.Sprintf("%s: %v", q.What, err))
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: %s", q.What, decoded))
		if q.Cmd == 0x87 && len(data) >= 1 {
			a.batteryPct = int(data[0])
		}
		if q.Cmd == 0x82 && q.Zone == 2 && len(data) >= 2 {
			a.firmwareVer = decodeFirmwareVersion(data)
		}
		if q.Cmd == 0x90 && len(data) >= 1 {
			a.activeProfile = int(data[0])
		}
	}
	a.infoText = strings.Join(lines, "\n")
	a.updateTopBar()
	a.refreshProfileRows()
	a.notifyState()
	return nil
}

func (a *app) onRead(groups []string) {
	a.runAsync(func() error { return a.readGroups(groups) })
}

func (a *app) onReadAll() {
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		reads := []map[string]interface{}{}
		for _, q := range readQueries {
			data, decoded, err := conn.readQuery(q)
			entry := map[string]interface{}{
				"name": q.Name, "what": q.What, "cmd": q.Cmd, "zone": q.Zone,
				"decoded": decoded, "dataHex": hexBytes(data),
			}
			if err != nil {
				entry["error"] = err.Error()
			}
			reads = append(reads, entry)
			if q.Cmd == 0x87 && len(data) >= 1 {
				a.batteryPct = int(data[0])
			}
			if q.Cmd == 0x90 && len(data) >= 1 {
				a.activeProfile = int(data[0])
			}
		}
		a.backup = map[string]interface{}{
			"kind": "gravastar-native-device-backup", "version": 2,
			"exportedAt": time.Now().UTC().Format(time.RFC3339),
			"device":     conn.dev.summary(), "reads": reads,
			"macros": a.macros,
		}
		a.logf("Backup assembled in memory. Save it from Profiles/Settings.")
		a.updateTopBar()
		return nil
	})
}

func (a *app) saveFile(title, filter, defaultName string, content []byte) {
	dlg := new(walk.FileDialog)
	dlg.Title = title
	dlg.Filter = filter
	dlg.FilePath = defaultName
	ok, err := dlg.ShowSave(a.mw)
	if err != nil || !ok {
		return
	}
	if err := os.WriteFile(dlg.FilePath, content, 0644); err != nil {
		a.logf("ERROR saving %s: %v", dlg.FilePath, err)
		return
	}
	a.logf("Saved %s", dlg.FilePath)
}

func (a *app) onSaveBackup() {
	if a.backup == nil {
		a.logf("No backup yet; press Read All first.")
		return
	}
	b, _ := json.MarshalIndent(a.backup, "", "  ")
	a.saveFile(a.tr("save_backup"), "JSON (*.json)|*.json", "gravastar-k98pro-backup.json", b)
}

func (a *app) onSaveLog() {
	a.mu.Lock()
	text := strings.Join(a.logLines, "\r\n")
	a.mu.Unlock()
	a.saveFile(a.tr("save_log"), "Text (*.txt)|*.txt", "gravastar-native-log.txt", []byte(text))
}

// ---------------- lighting ----------------

func (a *app) readLightingZones(conn *hidConn) (map[int]lightingRecord, error) {
	out := map[int]lightingRecord{}
	for _, zone := range []int{1, 6} {
		q := readQuery{Name: "lighting", Cmd: 0x84, Zone: byte(zone), What: fmt.Sprintf("lighting zone %d", zone)}
		data, _, err := conn.readQuery(q)
		if err != nil {
			return nil, err
		}
		rec, err := decodeLighting(data, zone)
		if err != nil {
			return nil, err
		}
		out[zone] = rec
	}
	return out, nil
}

// lightZonesState exposes the last device read for BOTH zones so
// the UI can keep Key Backlight and Side Light settings separate
// instead of one shared mode/colour/brightness overwriting the
// other zone when switching tabs.
func (a *app) lightZonesState() map[string]interface{} {
	out := map[string]interface{}{}
	for zone, rec := range a.lightByZone {
		maxB := 20
		if zone == 6 {
			maxB = 4
		}
		out[fmt.Sprintf("%d", zone)] = map[string]interface{}{
			"mode": rec.Mode, "mix": rec.Mix,
			"r": rec.RGB[0], "g": rec.RGB[1], "b": rec.RGB[2],
			"brightPct": rec.Brightness * 100 / maxB,
			"speedPct":  rec.Speed * 100 / 4,
			"random":    randomFromRecord(rec, zone),
		}
	}
	return out
}

func (a *app) showLighting(zones map[int]lightingRecord) {
	if a.lightByZone == nil {
		a.lightByZone = map[int]lightingRecord{}
	}
	for zone, rec := range zones {
		a.lightByZone[zone] = rec
		// Refresh the remembered per-zone settings from the device,
		// unless that zone has a newer edit pending/in flight — a
		// stale read must not revert its brightness/speed/Random.
		pending := a.lightTimers[zone] != nil || a.lightApplying == zone ||
			(a.lightLiveQueued && a.lightLiveZone == zone)
		if !pending {
			maxB := 20
			if zone == 6 {
				maxB = 4
			}
			rgb := rec.RGB
			if rec.Mix >= 6 {
				if prev, ok := a.lightSettings[zone]; ok {
					rgb = prev.RGB // palette record may normalize RGB
				}
			}
			a.storeLightingSettings(zone, lightingSettings{
				Mode: rec.Mode, RGB: rgb,
				BrightPct: rec.Brightness * 100 / maxB,
				SpeedPct:  rec.Speed * 100 / 4,
				Random:    randomFromRecord(rec, zone),
			})
		}
	}
	names := lightingModeNamesFA
	if a.lang == 1 {
		names = lightingModeNamesEN
	}
	var lines []string
	for _, zone := range []int{1, 6} {
		rec := zones[zone]
		name := fmt.Sprintf("mode %d", rec.Mode)
		if n, ok := names[rec.Mode]; ok {
			name = n
		}
		lines = append(lines, fmt.Sprintf("zone %d: %s (%d) mix=%d RGB=%v brightness=%d speed=%d",
			zone, name, rec.Mode, rec.Mix, rec.RGB, rec.Brightness, rec.Speed))
	}
	a.logf("Lighting state: %s", strings.Join(lines, " | "))
	if set, ok := a.lightSettings[a.lightZone]; ok {
		// Mirror the visible tab's own settings (device read, or the
		// pending edit protected above) into the shared fields.
		a.effectMode = set.Mode
		a.lightRGB = set.RGB
		a.randomColor = set.Random
		a.brightPct = set.BrightPct
		a.speedPct = set.SpeedPct
	}
	a.notifyState()
}

func (a *app) onReadLighting() {
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		zones, err := a.readLightingZones(conn)
		if err != nil {
			return err
		}
		a.showLighting(zones)
		return nil
	})
}

func (a *app) writeLightingZone(conn *hidConn, zone int, rec lightingRecord) error {
	return a.writeLightingZoneMode(conn, zone, rec, false)
}

func (a *app) writeLightingZoneMode(conn *hidConn, zone int, rec lightingRecord, quiet bool) error {
	data, err := encodeLighting(rec, zone)
	if err != nil {
		if len(rec.Raw) == 7 {
			data = rec.Raw
		} else {
			return err
		}
	}
	tx, err := buildPacket(0x04, byte(zone), data)
	if err != nil {
		return err
	}
	if quiet {
		a.sendWriteQuiet(conn, tx)
	} else {
		a.sendWrite(conn, tx, fmt.Sprintf("lighting zone %d", zone))
	}
	return nil
}

func (a *app) onApplyLighting() { a.applyLightingMode(false, true) }

func (a *app) applyLightingMode(live, final bool) bool {
	return a.applyLightingSnapshot(live, final, a.lightZone, a.currentLightingSettings(), a.syncSide)
}

// applyLightingSnapshot writes one zone's captured lighting settings.
// Normal applies (live=false) and the final write of a color drag
// (live && final) capture the pre-change restore point (unless a drag
// session already captured it before the first intermediate write) and
// verify by read-back. Intermediate drag writes (live && !final) only
// write, so the color tracks the pointer; the final write verifies
// the result. Returns false only when another operation is busy and
// nothing ran (callers retry the same snapshot).
func (a *app) applyLightingSnapshot(live, final bool, zone int, set lightingSettings, syncSide bool) bool {
	// Side Light Sync: greyed-out effects must not apply. If the
	// current main effect has no side equivalent, fall back to the
	// closest allowed effect before anything is written.
	if syncSide && zone == 1 && !syncFxAllowed(set.Mode) {
		set.Mode = mainModeForSync(set.Mode)
	}
	a.storeLightingSettings(zone, set)
	if syncSide && zone == 1 {
		// Mirror synced fields into the remembered Side settings;
		// its Random toggle is preserved.
		side := a.lightSettings[6]
		side.Mode = sideModeForMain(set.Mode)
		side.RGB, side.BrightPct, side.SpeedPct = set.RGB, set.BrightPct, set.SpeedPct
		a.storeLightingSettings(6, side)
	}
	rec := set.record(zone)
	if err := validateLighting(rec, zone, false); err != nil {
		a.logf("ERROR: %v", err)
		return true
	}
	intermediate := live && !final
	return a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		a.mu.Lock()
		session := a.lightLiveSession
		a.lightApplying = zone
		a.mu.Unlock()
		defer func() {
			a.mu.Lock()
			a.lightApplying = 0
			a.mu.Unlock()
		}()
		if !intermediate {
			// This apply ends any drag session, whatever happens.
			defer func() {
				a.mu.Lock()
				a.lightLiveSession = false
				a.mu.Unlock()
			}()
		}
		var original map[int]lightingRecord
		if !session {
			// First write of a drag (or a normal apply): capture the
			// pre-change restore point before touching the keyboard.
			original, err = a.readLightingZones(conn)
			if err != nil {
				return fmt.Errorf("fresh lighting read failed, not writing: %w", err)
			}
			a.originalLight = original
			a.logf("Original lighting captured: zone1=%s zone6=%s",
				hexBytes(original[1].Raw), hexBytes(original[6].Raw))
			if intermediate {
				a.mu.Lock()
				a.lightLiveSession = true
				a.mu.Unlock()
				a.logf("Live color drag: applying as you drag.")
			}
		}
		if err := a.writeLightingZoneMode(conn, zone, rec, intermediate); err != nil {
			return err
		}
		var sideRec lightingRecord
		if syncSide && zone == 1 {
			// Effect/colour/brightness/speed sync to the side light;
			// Random Color Shift remains the side zone's own toggle.
			sideRec = syncedSideRecord(rec, set.BrightPct, a.sideRandomSetting(original))
			if err := a.writeLightingZoneMode(conn, 6, sideRec, intermediate); err != nil {
				return err
			}
		}
		if intermediate {
			return nil
		}
		after, err := a.readLightingZones(conn)
		if err != nil {
			return err
		}
		a.showLighting(after)
		if !sameLightingVerified(after[zone], rec) {
			return fmt.Errorf("lighting read-back mismatch zone %d: got %+v want %+v (use Restore)", zone, after[zone], rec)
		}
		if syncSide && zone == 1 && !sameLightingVerified(after[6], sideRec) {
			return fmt.Errorf("lighting read-back mismatch zone 6 (sync): got %+v want %+v (use Restore)", after[6], sideRec)
		}
		a.logf("Lighting write verified by read-back (zone %d, brightness %d%%, speed %d%%, random %v).",
			zone, set.BrightPct, set.SpeedPct, set.Random)
		return nil
	})
}

func (a *app) onRestoreLighting() {
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		if a.originalLight == nil {
			return fmt.Errorf("no captured original lighting in this session")
		}
		for _, zone := range []int{1, 6} {
			if err := a.writeLightingZone(conn, zone, a.originalLight[zone]); err != nil {
				return err
			}
		}
		after, err := a.readLightingZones(conn)
		if err != nil {
			return err
		}
		a.showLighting(after)
		a.logf("Original lighting restored.")
		return nil
	})
}

// ---------------- remap ----------------

func keymapCacheKey(layer int, osMac bool) string {
	osIdx := 0
	if osMac {
		osIdx = 1
	}
	return fmt.Sprintf("%d_%d", osIdx, layer)
}

func (a *app) storeKeymap(layer int, osMac bool, vals map[int]uint32) {
	if a.keymaps == nil {
		a.keymaps = map[string]map[int]uint32{}
	}
	cp := make(map[int]uint32, len(vals))
	for id, v := range vals {
		cp[id] = v
	}
	a.keymaps[keymapCacheKey(layer, osMac)] = cp
}

// refreshKeymaps reads every layer (Default/Fn/Fn1) for both Win and
// Mac from the device so switching layer tabs renders the real
// assigned legends. Failures only log; the UI falls back to the
// site-default legends from Bavi's photos.
func (a *app) refreshKeymaps(conn *hidConn) {
	var ids []int
	for _, k := range layoutKeys {
		ids = append(ids, k.ID)
	}
	for _, osMac := range []bool{false, true} {
		for layer := 0; layer <= 2; layer++ {
			vals, err := a.readKeyValues(conn, layer, osMac, ids)
			if err != nil {
				a.logf("Keymap read layer %d mac=%v failed: %v (site-default legends shown)", layer, osMac, err)
				continue
			}
			a.storeKeymap(layer, osMac, vals)
			a.logf("Keymap layer %d mac=%v read: %d keys", layer, osMac, len(vals))
		}
	}
	a.notifyState()
}

func (a *app) readKeyValues(conn *hidConn, layer int, osMac bool, ids []int) (map[int]uint32, error) {
	zone, err := layerSystemZone(layer, osMac)
	if err != nil {
		return nil, err
	}
	out := map[int]uint32{}
	for i := 0; i < len(ids); i += 9 {
		end := i + 9
		if end > len(ids) {
			end = len(ids)
		}
		q := readQuery{Name: "keymap", Cmd: 0x83, Zone: zone,
			Data: keyIDData(ids[i:end]), What: fmt.Sprintf("keymap layer %d mac=%v", layer, osMac)}
		data, _, err := conn.readQuery(q)
		if err != nil {
			return nil, err
		}
		for id, v := range parseRemapRecords(data) {
			out[id] = v
		}
	}
	return out, nil
}

func (a *app) onReadKeymap() {
	layer, osMac := a.layer, a.osMac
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
		var lines []string
		for _, k := range layoutKeys {
			lines = append(lines, fmt.Sprintf("%s(id%d)=0x%08x", k.Label, k.ID, vals[k.ID]))
		}
		a.storeKeymap(layer, osMac, vals)
		a.logf("Keymap layer %d mac=%v: %s", layer, osMac, strings.Join(lines, " "))
		a.remapText = fmt.Sprintf("layer %d: %d keys read (see Log)", layer, len(vals))
		a.notifyState()
		return nil
	})
}

func (a *app) writeKeyValue(conn *hidConn, layer int, osMac bool, keyID int, value uint32) error {
	packets, err := remapPacketsSystem(layer, osMac, [][2]interface{}{{keyID, value}})
	if err != nil {
		return err
	}
	for _, tx := range packets {
		a.sendWrite(conn, tx, fmt.Sprintf("remap layer %d mac=%v key %d = 0x%08x", layer, osMac, keyID, value))
	}
	return nil
}

func (a *app) applyKeyValue(layer int, osMac bool, keyID int, value uint32, what string) {
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		before, err := a.readKeyValues(conn, layer, osMac, []int{keyID})
		if err != nil {
			return fmt.Errorf("fresh key read failed, not writing: %w", err)
		}
		a.originalKey = &keyBackup{Layer: layer, OSMac: osMac, KeyID: keyID, Value: before[keyID]}
		a.logf("Original key captured: layer %d mac=%v id %d = 0x%08x", layer, osMac, keyID, before[keyID])
		if err := a.writeKeyValue(conn, layer, osMac, keyID, value); err != nil {
			return err
		}
		after, err := a.readKeyValues(conn, layer, osMac, []int{keyID})
		if err != nil {
			return err
		}
		if after[keyID] != value {
			return fmt.Errorf("remap read-back mismatch: got 0x%08x want 0x%08x (use Restore Previous Key)", after[keyID], value)
		}
		if a.keymaps == nil {
			a.keymaps = map[string]map[int]uint32{}
		}
		ck := keymapCacheKey(layer, osMac)
		if a.keymaps[ck] == nil {
			a.keymaps[ck] = map[int]uint32{}
		}
		a.keymaps[ck][keyID] = after[keyID]
		a.logf("%s verified by read-back.", what)
		a.remapText = fmt.Sprintf("%s: key %d = 0x%08x ✓", what, keyID, value)
		a.notifyState()
		return nil
	})
}

func (a *app) onApplyRemap() {
	idx := a.paletteSel
	if idx < 0 || idx >= len(a.paletteItems) {
		a.logf("Select an action from the palette first.")
		return
	}
	act := a.paletteItems[idx]
	a.logf("Remap: key %s (id %d) layer %d -> %s (0x%08x)",
		layoutByID[a.selectedKeyID].Label, a.selectedKeyID, a.layer, act.Name, act.Value)
	a.applyKeyValue(a.layer, a.osMac, a.selectedKeyID, act.Value, "Remap")
}

func (a *app) onRestoreKey() {
	if a.originalKey == nil {
		a.logf("No captured original key in this session.")
		return
	}
	b := *a.originalKey
	a.applyKeyValue(b.Layer, b.OSMac, b.KeyID, b.Value, "Restore key")
}

func (a *app) onResetLayers(all bool) {
	layers := []int{a.layer}
	if all {
		layers = []int{0, 1, 2}
	}
	osMac := a.osMac
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		var ids []int
		for _, k := range layoutKeys {
			ids = append(ids, k.ID)
		}
		for _, layer := range layers {
			before, err := a.readKeyValues(conn, layer, osMac, ids)
			if err != nil {
				return fmt.Errorf("capture layer %d before reset: %w", layer, err)
			}
			a.logf("Layer %d mac=%v captured before key reset: %d values", layer, osMac, len(before))
			tx, err := keyResetPacket(layer, osMac)
			if err != nil {
				return err
			}
			a.sendWrite(conn, tx, fmt.Sprintf("key reset layer %d mac=%v", layer, osMac))
			after, err := a.readKeyValues(conn, layer, osMac, ids)
			if err != nil {
				return fmt.Errorf("read back layer %d after reset: %w", layer, err)
			}
			matches := 0
			for _, k := range layoutKeys {
				if after[k.ID] == k.Usage {
					matches++
				}
			}
			a.storeKeymap(layer, osMac, after)
			a.logf("Layer %d mac=%v key reset read-back: %d/%d keys match the default layout values", layer, osMac, matches, len(layoutKeys))
		}
		a.notifyState()
		return nil
	})
}

// ---------------- advanced ----------------

func (a *app) onAddAdvanced() {
	actIdx := a.advActionIdx
	palette := basicPalette()
	if actIdx < 0 || actIdx >= len(palette) {
		actIdx = 0
	}
	action := palette[actIdx].Value
	action2 := action
	if idx2 := a.advAction2Idx; idx2 >= 0 && idx2 < len(palette) {
		action2 = palette[idx2].Value
	}
	kind, layer, osMac, keyID := a.advKind, a.layer, a.osMac, a.selectedKeyID
	if a.advKeyID > 0 {
		keyID = a.advKeyID
	}
	keyID2 := a.advKeyID2
	if keyID2 <= 0 {
		keyID2 = keyID + 1
		if _, ok := layoutByID[keyID2]; !ok {
			keyID2 = keyID - 1
		}
	}
	delay := a.advDelayMs
	mode := a.advMode
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		tx, err := advancedPacketSystem(layer, osMac, kind, keyID, keyID2, action, action2, delay, mode)
		if err != nil {
			return err
		}
		a.sendWrite(conn, tx, fmt.Sprintf("advanced %s layer %d mac=%v key %d key2 %d mode %d", kind, layer, osMac, keyID, keyID2, mode))
		return a.readAdvanced(conn, layer, osMac)
	})
}

func (a *app) readAdvanced(conn *hidConn, layer int, osMac bool) error {
	zone, err := layerSystemZone(layer, osMac)
	if err != nil {
		return err
	}
	q := readQuery{Name: "advanced", Cmd: 0x92, Zone: zone, What: "advanced positions"}
	data, decoded, err := conn.readQuery(q)
	if err != nil {
		return err
	}
	a.logf("Advanced positions layer %d mac=%v: %s data=%s", layer, osMac, decoded, hexBytes(data))
	a.advText = fmt.Sprintf("layer %d positions data: %s", layer, hexBytes(data))
	a.notifyState()
	return nil
}

func (a *app) onReadAdvanced() {
	layer, osMac := a.layer, a.osMac
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		return a.readAdvanced(conn, layer, osMac)
	})
}

func (a *app) onDeleteAdvanced() {
	layer, osMac, keyID := a.layer, a.osMac, a.selectedKeyID
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		tx, err := advancedPacketSystem(layer, osMac, "DELETE", keyID, 0, 0, 0, 0, 0)
		if err != nil {
			return err
		}
		a.sendWrite(conn, tx, fmt.Sprintf("advanced delete layer %d mac=%v key %d", layer, osMac, keyID))
		return a.readAdvanced(conn, layer, osMac)
	})
}

// ---------------- macros ----------------

func (a *app) onWriteMacros() {
	if len(a.macros) == 0 {
		a.logf("No macros to write; add one first.")
		return
	}
	macros := append([]macroDef(nil), a.macros...)
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		packets, err := macroPackets(macros)
		if err != nil {
			return err
		}
		for i, tx := range packets {
			// Official flow expects an exact echoed-report ACK; retry 5x.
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
					a.logf("Macro chunk %d/%d attempt %d: no exact echo ACK", i+1, len(packets), attempt+1)
					time.Sleep(20 * time.Millisecond)
				}
			}
			if !sent {
				return fmt.Errorf("macro chunk %d/%d not acknowledged (exact echo missing)", i+1, len(packets))
			}
			a.logf("Macro chunk %d/%d acknowledged.", i+1, len(packets))
		}
		a.logf("Macro library written (%d macros).", len(macros))
		return nil
	})
}

func (a *app) onAssignMacro() {
	idx := a.macroSel
	if idx < 0 || idx >= len(a.macros) {
		a.logf("Select a macro first.")
		return
	}
	value, err := macroRemapValue(idx, "circle", 1)
	if err != nil {
		a.logf("ERROR: %v", err)
		return
	}
	a.applyKeyValue(a.layer, a.osMac, a.selectedKeyID, value, "Assign macro")
}

// ---------------- profiles ----------------

func (a *app) onSwitchProfile() {
	slot := a.profileSel
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		tx, err := profileSelectPacket(slot)
		if err != nil {
			return err
		}
		a.sendWrite(conn, tx, fmt.Sprintf("select profile %d", slot+1))
		q := readQuery{Name: "profile", Cmd: 0x90, Zone: 0, Data: []byte{0}, What: "active profile"}
		data, _, err := conn.readQuery(q)
		if err != nil {
			return err
		}
		if len(data) >= 1 {
			a.activeProfile = int(data[0])
		}
		a.updateTopBar()
		a.refreshProfileRows()
		if a.activeProfile != slot {
			return fmt.Errorf("profile read-back mismatch: active=%d want=%d", a.activeProfile+1, slot+1)
		}
		a.logf("Profile %d active, verified by read-back.", slot+1)
		return nil
	})
}

func (a *app) onRenameProfile() {
	slot := a.profileSel
	name := strings.TrimSpace(a.profileName)
	if name == "" {
		a.logf("Enter a profile name first.")
		return
	}
	if slot >= 0 && slot < 3 {
		a.profileNames[slot] = name
		a.saveLocalState()
		a.notifyState()
	}
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		tx, err := profileNamePacket(slot, name)
		if err != nil {
			return err
		}
		a.sendWrite(conn, tx, fmt.Sprintf("rename profile %d", slot+1))
		q := readQuery{Name: "profile", Cmd: 0x9a, Zone: byte(slot), What: "profile name"}
		data, _, err := conn.readQuery(q)
		if err != nil {
			return err
		}
		got := decodeProfileName(data)
		a.logf("Profile %d name read-back: %q", slot+1, got)
		if got != name {
			return fmt.Errorf("profile name read-back mismatch: got %q want %q", got, name)
		}
		return nil
	})
}

// ---------------- other settings ----------------

var otherZones = []struct {
	zone int
	what string
}{
	{17, "OS mode"}, {21, "Win lock"}, {19, "sleep seconds"},
	{23, "polling code"}, {29, "debounce mode"}, {30, "debounce time"},
}

func otherSettingLength(zone int) int {
	if zone == 19 || zone == 30 {
		return 2
	}
	return 1
}

func (a *app) readOther(conn *hidConn, updateUI bool) (map[int][]byte, error) {
	out := map[int][]byte{}
	var lines []string
	for _, z := range otherZones {
		data, decoded, err := conn.readQuery(settingReadQuery(z.zone, z.what))
		if err != nil {
			lines = append(lines, fmt.Sprintf("%s: %v", z.what, err))
			continue
		}
		out[z.zone] = data
		lines = append(lines, fmt.Sprintf("%s: %s", z.what, decoded))
	}
	a.otherText = strings.Join(lines, "\n")
	if updateUI {
		a.applyOtherToUI(out)
	}
	a.notifyState()
	return out, nil
}

// applyOtherToUI reflects device values in the controls without firing
// their onChange handlers, so a later direct-apply toggle does not
// overwrite unrelated settings with stale UI defaults.
func (a *app) applyOtherToUI(values map[int][]byte) {
	if data := values[17]; len(data) >= 1 {
		a.setOS(data[0] != 0)
	}
	if data := values[21]; len(data) >= 1 {
		a.winLock = data[0] != 0
	}
	if data := values[19]; len(data) >= 2 {
		seconds := int(data[0])<<8 | int(data[1])
		if idx := sleepDisplayIndexForSeconds(seconds); idx >= 0 {
			a.sleepIdx = idx
		} else {
			a.logf("Sleep seconds %d does not match a UI option; leaving selector unchanged", seconds)
		}
	}
	if data := values[23]; len(data) >= 1 {
		if idx := pollingDisplayIndexForCode(int(data[0])); idx >= 0 {
			a.pollingIdx = idx
		} else {
			a.logf("Polling code %d does not match a UI option; leaving selector unchanged", data[0])
		}
	}
	if data := values[29]; len(data) >= 1 {
		a.debounceModeI = int(data[0])
	}
	if data := values[30]; len(data) >= 2 {
		us := int(data[0])<<8 | int(data[1])
		ms := us / 1000
		if ms < 1 {
			ms = 1
		}
		if ms > 50 {
			ms = 50
		}
		a.debounceMs = ms
	}
	a.notifyState()
}

func (a *app) onReadOther() {
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		_, err = a.readOther(conn, true)
		return err
	})
}

func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}

func (a *app) onApplyOther() {
	pending := a.pendingOther
	a.pendingOther = map[int]bool{}
	if len(pending) == 0 {
		return
	}
	type write struct {
		zone int
		data []byte
		what string
	}
	var writes []write
	add := func(zone int, data []byte, what string) {
		if pending[zone] {
			writes = append(writes, write{zone, data, what})
		}
	}
	add(17, []byte{boolByte(a.macMode)}, "OS mode")
	add(21, []byte{boolByte(a.winLock)}, "Win lock")
	if pending[19] {
		seconds, err := sleepSecondsForDisplayIndex(a.sleepIdx)
		if err != nil {
			a.logf("ERROR: %v", err)
			return
		}
		add(19, u16be(seconds), "sleep seconds")
	}
	if pending[23] {
		code, err := pollingCodeForDisplayIndex(a.pollingIdx)
		if err != nil {
			a.logf("ERROR: %v", err)
			return
		}
		add(23, []byte{byte(code)}, "polling code")
	}
	add(29, []byte{byte(a.debounceModeI)}, "debounce mode")
	add(30, u16be(a.debounceMs*1000), "debounce time (us)")
	if len(writes) == 0 {
		return
	}
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		original, err := a.readOther(conn, false)
		if err != nil {
			return err
		}
		a.originalOther = original
		a.logf("Original other-settings captured for restore (writing only changed zones).")
		for _, w := range writes {
			tx, err := settingPacket(w.zone, w.data)
			if err != nil {
				return err
			}
			a.sendWrite(conn, tx, w.what)
		}
		after, err := a.readOther(conn, true)
		if err != nil {
			return err
		}
		for _, w := range writes {
			got := after[w.zone]
			if len(got) < len(w.data) {
				a.logf("WARNING: %s read-back short: %s", w.what, hexBytes(got))
				continue
			}
			match := true
			for i, b := range w.data {
				if got[i] != b {
					match = false
				}
			}
			a.logf("%s read-back %s match=%v", w.what, hexBytes(got), match)
			if !match {
				return fmt.Errorf("%s read-back mismatch: got %s want %s (use Restore Previous Settings)", w.what, hexBytes(got), hexBytes(w.data))
			}
		}
		return nil
	})
}

func (a *app) onRestoreOther() {
	a.runAsync(func() error {
		conn, err := a.requireConn()
		if err != nil {
			return err
		}
		if a.originalOther == nil {
			return fmt.Errorf("no captured original settings in this session")
		}
		for _, z := range otherZones {
			data := a.originalOther[z.zone]
			n := otherSettingLength(z.zone)
			if len(data) < n {
				continue
			}
			tx, err := settingPacket(z.zone, data[:n])
			if err != nil {
				return err
			}
			a.sendWrite(conn, tx, fmt.Sprintf("restore setting zone %d", z.zone))
		}
		_, err = a.readOther(conn, true)
		return err
	})
}
