//go:build windows

package main

import (
	"fmt"
	"time"

	"github.com/lxn/walk"
)

type keyRect struct {
	key  layoutKey
	rect walk.Rectangle
}

// keyRects computes key rectangles inside bounds. Row 0 reserves the
// right side for the TFT display + knob, like the real keyboard.
func keyRects(bounds walk.Rectangle) []keyRect {
	body := walk.Rectangle{X: bounds.X + 14, Y: bounds.Y + 8,
		Width: bounds.Width - 28, Height: bounds.Height - 16}
	innerX, innerY := body.X+12, body.Y+10
	innerW, innerH := body.Width-24, body.Height-20
	rowH := innerH / 6
	var out []keyRect
	for r, row := range layoutRows {
		total := 0.0
		for i := range row.labels {
			u := 1.0
			if row.units != nil {
				u = row.units[i]
			}
			total += u
		}
		availW := innerW
		if r == 0 {
			availW = innerW * 70 / 100
		}
		unit := float64(availW) / total
		x := float64(innerX)
		y := innerY + r*rowH
		for i, label := range row.labels {
			u := 1.0
			if row.units != nil {
				u = row.units[i]
			}
			// find layoutKey
			var lk layoutKey
			for _, k := range layoutKeys {
				if k.Row == r && k.Label == label {
					// labels repeat (Shift, Alt, -): match by order below
					lk = k
					break
				}
			}
			_ = lk
			out = append(out, keyRect{
				key:  layoutKey{Label: label, Units: u, Row: r},
				rect: walk.Rectangle{X: int(x) + 2, Y: y + 2, Width: int(unit*u) - 4, Height: rowH - 5},
			})
			x += unit * u
		}
	}
	// Assign real IDs by sequential order (layoutKeys order == visual order).
	for i := range out {
		if i < len(layoutKeys) {
			out[i].key = layoutKeys[i]
		}
	}
	return out
}

func (a *app) onKeyboardClick(x, y int, button walk.MouseButton) {
	if a.kbWidget == nil {
		return
	}
	bounds := a.kbWidget.ClientBounds()
	for _, kr := range keyRects(bounds) {
		r := kr.rect
		if x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height {
			a.selectedKeyID = kr.key.ID
			a.updateSelectedKeyLabel()
			a.kbWidget.Invalidate()
			a.logf("Selected key %s (id %d)", kr.key.Label, kr.key.ID)
			return
		}
	}
}

// paintKeyboard draws the K98-style keyboard natively. It fully clears
// its bounds first and never invalidates itself (no repaint loop).
//
// IMPORTANT: walk passes only the UPDATE REGION as bounds, not the full
// client area. Treating it as the full area drew the whole keyboard
// squashed into any partial-repaint strip (the glitched duplicate strip
// under the keyboard in Bavi's photos). Always paint ClientBounds.
func (a *app) paintKeyboard(canvas *walk.Canvas, updateBounds walk.Rectangle) error {
	bounds := updateBounds
	if a.kbWidget != nil {
		bounds = a.kbWidget.ClientBounds()
	}
	bg := brush(colBG)
	defer bg.Dispose()
	canvas.FillRectangle(bg, bounds)

	font, _ := walk.NewFont("Segoe UI", 8, 0)
	if font != nil {
		defer font.Dispose()
	}
	smallFont, _ := walk.NewFont("Segoe UI", 7, 0)
	if smallFont != nil {
		defer smallFont.Dispose()
	}

	body := walk.Rectangle{X: bounds.X + 14, Y: bounds.Y + 8,
		Width: bounds.Width - 28, Height: bounds.Height - 16}
	bodyBrush := brush(walk.RGB(0x14, 0x1d, 0x20))
	defer bodyBrush.Dispose()
	canvas.FillRoundedRectangle(bodyBrush, body, walk.Size{Width: 16, Height: 16})
	edgePen, _ := walk.NewCosmeticPen(walk.PenSolid, walk.RGB(0x5a, 0x6e, 0x72))
	if edgePen != nil {
		defer edgePen.Dispose()
		canvas.DrawRoundedRectangle(edgePen, body, walk.Size{Width: 16, Height: 16})
	}

	// Translucent-looking side glow strips (purple left, mint right),
	// echoing the clear-case lighting in the reference photos.
	glowL := brush(walk.RGB(0x7a, 0x5a, 0xa8))
	canvas.FillRoundedRectangle(glowL, walk.Rectangle{X: body.X + 2, Y: body.Y + 14, Width: 6, Height: body.Height - 28}, walk.Size{Width: 6, Height: 6})
	glowL.Dispose()
	glowR := brush(walk.RGB(0x6a, 0xa8, 0x8a))
	canvas.FillRoundedRectangle(glowR, walk.Rectangle{X: body.X + body.Width - 8, Y: body.Y + 14, Width: 6, Height: body.Height - 28}, walk.Size{Width: 6, Height: 6})
	glowR.Dispose()
	keyBrush := brush(walk.RGB(0x0b, 0x10, 0x12))
	defer keyBrush.Dispose()
	selBrush := brush(colAccent)
	defer selBrush.Dispose()
	keyPen, _ := walk.NewCosmeticPen(walk.PenSolid, walk.RGB(0xc8, 0xd4, 0xd6))
	if keyPen != nil {
		defer keyPen.Dispose()
	}

	for _, kr := range keyRects(bounds) {
		selected := kr.key.ID == a.selectedKeyID
		if selected {
			canvas.FillRoundedRectangle(selBrush, kr.rect, walk.Size{Width: 6, Height: 6})
		} else {
			canvas.FillRoundedRectangle(keyBrush, kr.rect, walk.Size{Width: 6, Height: 6})
		}
		if keyPen != nil {
			canvas.DrawRoundedRectangle(keyPen, kr.rect, walk.Size{Width: 6, Height: 6})
		}
		if font != nil {
			color := colText
			if selected {
				color = colDarkText
			}
			canvas.DrawText(kr.key.Label, font, color, kr.rect,
				walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
		}
	}

	// TFT display + knob at top right.
	innerX := body.X + 12
	innerY := body.Y + 10
	innerW := body.Width - 24
	rowH := (body.Height - 20) / 6
	dispX := innerX + innerW*72/100
	disp := walk.Rectangle{X: dispX, Y: innerY + 2, Width: innerW * 18 / 100, Height: rowH - 5}
	dispBrush := brush(walk.RGB(0x0a, 0x12, 0x18))
	defer dispBrush.Dispose()
	canvas.FillRoundedRectangle(dispBrush, disp, walk.Size{Width: 6, Height: 6})
	if smallFont != nil {
		batt := "--%"
		if a.batteryPct >= 0 {
			batt = fmt.Sprintf("%d%%", a.batteryPct)
		}
		canvas.DrawText(fmt.Sprintf("%s  %s", time.Now().Format("15:04"), batt),
			smallFont, colAccent, disp, walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
	}
	knob := walk.Rectangle{X: dispX + innerW*19/100, Y: innerY + 2, Width: rowH - 5, Height: rowH - 5}
	knobBrush := brush(walk.RGB(0x2c, 0x3a, 0x3e))
	defer knobBrush.Dispose()
	canvas.FillEllipse(knobBrush, knob)
	if edgePen != nil {
		canvas.DrawEllipse(edgePen, knob)
		inner := walk.Rectangle{X: knob.X + knob.Width/4, Y: knob.Y + knob.Height/4, Width: knob.Width / 2, Height: knob.Height / 2}
		canvas.DrawEllipse(edgePen, inner)
	}
	return nil
}
