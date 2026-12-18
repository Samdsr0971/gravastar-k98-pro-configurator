//go:build windows

package main

import "github.com/lxn/walk"

// Clean vector-style icons drawn natively with canvas shapes, in the
// spirit of the original site's sidebar icons. No vendor assets.
// kind: bulb, monitor, remap, advanced, macro, profiles, gear,
// settings, log, plug, cloud, key, upload, edit, check.

func drawIconKind(canvas *walk.Canvas, kind string, r walk.Rectangle, color walk.Color) {
	pen, err := walk.NewCosmeticPen(walk.PenSolid, color)
	if err != nil {
		return
	}
	defer pen.Dispose()
	br := brush(color)
	defer br.Dispose()
	x, y, w, h := r.X, r.Y, r.Width, r.Height
	cx, cy := x+w/2, y+h/2
	line := func(x1, y1, x2, y2 int) {
		canvas.DrawLine(pen, walk.Point{X: x1, Y: y1}, walk.Point{X: x2, Y: y2})
	}
	switch kind {
	case "bulb": // Lighting
		canvas.DrawEllipse(pen, walk.Rectangle{X: cx - 6, Y: y + 2, Width: 12, Height: 12})
		line(cx-3, y+h-4, cx+3, y+h-4)
		line(cx-3, y+h-1, cx+3, y+h-1)
		line(cx, y, cx, y+1)
		line(x+1, cy-4, x+3, cy-3)
		line(x+w-1, cy-4, x+w-3, cy-3)
	case "monitor": // Display Settings
		canvas.DrawRoundedRectangle(pen, walk.Rectangle{X: x + 1, Y: y + 3, Width: w - 2, Height: h - 8}, walk.Size{Width: 3, Height: 3})
		line(x+4, y+7, x+9, y+7)
		line(x+4, y+10, x+12, y+10)
		line(cx, y+h-5, cx, y+h-2)
		line(cx-5, y+h-1, cx+5, y+h-1)
	case "remap": // Key Remapping: swap arrows
		canvas.DrawPolyline(pen, []walk.Point{{X: x + 3, Y: cy - 4}, {X: x + w - 6, Y: cy - 4}, {X: x + w - 9, Y: cy - 7}})
		canvas.DrawPolyline(pen, []walk.Point{{X: x + w - 3, Y: cy + 4}, {X: x + 6, Y: cy + 4}, {X: x + 9, Y: cy + 7}})
	case "advanced": // Advanced Keys: download-into-tray style chevrons
		canvas.DrawPolyline(pen, []walk.Point{{X: cx - 6, Y: y + 3}, {X: cx, Y: y + 9}, {X: cx + 6, Y: y + 3}})
		canvas.DrawPolyline(pen, []walk.Point{{X: cx - 6, Y: y + 8}, {X: cx, Y: y + 14}, {X: cx + 6, Y: y + 8}})
		line(x+2, y+h-2, x+w-2, y+h-2)
	case "macro": // Macros: M in a rounded square
		canvas.DrawRoundedRectangle(pen, walk.Rectangle{X: x + 1, Y: y + 2, Width: w - 2, Height: h - 4}, walk.Size{Width: 3, Height: 3})
		canvas.DrawPolyline(pen, []walk.Point{{X: x + 5, Y: y + h - 5}, {X: x + 5, Y: y + 6}, {X: cx, Y: cy + 1}, {X: x + w - 5, Y: y + 6}, {X: x + w - 5, Y: y + h - 5}})
	case "profiles": // Profiles: sliders
		for i, yy := range []int{y + 5, cy, y + h - 5} {
			line(x+2, yy, x+w-2, yy)
			knobX := []int{cx + 3, cx - 5, cx + 1}[i]
			canvas.FillEllipse(br, walk.Rectangle{X: knobX, Y: yy - 3, Width: 6, Height: 6})
		}
	case "gear": // Other Settings: hexagon + center
		pts := []walk.Point{}
		for i := 0; i < 6; i++ {
			// hexagon vertices (flat-top-ish)
			off := [][2]int{{-5, -8}, {5, -8}, {9, 0}, {5, 8}, {-5, 8}, {-9, 0}}[i]
			pts = append(pts, walk.Point{X: cx + off[0], Y: cy + off[1]})
		}
		pts = append(pts, pts[0])
		canvas.DrawPolyline(pen, pts)
		canvas.DrawEllipse(pen, walk.Rectangle{X: cx - 3, Y: cy - 3, Width: 6, Height: 6})
	case "settings":
		for i, yy := range []int{y + 5, cy, y + h - 5} {
			line(x+2, yy, x+w-2, yy)
			knobX := []int{cx - 4, cx + 3, cx - 1}[i]
			canvas.DrawEllipse(pen, walk.Rectangle{X: knobX, Y: yy - 3, Width: 6, Height: 6})
		}
	case "log":
		for _, yy := range []int{y + 5, cy, y + h - 5} {
			canvas.FillEllipse(br, walk.Rectangle{X: x + 2, Y: yy - 2, Width: 4, Height: 4})
			line(x+9, yy, x+w-2, yy)
		}
	case "plug":
		line(cx-4, y+2, cx-4, y+7)
		line(cx+4, y+2, cx+4, y+7)
		canvas.DrawRoundedRectangle(pen, walk.Rectangle{X: cx - 7, Y: y + 7, Width: 14, Height: 7}, walk.Size{Width: 3, Height: 3})
		line(cx, y+14, cx, y+h-1)
	case "cloud":
		canvas.DrawEllipse(pen, walk.Rectangle{X: x + 2, Y: cy - 2, Width: 11, Height: 9})
		canvas.DrawEllipse(pen, walk.Rectangle{X: cx - 2, Y: y + 4, Width: 12, Height: 11})
		line(x+4, y+h-3, x+w-3, y+h-3)
	case "key":
		canvas.DrawEllipse(pen, walk.Rectangle{X: x + 2, Y: cy - 6, Width: 12, Height: 12})
		line(x+12, cy+3, x+w-2, y+h-2)
		line(x+w-6, y+h-6, x+w-3, y+h-9)
	case "upload":
		line(cx, y+h-3, cx, y+5)
		canvas.DrawPolyline(pen, []walk.Point{{X: cx - 5, Y: y + 9}, {X: cx, Y: y + 3}, {X: cx + 5, Y: y + 9}})
		line(x+3, y+h-2, x+w-3, y+h-2)
	case "edit":
		canvas.DrawPolyline(pen, []walk.Point{{X: x + 4, Y: y + h - 4}, {X: x + 5, Y: y + h - 9}, {X: x + w - 6, Y: y + 3}, {X: x + w - 3, Y: y + 6}, {X: x + 9, Y: y + h - 5}, {X: x + 4, Y: y + h - 4}})
	case "check":
		canvas.DrawPolyline(pen, []walk.Point{{X: x + 3, Y: cy}, {X: cx - 1, Y: y + h - 5}, {X: x + w - 3, Y: y + 4}})
	default:
		// Unknown kind: draw nothing (glyph fallback handled by caller).
	}
}

func isIconKind(s string) bool {
	switch s {
	case "bulb", "monitor", "remap", "advanced", "macro", "profiles",
		"gear", "settings", "log", "plug", "cloud", "key", "upload", "edit", "check":
		return true
	}
	return false
}
