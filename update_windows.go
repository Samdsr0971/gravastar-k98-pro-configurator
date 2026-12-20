//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// checkForUpdates runs in the background at startup (and on demand):
// when internet is available it reads the public GravaStar K98 Pro
// page plus a bounded set of its public JS/CSS assets (no login, no
// account data), extracts the latest firmware version if the page
// publishes one, and updates Other Settings. Offline or on any error
// it silently keeps the previous state. It never flashes firmware.
// WinHTTP (built into Windows) is used instead of net/http so the
// EXE does not grow by several megabytes for one small check.
func (a *app) checkForUpdates() {
	html, ok := winhttpGet(officialK98ProURL, 512<<10)
	if !ok {
		// Also try the sub-app shell the driver loads.
		html, ok = winhttpGet(officialK98ProURL+"-app/", 512<<10)
	}
	if !ok {
		a.logf("Firmware check: official page unreachable (offline?); skipping silently.")
		return
	}
	latest := findFirmwareVersion(html)
	if latest == "" {
		for _, asset := range findAssetURLs(html, officialK98ProURL) {
			text, ok := winhttpGet(asset, 2<<20)
			if !ok {
				continue
			}
			if v := findFirmwareVersion(text); v != "" {
				latest = v
				break
			}
		}
	}
	a.updateChecked = true
	if latest != "" {
		a.latestFirmware = latest
		a.updateAvailable = a.firmwareVer != "" && compareVersions(latest, a.firmwareVer) > 0
		a.logf("Firmware check: latest published V%s, keyboard V%s, update available=%v",
			latest, a.firmwareVer, a.updateAvailable)
	} else {
		a.logf("Firmware check: official page reachable but no published firmware version found; Update button opens the official page.")
	}
	a.notifyState()
}

var winhttp = syscall.NewLazyDLL("winhttp.dll")

// winhttpGet fetches an https URL with WinHTTP, following the
// default redirect policy, and returns at most limit bytes of body.
func winhttpGet(url string, limit int) (string, bool) {
	b, ok := winhttpGetBytes(url, limit)
	return string(b), ok
}

func winhttpGetBytes(url string, limit int) ([]byte, bool) {
	rest, found := strings.CutPrefix(url, "https://")
	if !found {
		return nil, false
	}
	host, path := rest, "/"
	if i := strings.Index(rest, "/"); i >= 0 {
		host, path = rest[:i], rest[i:]
	}
	utf16 := func(s string) *uint16 {
		p, _ := syscall.UTF16PtrFromString(s)
		return p
	}
	open := winhttp.NewProc("WinHttpOpen")
	connect := winhttp.NewProc("WinHttpConnect")
	openReq := winhttp.NewProc("WinHttpOpenRequest")
	sendReq := winhttp.NewProc("WinHttpSendRequest")
	recvResp := winhttp.NewProc("WinHttpReceiveResponse")
	queryHeaders := winhttp.NewProc("WinHttpQueryHeaders")
	readData := winhttp.NewProc("WinHttpReadData")
	closeHandleProc := winhttp.NewProc("WinHttpCloseHandle")
	setTimeouts := winhttp.NewProc("WinHttpSetTimeouts")

	// WINHTTP_ACCESS_TYPE_DEFAULT_PROXY = 0
	session, _, _ := open.Call(
		uintptr(unsafe.Pointer(utf16("GravaStar-K98-Pro-Native (firmware check)"))),
		0, 0, 0, 0)
	if session == 0 {
		return nil, false
	}
	defer closeHandleProc.Call(session)
	setTimeouts.Call(session, 4000, 4000, 4000, 8000)

	conn, _, _ := connect.Call(session, uintptr(unsafe.Pointer(utf16(host))), 443, 0)
	if conn == 0 {
		return nil, false
	}
	defer closeHandleProc.Call(conn)

	const winhttpFlagSecure = 0x00800000
	req, _, _ := openReq.Call(conn,
		uintptr(unsafe.Pointer(utf16("GET"))),
		uintptr(unsafe.Pointer(utf16(path))),
		0, 0, 0, winhttpFlagSecure)
	if req == 0 {
		return nil, false
	}
	defer closeHandleProc.Call(req)

	if r, _, _ := sendReq.Call(req, 0, 0, 0, 0, 0, 0); r == 0 {
		return nil, false
	}
	if r, _, _ := recvResp.Call(req, 0); r == 0 {
		return nil, false
	}
	// WINHTTP_QUERY_STATUS_CODE | WINHTTP_QUERY_FLAG_NUMBER
	var status uint32
	statusLen := uint32(4)
	if r, _, _ := queryHeaders.Call(req, 19|0x20000000, 0,
		uintptr(unsafe.Pointer(&status)),
		uintptr(unsafe.Pointer(&statusLen)), 0); r == 0 || status != 200 {
		return nil, false
	}
	var body []byte
	buf := make([]byte, 32<<10)
	for len(body) < limit {
		var read uint32
		r, _, _ := readData.Call(req,
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			uintptr(unsafe.Pointer(&read)))
		if r == 0 {
			return nil, false
		}
		if read == 0 {
			break
		}
		body = append(body, buf[:read]...)
	}
	if len(body) > limit {
		body = body[:limit]
	}
	return body, true
}

// downloadAndLaunchUpdate (v1.2): downloads the official firmware
// updater file published on the official page, validates/extracts
// the zip into ~/Downloads/firmware-update and launches the official
// updater exe. The official updater needs the USB cable, so on the
// dongle it stops after download with status "needs USB cable".
func (a *app) downloadAndLaunchUpdate() {
	if a.updateBusy {
		return
	}
	a.updateBusy, a.updateStatus = true, "downloading"
	a.notifyState()
	defer func() { a.updateBusy = false; a.notifyState() }()
	fail := func(err error) {
		a.updateStatus = "error " + err.Error()
		a.logf("Firmware download failed: %v", err)
	}
	html, ok := winhttpGet(officialK98ProURL, 512<<10)
	if !ok {
		html, ok = winhttpGet(officialK98ProURL+"-app/", 512<<10)
	}
	if !ok {
		fail(fmt.Errorf("official page unreachable (offline?)"))
		return
	}
	url := parseFirmwareURL(html)
	if url == "" {
		for _, asset := range findAssetURLs(html, officialK98ProURL) {
			if text, ok := winhttpGet(asset, 2<<20); ok {
				if url = parseFirmwareURL(text); url != "" {
					break
				}
			}
		}
	}
	if url == "" {
		// No direct file published: fall back to the official page.
		_ = openExternal(officialK98ProURL)
		fail(fmt.Errorf("no direct official update file published; official page opened"))
		return
	}
	a.logf("Firmware download: %s", url)
	data, ok := winhttpGetBytes(url, 200<<20)
	if !ok || len(data) == 0 {
		fail(fmt.Errorf("download failed"))
		return
	}
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, "Downloads", "firmware-update")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(err)
		return
	}
	exePath := ""
	if validFirmwareZip(data) {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			fail(err)
			return
		}
		for _, f := range zr.File {
			name := filepath.Clean(f.Name)
			if strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
				continue // zip-slip guard
			}
			dst := filepath.Join(dir, name)
			if f.FileInfo().IsDir() {
				_ = os.MkdirAll(dst, 0o755)
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			_ = os.MkdirAll(filepath.Dir(dst), 0o755)
			out, err := os.Create(dst)
			if err == nil {
				_, _ = io.Copy(out, rc)
				out.Close()
				if strings.HasSuffix(strings.ToLower(name), ".exe") && exePath == "" {
					exePath = dst
				}
			}
			rc.Close()
		}
	} else if strings.HasSuffix(strings.ToLower(url), ".exe") {
		exePath = filepath.Join(dir, "firmware-updater.exe")
		if err := os.WriteFile(exePath, data, 0o755); err != nil {
			fail(err)
			return
		}
	} else {
		fail(fmt.Errorf("downloaded file is neither zip nor exe"))
		return
	}
	if a.transport != "wired" {
		a.updateStatus = "needs USB cable"
		a.logf("Firmware file ready in %s; official updater needs USB cable (transport=%q).", dir, a.transport)
		return
	}
	if exePath == "" {
		_ = openExternal(dir)
		fail(fmt.Errorf("no updater exe inside the official file; folder opened"))
		return
	}
	if err := openExternal(exePath); err != nil {
		fail(err)
		return
	}
	a.updateStatus = "official updater launched"
	a.logf("Official firmware updater launched: %s", exePath)
}
