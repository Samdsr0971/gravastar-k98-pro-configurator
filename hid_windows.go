//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	setupapi = syscall.NewLazyDLL("setupapi.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	hiddll   = syscall.NewLazyDLL("hid.dll")

	procSetupDiGetClassDevs             = setupapi.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces     = setupapi.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceInterfaceDetail = setupapi.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList    = setupapi.NewProc("SetupDiDestroyDeviceInfoList")

	procCreateFileW         = kernel32.NewProc("CreateFileW")
	procReadFile            = kernel32.NewProc("ReadFile")
	procWriteFile           = kernel32.NewProc("WriteFile")
	procCloseHandle         = kernel32.NewProc("CloseHandle")
	procCreateEventW        = kernel32.NewProc("CreateEventW")
	procWaitForSingleObject = kernel32.NewProc("WaitForSingleObject")
	procCancelIoEx          = kernel32.NewProc("CancelIoEx")
	procGetOverlappedResult = kernel32.NewProc("GetOverlappedResult")

	procHidDGetAttributes      = hiddll.NewProc("HidD_GetAttributes")
	procHidDGetPreparsedData   = hiddll.NewProc("HidD_GetPreparsedData")
	procHidPGetCaps            = hiddll.NewProc("HidP_GetCaps")
	procHidDFreePreparsedData  = hiddll.NewProc("HidD_FreePreparsedData")
	procHidDGetProductString   = hiddll.NewProc("HidD_GetProductString")
	procHidDSetNumInputBuffers = hiddll.NewProc("HidD_SetNumInputBuffers")
)

const (
	genericReadWrite     = 0xC0000000
	fileShareReadWrite   = 0x00000003
	openExisting         = 3
	fileFlagOverlapped   = 0x40000000
	digcfPresent         = 0x00000002
	digcfDeviceInterface = 0x00000010
	waitObject0          = 0x00000000
	waitTimeout          = 0x00000102
	errorIoPending       = 997
	invalidHandle        = ^uintptr(0)
)

// GUID_DEVINTERFACE_HID {4d1e55b2-f16f-11cf-88cb-001111000030}
var hidGUID = [16]byte{0xb2, 0x55, 0x1e, 0x4d, 0x6f, 0xf1, 0xcf, 0x11,
	0x88, 0xcb, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30}

type hidDevice struct {
	Path      string
	Product   string
	VID, PID  int
	UsagePage int
	Usage     int
	InLen     int
	OutLen    int
	FeatLen   int
	Score     int
	handle    syscall.Handle
}

func (d *hidDevice) summary() string {
	h := sha256.Sum256([]byte(d.Path))
	return fmt.Sprintf("%s [%04x:%04x] usagePage=0x%04x usage=0x%02x inLen=%d outLen=%d featLen=%d score=%d pathHash=%s",
		d.Product, d.VID, d.PID, d.UsagePage, d.Usage, d.InLen, d.OutLen, d.FeatLen, d.Score,
		hex.EncodeToString(h[:4]))
}

type overlapped struct {
	Internal     uintptr
	InternalHigh uintptr
	Offset       uint32
	OffsetHigh   uint32
	HEvent       uintptr
}

func createEvent() (uintptr, error) {
	h, _, err := procCreateEventW.Call(0, 1, 0, 0) // manual reset, initially nonsignaled
	if h == 0 {
		return 0, err
	}
	return h, nil
}

func openPath(path string, access uint32) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, _, callErr := procCreateFileW.Call(
		uintptr(unsafe.Pointer(p)), uintptr(access), fileShareReadWrite,
		0, openExisting, fileFlagOverlapped, 0)
	if h == invalidHandle {
		return 0, callErr
	}
	return syscall.Handle(h), nil
}

func closeHandle(h uintptr) {
	if h != 0 && h != invalidHandle {
		procCloseHandle.Call(h)
	}
}

// enumerateHID lists every HID interface Windows exposes, with VID/PID,
// usage page/usage and report lengths, scored for our configurator channel.
func enumerateHID(logf func(string)) ([]*hidDevice, error) {
	return enumerateHIDMode(logf, false)
}

// enumerateHIDQuiet is the transport monitor's poll: only GravaStar
// VID interfaces are inspected and nothing is logged, so polling
// every couple of seconds stays cheap and silent.
func enumerateHIDQuiet() ([]*hidDevice, error) {
	return enumerateHIDMode(func(string) {}, true)
}

func enumerateHIDMode(logf func(string), quiet bool) ([]*hidDevice, error) {
	devInfo, _, err := procSetupDiGetClassDevs.Call(
		uintptr(unsafe.Pointer(&hidGUID[0])), 0, 0, digcfPresent|digcfDeviceInterface)
	if devInfo == invalidHandle {
		return nil, fmt.Errorf("SetupDiGetClassDevs: %v", err)
	}
	defer procSetupDiDestroyDeviceInfoList.Call(devInfo)

	type ifaceData struct {
		CbSize   uint32
		GUID     [16]byte
		Flags    uint32
		Reserved uintptr
	}
	var devices []*hidDevice
	for i := 0; ; i++ {
		var iface ifaceData
		iface.CbSize = uint32(unsafe.Sizeof(iface))
		r, _, _ := procSetupDiEnumDeviceInterfaces.Call(devInfo, 0,
			uintptr(unsafe.Pointer(&hidGUID[0])), uintptr(i),
			uintptr(unsafe.Pointer(&iface)))
		if r == 0 {
			break
		}
		// Detail: first call for required size, second for the path.
		var required uint32
		procSetupDiGetDeviceInterfaceDetail.Call(devInfo,
			uintptr(unsafe.Pointer(&iface)), 0, 0,
			uintptr(unsafe.Pointer(&required)), 0)
		if required == 0 {
			required = 1024
		}
		buf := make([]byte, required)
		// SP_DEVICE_INTERFACE_DETAIL_DATA_W.cbSize is 8 on 64-bit Windows.
		*(*uint32)(unsafe.Pointer(&buf[0])) = 8
		r, _, derr := procSetupDiGetDeviceInterfaceDetail.Call(devInfo,
			uintptr(unsafe.Pointer(&iface)), uintptr(unsafe.Pointer(&buf[0])),
			uintptr(required), 0, 0)
		if r == 0 {
			logf(fmt.Sprintf("enumerate[%d]: detail failed: %v", i, derr))
			continue
		}
		path := syscall.UTF16ToString((*[512]uint16)(unsafe.Pointer(&buf[4]))[:])
		if quiet && !strings.Contains(strings.ToLower(path), "vid_372e") {
			continue
		}
		dev := &hidDevice{Path: path, Product: "(unknown)"}
		inspectDevice(dev, logf)
		dev.Score = scoreDevice(dev)
		devices = append(devices, dev)
	}
	sort.SliceStable(devices, func(a, b int) bool { return devices[a].Score > devices[b].Score })
	if quiet {
		return devices, nil
	}
	for i, d := range devices {
		logf(fmt.Sprintf("Candidate interface [%d]: %s", i, d.summary()))
	}
	return devices, nil
}

func inspectDevice(dev *hidDevice, logf func(string)) {
	h, err := openPath(dev.Path, genericReadWrite)
	if err != nil {
		// Generic keyboard/mouse interfaces are blocked for read/write;
		// a zero-access handle still allows attributes/caps queries.
		h, err = openPath(dev.Path, 0)
		if err != nil {
			logf(fmt.Sprintf("enumerate: cannot open interface (%v)", err))
			return
		}
	}
	defer closeHandle(uintptr(h))

	var attr struct {
		Size          uint32
		VendorID      uint16
		ProductID     uint16
		VersionNumber uint16
	}
	attr.Size = uint32(unsafe.Sizeof(attr))
	if r, _, _ := procHidDGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attr))); r != 0 {
		dev.VID = int(attr.VendorID)
		dev.PID = int(attr.ProductID)
	}
	var preparsed uintptr
	if r, _, _ := procHidDGetPreparsedData.Call(uintptr(h),
		uintptr(unsafe.Pointer(&preparsed))); r != 0 && preparsed != 0 {
		var caps [64]byte
		if r2, _, _ := procHidPGetCaps.Call(preparsed,
			uintptr(unsafe.Pointer(&caps[0]))); r2 == 0x00110000 { // HIDP_STATUS_SUCCESS
			u16 := func(off int) int { return int(caps[off]) | int(caps[off+1])<<8 }
			dev.Usage = u16(0)
			dev.UsagePage = u16(2)
			dev.InLen = u16(4)
			dev.OutLen = u16(6)
			dev.FeatLen = u16(8)
		}
		procHidDFreePreparsedData.Call(preparsed)
	}
	nameBuf := make([]uint16, 256)
	if r, _, _ := procHidDGetProductString.Call(uintptr(h),
		uintptr(unsafe.Pointer(&nameBuf[0])), uintptr(len(nameBuf)*2)); r != 0 {
		if s := strings.TrimSpace(syscall.UTF16ToString(nameBuf)); s != "" {
			dev.Product = s
		}
	}
}

func scoreDevice(d *hidDevice) int {
	score := 0
	if d.VID != vendorID {
		return -10000
	}
	// Wired keyboard preferred over the 2.4G receiver when both present.
	switch d.PID {
	case keyboardPID:
		score += 100
	case receiverPID:
		score += 10
	default:
		return -10000
	}
	// Only the verified ByteTech vendor channel is ever opened, on the
	// wired keyboard and on the 2.4G receiver alike; generic or other
	// vendor interfaces never receive probes or writes.
	if d.UsagePage != usagePage || d.Usage != usage || d.InLen < payloadSize || d.OutLen < payloadSize {
		return -10000
	}
	if d.UsagePage == usagePage && d.Usage == usage {
		score += 500
	} else if d.UsagePage >= 0xff00 {
		score += 100
	} else {
		score -= 1000
	}
	if d.InLen >= payloadSize && d.OutLen >= payloadSize {
		score += 100
	}
	return score
}

// hidConn is an opened configurator interface.
type hidConn struct {
	dev *hidDevice
	mu  sync.Mutex
	log func(string)
}

func openDevice(dev *hidDevice, logf func(string)) (*hidConn, error) {
	h, err := openPath(dev.Path, genericReadWrite)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", dev.Product, err)
	}
	dev.handle = h
	procHidDSetNumInputBuffers.Call(uintptr(h), 64)
	logf("Opened: " + dev.summary())
	return &hidConn{dev: dev, log: logf}, nil
}

func (c *hidConn) close() {
	if c.dev.handle != 0 {
		closeHandle(uintptr(c.dev.handle))
		c.dev.handle = 0
	}
}

// writePayload frames the 63-byte payload for Windows HID: the WriteFile
// buffer starts with the report ID when the output report length includes
// it (64), otherwise the payload is sent as-is (63).
func (c *hidConn) writePayload(payload []byte) error {
	return c.writePayloadQuiet(payload, false)
}

func (c *hidConn) writePayloadQuiet(payload []byte, quiet bool) error {
	outLen := c.dev.OutLen
	if outLen <= 0 {
		outLen = payloadSize + 1
	}
	buf := make([]byte, outLen)
	if outLen == payloadSize {
		copy(buf, payload)
	} else {
		buf[0] = reportID
		copy(buf[1:], payload)
	}
	ev, err := createEvent()
	if err != nil {
		return err
	}
	defer closeHandle(ev)
	ov := overlapped{HEvent: ev}
	var written uint32
	r, _, callErr := procWriteFile.Call(uintptr(c.dev.handle),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
		uintptr(unsafe.Pointer(&written)), uintptr(unsafe.Pointer(&ov)))
	if r == 0 {
		if errno, ok := callErr.(syscall.Errno); !ok || int(errno) != errorIoPending {
			return fmt.Errorf("WriteFile: %v", callErr)
		}
		w, _, _ := procWaitForSingleObject.Call(ev, 1000)
		if w != waitObject0 {
			procCancelIoEx.Call(uintptr(c.dev.handle), uintptr(unsafe.Pointer(&ov)))
			procWaitForSingleObject.Call(ev, 500)
			return fmt.Errorf("WriteFile timeout")
		}
		var n uint32
		procGetOverlappedResult.Call(uintptr(c.dev.handle),
			uintptr(unsafe.Pointer(&ov)), uintptr(unsafe.Pointer(&n)), 0)
		written = n
	}
	if !quiet {
		c.log(fmt.Sprintf("TX wrote %d bytes (reportId=%d payload: %s)", written, reportID, hexBytes(payload)))
	}
	return nil
}

// readPayload waits up to timeout for one input report and returns its
// 63-byte payload (report ID stripped when present).
func (c *hidConn) readPayload(timeout time.Duration) ([]byte, error) {
	return c.readPayloadQuiet(timeout, false)
}

func (c *hidConn) readPayloadQuiet(timeout time.Duration, quiet bool) ([]byte, error) {
	inLen := c.dev.InLen
	if inLen <= 0 {
		inLen = payloadSize + 1
	}
	buf := make([]byte, inLen)
	ev, err := createEvent()
	if err != nil {
		return nil, err
	}
	defer closeHandle(ev)
	ov := overlapped{HEvent: ev}
	var read uint32
	r, _, callErr := procReadFile.Call(uintptr(c.dev.handle),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
		uintptr(unsafe.Pointer(&read)), uintptr(unsafe.Pointer(&ov)))
	if r == 0 {
		if errno, ok := callErr.(syscall.Errno); !ok || int(errno) != errorIoPending {
			return nil, fmt.Errorf("ReadFile: %v", callErr)
		}
		ms := uint32(timeout / time.Millisecond)
		w, _, _ := procWaitForSingleObject.Call(ev, uintptr(ms))
		if w == waitTimeout {
			procCancelIoEx.Call(uintptr(c.dev.handle), uintptr(unsafe.Pointer(&ov)))
			procWaitForSingleObject.Call(ev, 500)
			return nil, fmt.Errorf("read timeout after %s", timeout)
		}
		if w != waitObject0 {
			return nil, fmt.Errorf("WaitForSingleObject: %d", w)
		}
		var n uint32
		if gr, _, gerr := procGetOverlappedResult.Call(uintptr(c.dev.handle),
			uintptr(unsafe.Pointer(&ov)), uintptr(unsafe.Pointer(&n)), 0); gr == 0 {
			return nil, fmt.Errorf("GetOverlappedResult: %v", gerr)
		}
		read = n
	}
	raw := buf[:read]
	if !quiet {
		c.log(fmt.Sprintf("RX raw %d bytes: %s", len(raw), hexBytes(raw)))
	}
	switch {
	case len(raw) == payloadSize+1 && raw[0] == reportID:
		return append([]byte(nil), raw[1:]...), nil
	case len(raw) == payloadSize:
		return append([]byte(nil), raw...), nil
	case len(raw) > payloadSize:
		// Unexpected framing: keep the last 63 bytes if ID-prefixed,
		// otherwise the first 63; the log above shows the truth.
		if raw[0] == reportID {
			return append([]byte(nil), raw[1:payloadSize+1]...), nil
		}
		return append([]byte(nil), raw[:payloadSize]...), nil
	default:
		return nil, fmt.Errorf("short input report: %d bytes", len(raw))
	}
}

// query sends one packet and waits for its matching response, ignoring
// unsolicited pushes (cmd 0xfe) and stale reports.
func (c *hidConn) query(tx []byte, timeout time.Duration) ([]byte, error) {
	return c.queryMatch(tx, timeout, func(tx, rx []byte) bool {
		return len(rx) == payloadSize && rx[0] == tx[0] && rx[1] == tx[1]
	}, false)
}

// queryQuiet is query without per-packet logging, for live color-drag
// writes that fire every ~100ms and would flood the log.
func (c *hidConn) queryQuiet(tx []byte, timeout time.Duration) ([]byte, error) {
	return c.queryMatch(tx, timeout, func(tx, rx []byte) bool {
		return len(rx) == payloadSize && rx[0] == tx[0] && rx[1] == tx[1]
	}, true)
}

// querySent is query, but also reports whether the packet itself was
// written successfully. Callers that must distinguish "packet sent, ACK
// timed out" (often harmless) from "packet never sent" (a real error)
// use this; the display transfer-end status is one such case.
func (c *hidConn) querySent(tx []byte, timeout time.Duration) ([]byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.queryMatchLocked(tx, timeout, func(tx, rx []byte) bool {
		return len(rx) == payloadSize && rx[0] == tx[0] && rx[1] == tx[1]
	}, false)
}

// queryMatch is query with a caller-supplied response matcher. Display
// bulk reads need this because bytes 1..4 carry total/sequence instead
// of the usual zone/reserved/total/sequence layout.
func (c *hidConn) queryMatch(tx []byte, timeout time.Duration, match func(tx, rx []byte) bool, quiet bool) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	rx, _, err := c.queryMatchLocked(tx, timeout, match, quiet)
	return rx, err
}

// queryMatchLocked returns the matching response, whether the packet was
// written to the device, and any error. sent is false only when the
// write itself failed; read timeouts after a successful write report
// sent=true.
func (c *hidConn) queryMatchLocked(tx []byte, timeout time.Duration, match func(tx, rx []byte) bool, quiet bool) ([]byte, bool, error) {
	start := time.Now()
	if !quiet {
		c.log(fmt.Sprintf("HID query start cmd=0x%02x zone=%d timeout=%s", tx[0], tx[1], timeout))
		defer func() {
			c.log(fmt.Sprintf("HID query end cmd=0x%02x zone=%d after %s", tx[0], tx[1], time.Since(start).Round(time.Millisecond)))
		}()
	}
	if err := c.writePayloadQuiet(tx, quiet); err != nil {
		return nil, false, err
	}
	if c.isDongle() && timeout < 2500*time.Millisecond {
		timeout = 2500 * time.Millisecond // receiver latency + ACK frames
	}
	deadline := time.Now().Add(timeout)
	for iter := 0; iter < 64; iter++ { // hard cap: unsolicited fe pushes cannot loop forever
		remain := time.Until(deadline)
		if remain <= 0 {
			return nil, true, fmt.Errorf("no response to cmd 0x%02x zone %d within %s", tx[0], tx[1], timeout)
		}
		rx, err := c.readPayloadQuiet(remain, quiet)
		if err != nil {
			return nil, true, err
		}
		if c.isDongle() {
			if c.processDongleFrame(tx, rx, match) {
				return rx, true, nil
			}
		} else if match(tx, rx) {
			return rx, true, nil
		}
		if !quiet {
			c.log(fmt.Sprintf("ignoring unsolicited/stale report cmd=0x%02x zone=%d", rx[0], rx[1]))
		}
	}
	return nil, true, fmt.Errorf("too many unsolicited reports waiting for cmd 0x%02x zone %d", tx[0], tx[1])
}

// queryNormalPackets sends ordinary ByteTech packets one at a time,
// waits for the response with the same cmd/zone/total/sequence header,
// and concatenates the declared response data. Used for the display
// profile JSON, whose length can exceed one 56-byte chunk.
func (c *hidConn) queryNormalPackets(packets [][]byte, timeout time.Duration) ([]byte, error) {
	var out []byte
	for i, tx := range packets {
		rx, err := c.queryMatch(tx, timeout, func(tx, rx []byte) bool {
			return len(rx) == payloadSize && validChecksum(rx) &&
				rx[0] == tx[0] && rx[1] == tx[1] && rx[3] == tx[3] && rx[4] == tx[4]
		}, false)
		if err != nil {
			return nil, fmt.Errorf("packet %d/%d: %w", i+1, len(packets), err)
		}
		out = append(out, responseData(rx)...)
	}
	return out, nil
}

// bulkSend writes display data packets without waiting for an ACK per
// packet, pacing packet starts at least 2ms apart like the web UI.
// Per-packet hex logging is suppressed; progress is reported by the
// callback so a multi-megabyte GIF does not flood the log or UI.
func (c *hidConn) bulkSend(packets [][]byte, progress func(sent, total int)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	start := time.Now()
	c.log(fmt.Sprintf("HID bulk send start packets=%d", len(packets)))
	for i, tx := range packets {
		packetStart := time.Now()
		if err := c.writePayloadQuiet(tx, true); err != nil {
			return fmt.Errorf("bulk packet %d/%d: %w", i+1, len(packets), err)
		}
		if progress != nil && (i+1 == len(packets) || (i+1)%128 == 0) {
			progress(i+1, len(packets))
		}
		if elapsed := time.Since(packetStart); elapsed < 2*time.Millisecond {
			time.Sleep(2*time.Millisecond - elapsed)
		}
	}
	c.log(fmt.Sprintf("HID bulk send end packets=%d after %s", len(packets), time.Since(start).Round(time.Millisecond)))
	return nil
}

func (c *hidConn) readQuery(q readQuery) ([]byte, string, error) {
	tx, err := buildPacket(q.Cmd, q.Zone, q.Data)
	if err != nil {
		return nil, "", err
	}
	rx, err := c.query(tx, 1200*time.Millisecond)
	if err != nil {
		return nil, "", err
	}
	real, echo := classifyResponse(tx, rx)
	data := responseData(rx)
	decoded := decodeRead(q, data)
	c.log(fmt.Sprintf("READ %s/%s: %s real=%v echoOnly=%v data=%s",
		q.Name, q.What, decoded, real, echo, hexBytes(data)))
	if q.Require && !real {
		return data, decoded, fmt.Errorf("empty/echo response for %s", q.What)
	}
	return data, decoded, nil
}

// --- 2.4G dongle path (v1.2) ---
// The receiver exposes the same verified ByteTech vendor channel,
// but answers can arrive with extra unsolicited/ACK frames and more
// latency than USB. Dongle queries therefore get a longer window
// and explicitly filter ACK/unsolicited frames before matching.
func (c *hidConn) isDongle() bool { return c.dev.PID == receiverPID }

func isDongleAckFor(tx, rx []byte) bool {
	// ACK/echo frames repeat cmd+zone with zero declared length, or
	// are unsolicited 0xfe pushes; neither is the real response.
	if len(rx) < 6 {
		return true
	}
	if rx[0] == 0xfe {
		return true
	}
	return rx[0] == tx[0] && rx[1] == tx[1] && rx[5] == 0 && tx[5] != 0
}

func (c *hidConn) processDongleFrame(tx, rx []byte, match func(tx, rx []byte) bool) bool {
	if isDongleAckFor(tx, rx) {
		return false
	}
	return match(tx, rx)
}
