package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Display protocol facts extracted from the public web-driver frontend
// assets (facts only; this is an original implementation):
//   - LCD profile/status command: read 0xa0, write 0x20, zone 6 for
//     image-transfer status and zone 5 for the JSON display profile.
//   - LCD image-data command: write 0x1f, read 0x9f. Bulk packets use
//     bytes 1..2 as total packet count (u16be) and bytes 3..4 as the
//     packet sequence (u16be), then byte 5 is the chunk length.
//   - Dynamic image payload starts with an 18-byte header:
//     frameCount u16be, fps u8, width u16be, height u16be, bitDepth u8,
//     zero u8, format u8 (16 = compressed GIF), fileSize u32be, 4 zeros.
//   - Transfer status data is [(status<<6)|imageType, extra...], with
//     imageType Dynamic=3, status Start=1 and End=0. For the slot used
//     by the web UI (0), start extra is [0, frameCount, frameIndex] and
//     end extra is [0, frameCount].
//   - Sync Time is cmd 0x0b, zone 0, 14 data bytes (see syncTimePacket).

const (
	displayDefaultWidth  = 428
	displayDefaultHeight = 142
	displayMaxGIFBytes   = 3 * 1024 * 1024
	displayMaxInputBytes = 64 * 1024 * 1024

	displayCmdSyncTime     = 0x0b
	displayCmdDataWrite    = 0x1f
	displayCmdDataRead     = 0x9f
	displayCmdStatusWrite  = 0x20
	displayCmdStatusRead   = 0xa0
	displayImageDynamic    = 3
	displayTransferEnd     = 0
	displayTransferStart   = 1
	displayFormatGIF       = 16
	displayHeaderSize      = 18
	displayChunkSize       = 56
	displayProfileZone     = 5
	displayTransferZone    = 6
	displaySlot            = 0
	displaySupportCmd      = 0x82
	displaySupportZone     = 12
	displaySupportLCDBit   = 0
	displaySupportLEDBit   = 1
	displayProfileMaxBytes = 64 * 1024
)

type preparedDisplayImage struct {
	GIF           []byte
	Width         int
	Height        int
	FPS           int
	FrameCount    int // dynamic-header frame count; GIF blob is sent as one frame
	SourceFrames  int
	SourceFormat  string
	SourceWidth   int
	SourceHeight  int
	SourceBytes   int
	Reencoded     bool
	FrameStep     int
	AverageDelay  int // centiseconds, for logging
	OriginalExact bool
}

type displayMetadata struct {
	FrameCount int
	FPS        int
	Width      int
	Height     int
	BitDepth   int
	FileSize   int
	RawHeader  []byte
}

func syncTimePacket(t time.Time) ([]byte, error) {
	year := t.Year()
	data := []byte{
		0, 0, 0,
		byte(year & 0xff), byte((year >> 8) & 0xff),
		byte(int(t.Month())), byte(t.Day()),
		byte(t.Hour()), byte(t.Minute()), byte(t.Second()),
		byte(int(t.Weekday())), // Sunday=0, matching the web UI
		12, 12, 12,
	}
	return buildPacket(displayCmdSyncTime, 0, data)
}

func displayTransferStatusPacket(write bool, status int, extra []byte) ([]byte, error) {
	cmd := byte(displayCmdStatusRead)
	if write {
		cmd = displayCmdStatusWrite
	}
	data := make([]byte, 0, 1+len(extra))
	data = append(data, byte((status<<6)|(displayImageDynamic&63)))
	data = append(data, extra...)
	return buildPacket(cmd, displayTransferZone, data)
}

func displayDynamicStartPacket(frameCount, frameIndex int) ([]byte, error) {
	if frameCount < 1 || frameCount > 255 || frameIndex < 0 || frameIndex > 255 {
		return nil, fmt.Errorf("display frame count/index out of range: %d/%d", frameCount, frameIndex)
	}
	return displayTransferStatusPacket(true, displayTransferStart,
		[]byte{displaySlot, byte(frameCount), byte(frameIndex)})
}

func displayDynamicEndPacket(frameCount int) ([]byte, error) {
	if frameCount < 1 || frameCount > 255 {
		return nil, fmt.Errorf("display frame count out of range: %d", frameCount)
	}
	return displayTransferStatusPacket(true, displayTransferEnd,
		[]byte{displaySlot, byte(frameCount)})
}

func displayDynamicMetadataStatusPacket() ([]byte, error) {
	// Read-side start status for slot 0; the response carries fileSize.
	return displayTransferStatusPacket(false, displayTransferStart,
		[]byte{displaySlot, 0, 0})
}

func parseDisplayFileSize(data []byte) (int, error) {
	if len(data) < 4 {
		return 0, fmt.Errorf("display status response too short (%d bytes)", len(data))
	}
	return int(binary.BigEndian.Uint32(data[:4])), nil
}

func buildDisplayDynamicHeader(img preparedDisplayImage) ([]byte, error) {
	if img.FrameCount < 1 || img.FrameCount > 0xffff || img.FPS < 1 || img.FPS > 255 ||
		img.Width < 1 || img.Width > 0xffff || img.Height < 1 || img.Height > 0xffff ||
		len(img.GIF) == 0 || len(img.GIF) > displayMaxGIFBytes {
		return nil, fmt.Errorf("invalid display image header values: frames=%d fps=%d %dx%d bytes=%d",
			img.FrameCount, img.FPS, img.Width, img.Height, len(img.GIF))
	}
	h := make([]byte, displayHeaderSize)
	binary.BigEndian.PutUint16(h[0:2], uint16(img.FrameCount))
	h[2] = byte(img.FPS)
	binary.BigEndian.PutUint16(h[3:5], uint16(img.Width))
	binary.BigEndian.PutUint16(h[5:7], uint16(img.Height))
	h[7] = 24 // bit depth
	h[8] = 0
	h[9] = displayFormatGIF
	binary.BigEndian.PutUint32(h[10:14], uint32(len(img.GIF)))
	return h, nil
}

func parseDisplayDynamicHeader(data []byte) (displayMetadata, error) {
	if len(data) < 8 {
		return displayMetadata{}, fmt.Errorf("display metadata header too short (%d bytes)", len(data))
	}
	md := displayMetadata{
		FrameCount: int(binary.BigEndian.Uint16(data[0:2])),
		FPS:        int(data[2]),
		Width:      int(binary.BigEndian.Uint16(data[3:5])),
		Height:     int(binary.BigEndian.Uint16(data[5:7])),
		BitDepth:   int(data[7]),
		RawHeader:  append([]byte(nil), data...),
	}
	if len(data) >= 14 {
		md.FileSize = int(binary.BigEndian.Uint32(data[10:14]))
	}
	return md, nil
}

// displayMetadataMismatches lists every field where the metadata read
// back from the keyboard differs from what was uploaded, as exact
// "field got=X want=Y" strings for the log. The keyboard may normalize
// stored metadata (or answer while still busy rendering), so callers
// treat a non-empty result as a diagnostic warning after a completed
// transfer, not as an upload failure.
func displayMetadataMismatches(after displayMetadata, img preparedDisplayImage) []string {
	var out []string
	check := func(field string, got, want int) {
		if got != want {
			out = append(out, fmt.Sprintf("%s got=%d want=%d", field, got, want))
		}
	}
	check("frames", after.FrameCount, img.FrameCount)
	check("fps", after.FPS, img.FPS)
	check("width", after.Width, img.Width)
	check("height", after.Height, img.Height)
	check("bitDepth", after.BitDepth, 24)
	check("fileSize", after.FileSize, len(img.GIF))
	return out
}

// displayBulkPackets splits payload into 56-byte chunks and rewrites the
// normal ByteTech header into the display bulk header:
// [cmd, totalHi, totalLo, seqHi, seqLo, chunkLen, data..., checksum].
func displayBulkPackets(cmd byte, payload []byte) ([][]byte, error) {
	if len(payload) == 0 {
		return nil, fmt.Errorf("empty display payload")
	}
	total := (len(payload) + displayChunkSize - 1) / displayChunkSize
	if total > 0xffff {
		return nil, fmt.Errorf("display payload too large: %d packets", total)
	}
	out := make([][]byte, 0, total)
	for seq := 0; seq < total; seq++ {
		start := seq * displayChunkSize
		end := start + displayChunkSize
		if end > len(payload) {
			end = len(payload)
		}
		chunk := payload[start:end]
		buf := make([]byte, payloadSize)
		buf[0] = cmd
		binary.BigEndian.PutUint16(buf[1:3], uint16(total))
		binary.BigEndian.PutUint16(buf[3:5], uint16(seq))
		buf[5] = byte(len(chunk))
		copy(buf[6:], chunk)
		buf[payloadSize-1] = checksum(buf)
		out = append(out, buf)
	}
	return out, nil
}

func displayMetadataReadPacket() ([]byte, error) {
	packets, err := displayBulkPackets(displayCmdDataRead, make([]byte, displayHeaderSize))
	if err != nil {
		return nil, err
	}
	return packets[0], nil
}

// normalChunkPackets is the ordinary ByteTech multi-packet encoding used
// for the display profile JSON read: [cmd, zone, 0, total, seq, len...].
func normalChunkPackets(cmd, zone byte, data []byte) ([][]byte, error) {
	if len(data) == 0 {
		p, err := buildPacket(cmd, zone, nil)
		return [][]byte{p}, err
	}
	total := (len(data) + displayChunkSize - 1) / displayChunkSize
	if total > 255 {
		return nil, fmt.Errorf("normal ByteTech payload too large: %d packets", total)
	}
	out := make([][]byte, 0, total)
	for seq := 0; seq < total; seq++ {
		start := seq * displayChunkSize
		end := start + displayChunkSize
		if end > len(data) {
			end = len(data)
		}
		p, err := buildPacketEx(cmd, zone, 0, byte(total), byte(seq), data[start:end])
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func parseDisplayProfileSize(data []byte) (int, int, error) {
	candidates := [][]byte{data}
	if len(data) > 4 {
		candidates = append(candidates, data[4:])
	}
	// The JSON object may be followed by zero padding in the last chunk.
	for _, cand := range candidates {
		trimmed := bytes.TrimRight(cand, "\x00")
		if i := bytes.IndexByte(trimmed, '{'); i >= 0 {
			trimmed = trimmed[i:]
		}
		if j := bytes.LastIndexByte(trimmed, '}'); j >= 0 {
			trimmed = trimmed[:j+1]
		}
		var profile struct {
			DisplaySize struct {
				W int `json:"w"`
				H int `json:"h"`
			} `json:"displaySize"`
		}
		if err := json.Unmarshal(trimmed, &profile); err == nil &&
			profile.DisplaySize.W > 0 && profile.DisplaySize.H > 0 &&
			profile.DisplaySize.W <= 4096 && profile.DisplaySize.H <= 4096 {
			return profile.DisplaySize.W, profile.DisplaySize.H, nil
		}
	}
	return 0, 0, fmt.Errorf("display profile JSON did not contain a valid displaySize")
}

func prepareDisplayImage(path string, width, height int) (preparedDisplayImage, error) {
	if width <= 0 || height <= 0 {
		width, height = displayDefaultWidth, displayDefaultHeight
	}
	info, err := os.Stat(path)
	if err != nil {
		return preparedDisplayImage{}, err
	}
	if info.Size() > displayMaxInputBytes {
		return preparedDisplayImage{}, fmt.Errorf("display file too large: %d bytes (limit %d)", info.Size(), displayMaxInputBytes)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return preparedDisplayImage{}, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return preparedDisplayImage{}, fmt.Errorf("decode display file header: %w", err)
	}
	if format != "gif" && format != "png" && format != "jpeg" {
		return preparedDisplayImage{}, fmt.Errorf("unsupported display format %q (use GIF, PNG or JPG)", format)
	}
	if ext != "" && ext != ".gif" && ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		return preparedDisplayImage{}, fmt.Errorf("unsupported display file extension %q (use GIF, PNG or JPG)", ext)
	}
	out := preparedDisplayImage{
		Width: width, Height: height, FrameCount: 1, FrameStep: 1,
		SourceFormat: format, SourceWidth: cfg.Width, SourceHeight: cfg.Height,
		SourceBytes: len(raw), OriginalExact: cfg.Width == width && cfg.Height == height,
	}
	if format == "gif" {
		decoded, err := gif.DecodeAll(bytes.NewReader(raw))
		if err != nil {
			return preparedDisplayImage{}, fmt.Errorf("decode GIF: %w", err)
		}
		out.SourceFrames = len(decoded.Image)
		out.AverageDelay = averageGIFDelay(decoded.Delay)
		out.FPS = fpsFromDelay(out.AverageDelay)
		if out.OriginalExact && len(raw) <= displayMaxGIFBytes {
			out.GIF = raw
			return out, nil
		}
		frames, delays := compositeGIFFrames(decoded, width, height)
		encoded, step, err := encodeGIFWithinLimit(frames, delays)
		if err != nil {
			return preparedDisplayImage{}, err
		}
		out.GIF = encoded
		out.Reencoded = true
		out.FrameStep = step
		if step > 1 {
			out.AverageDelay *= step
			out.FPS = fpsFromDelay(out.AverageDelay)
		}
		return out, nil
	}

	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return preparedDisplayImage{}, fmt.Errorf("decode %s: %w", format, err)
	}
	out.SourceFrames = 1
	out.AverageDelay = 100
	out.FPS = 1
	frame := containFitImage(img, width, height)
	encoded, step, err := encodeGIFWithinLimit([]image.Image{frame}, []int{100})
	if err != nil {
		return preparedDisplayImage{}, err
	}
	out.GIF = encoded
	out.Reencoded = true
	out.FrameStep = step
	return out, nil
}

func averageGIFDelay(delays []int) int {
	if len(delays) == 0 {
		return 10
	}
	sum := 0
	for _, d := range delays {
		if d <= 0 {
			d = 10
		}
		sum += d
	}
	avg := int(math.Round(float64(sum) / float64(len(delays))))
	if avg < 1 {
		avg = 1
	}
	return avg
}

func fpsFromDelay(delayCentiseconds int) int {
	if delayCentiseconds <= 0 {
		delayCentiseconds = 10
	}
	fps := int(math.Round(100.0 / float64(delayCentiseconds)))
	if fps < 1 {
		fps = 1
	}
	if fps > 255 {
		fps = 255
	}
	return fps
}

func compositeGIFFrames(decoded *gif.GIF, width, height int) ([]image.Image, []int) {
	logicalW, logicalH := decoded.Config.Width, decoded.Config.Height
	if logicalW <= 0 || logicalH <= 0 {
		for _, frame := range decoded.Image {
			b := frame.Bounds()
			if b.Max.X > logicalW {
				logicalW = b.Max.X
			}
			if b.Max.Y > logicalH {
				logicalH = b.Max.Y
			}
		}
	}
	if logicalW <= 0 {
		logicalW = width
	}
	if logicalH <= 0 {
		logicalH = height
	}
	canvas := image.NewRGBA(image.Rect(0, 0, logicalW, logicalH))
	draw.Draw(canvas, canvas.Bounds(), image.Black, image.Point{}, draw.Src)
	var frames []image.Image
	var delays []int
	for i, frame := range decoded.Image {
		before := cloneRGBA(canvas)
		draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
		frames = append(frames, containFitImage(canvas, width, height))
		delay := 10
		if i < len(decoded.Delay) && decoded.Delay[i] > 0 {
			delay = decoded.Delay[i]
		}
		delays = append(delays, delay)
		disposal := byte(gif.DisposalNone)
		if i < len(decoded.Disposal) {
			disposal = decoded.Disposal[i]
		}
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, frame.Bounds(), image.Black, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(canvas.Pix, before.Pix)
		}
	}
	if len(frames) == 0 {
		frames = append(frames, containFitImage(canvas, width, height))
		delays = append(delays, 10)
	}
	return frames, delays
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	return dst
}

// containFitImage scales src to fit inside width x height on a black
// canvas, preserving aspect ratio. Bilinear sampling keeps text and
// faces recognizable at the small 428x142 display size.
func containFitImage(src image.Image, width, height int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(out, out.Bounds(), image.Black, image.Point{}, draw.Src)
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return out
	}
	scale := math.Min(float64(width)/float64(sw), float64(height)/float64(sh))
	dw := int(math.Round(float64(sw) * scale))
	dh := int(math.Round(float64(sh) * scale))
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	if dw > width {
		dw = width
	}
	if dh > height {
		dh = height
	}
	ox := (width - dw) / 2
	oy := (height - dh) / 2
	for y := 0; y < dh; y++ {
		fy := (float64(y)+0.5)*float64(sh)/float64(dh) - 0.5
		y0 := int(math.Floor(fy))
		y1 := y0 + 1
		ty := fy - float64(y0)
		if y0 < 0 {
			y0, ty = 0, 0
		}
		if y1 >= sh {
			y1 = sh - 1
		}
		for x := 0; x < dw; x++ {
			fx := (float64(x)+0.5)*float64(sw)/float64(dw) - 0.5
			x0 := int(math.Floor(fx))
			x1 := x0 + 1
			tx := fx - float64(x0)
			if x0 < 0 {
				x0, tx = 0, 0
			}
			if x1 >= sw {
				x1 = sw - 1
			}
			c00 := rgbaAt(src, sb.Min.X+x0, sb.Min.Y+y0)
			c10 := rgbaAt(src, sb.Min.X+x1, sb.Min.Y+y0)
			c01 := rgbaAt(src, sb.Min.X+x0, sb.Min.Y+y1)
			c11 := rgbaAt(src, sb.Min.X+x1, sb.Min.Y+y1)
			var px [4]uint8
			for ch := 0; ch < 4; ch++ {
				top := float64(c00[ch])*(1-tx) + float64(c10[ch])*tx
				bottom := float64(c01[ch])*(1-tx) + float64(c11[ch])*tx
				v := top*(1-ty) + bottom*ty
				if ch < 3 {
					// Composite over the black canvas.
					v = v * float64(pxAlpha(c00, c10, c01, c11, tx, ty)) / 255.0
				}
				if v < 0 {
					v = 0
				}
				if v > 255 {
					v = 255
				}
				px[ch] = uint8(math.Round(v))
			}
			px[3] = 255
			out.SetRGBA(ox+x, oy+y, color.RGBA{px[0], px[1], px[2], 255})
		}
	}
	return out
}

func pxAlpha(c00, c10, c01, c11 [4]uint8, tx, ty float64) uint8 {
	top := float64(c00[3])*(1-tx) + float64(c10[3])*tx
	bottom := float64(c01[3])*(1-tx) + float64(c11[3])*tx
	return uint8(math.Round(top*(1-ty) + bottom*ty))
}

func rgbaAt(img image.Image, x, y int) [4]uint8 {
	r, g, b, a := img.At(x, y).RGBA()
	return [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

func palette332() color.Palette {
	palette := make(color.Palette, 256)
	for i := 0; i < 256; i++ {
		r3 := (i >> 5) & 7
		g3 := (i >> 2) & 7
		b2 := i & 3
		palette[i] = color.RGBA{
			R: uint8((r3 << 5) | (r3 << 2) | (r3 >> 1)),
			G: uint8((g3 << 5) | (g3 << 2) | (g3 >> 1)),
			B: uint8((b2 << 6) | (b2 << 4) | (b2 << 2) | b2),
			A: 255,
		}
	}
	return palette
}

func quantize332(src image.Image) *image.Paletted {
	b := src.Bounds()
	out := image.NewPaletted(image.Rect(0, 0, b.Dx(), b.Dy()), palette332())
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := rgbaAt(src, b.Min.X+x, b.Min.Y+y)
			alpha := float64(c[3]) / 255.0
			r := uint8(float64(c[0]) * alpha)
			g := uint8(float64(c[1]) * alpha)
			bl := uint8(float64(c[2]) * alpha)
			out.SetColorIndex(x, y, (r&0xe0)|((g&0xe0)>>3)|(bl>>6))
		}
	}
	return out
}

func encodeGIFWithinLimit(frames []image.Image, delays []int) ([]byte, int, error) {
	if len(frames) == 0 {
		return nil, 0, fmt.Errorf("no display frames to encode")
	}
	maxStep := len(frames)
	if maxStep > 32 {
		maxStep = 32
	}
	var smallest []byte
	smallestStep := 1
	for step := 1; step <= maxStep; step++ {
		var selected []image.Image
		var selectedDelays []int
		for i := 0; i < len(frames); i += step {
			delay := 0
			for j := i; j < i+step && j < len(frames); j++ {
				d := 10
				if j < len(delays) && delays[j] > 0 {
					d = delays[j]
				}
				delay += d
			}
			if delay < 2 {
				delay = 2
			}
			if delay > 65535 {
				delay = 65535
			}
			selected = append(selected, frames[i])
			selectedDelays = append(selectedDelays, delay)
		}
		paletted := make([]*image.Paletted, len(selected))
		for i, frame := range selected {
			paletted[i] = quantize332(frame)
		}
		var buf bytes.Buffer
		err := gif.EncodeAll(&buf, &gif.GIF{
			Image: paletted, Delay: selectedDelays, LoopCount: 0,
			Config: image.Config{Width: frames[0].Bounds().Dx(), Height: frames[0].Bounds().Dy()},
		})
		if err != nil {
			return nil, 0, fmt.Errorf("encode display GIF: %w", err)
		}
		if smallest == nil || buf.Len() < len(smallest) {
			smallest = append([]byte(nil), buf.Bytes()...)
			smallestStep = step
		}
		if buf.Len() <= displayMaxGIFBytes {
			return buf.Bytes(), step, nil
		}
		if len(selected) == 1 {
			break
		}
	}
	return nil, smallestStep, fmt.Errorf("encoded display GIF is still %d bytes, above the %d-byte device limit", len(smallest), displayMaxGIFBytes)
}
