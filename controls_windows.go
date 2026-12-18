//go:build windows

package main

import (
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/walk"
)

// Custom-drawn dark controls. walk.PushButton/CheckBox/ComboBox ignore
// background/text colors on Windows (themed rendering), which made every
// button white with unreadable light text on Bavi's machine. These are
// walk.CustomWidget canvases painted in the original-site palette:
// dark teal background, white text, neon yellow for selected/primary
// (with BLACK text on yellow), hover/pressed states.

type darkButton struct {
	*walk.CustomWidget
	text       string
	enabled    bool
	selected   bool
	primary    bool
	danger     bool
	hover      bool
	pressed    bool
	align      walk.DrawTextFormat // TextCenter or TextLeft
	fontSize   int
	fill       *walk.Color // color-preset swatch: whole button shows this color
	icon       string      // small glyph drawn at the left (sidebar/cards)
	subtext    string      // second muted line (advanced-key cards)
	badge      string      // yellow pill after the text (Applying)
	rightText  string      // muted glyphs at the right edge (profile rows)
	toggleMode bool        // paint as label + toggle switch on the right
	toggleOn   bool
	onClick    func()
}

func newDarkButton(parent walk.Container, onClick func()) *darkButton {
	b := &darkButton{enabled: true, align: walk.TextCenter, fontSize: 10, onClick: onClick}
	cw, err := walk.NewCustomWidget(parent, 0, b.paint)
	if err != nil {
		return b
	}
	b.CustomWidget = cw
	cw.SetInvalidatesOnResize(true)
	cw.SetPaintMode(walk.PaintBuffered)
	cw.SetMinMaxSize(walk.Size{Width: 90, Height: 30}, walk.Size{Width: 220, Height: 32})
	cw.MouseDown().Attach(func(x, y int, button walk.MouseButton) {
		if b.enabled && button == walk.LeftButton {
			b.pressed = true
			cw.Invalidate()
		}
	})
	cw.MouseUp().Attach(func(x, y int, button walk.MouseButton) {
		was := b.pressed
		b.pressed = false
		cw.Invalidate()
		bounds := cw.ClientBounds()
		if was && b.enabled && b.onClick != nil &&
			x >= 0 && y >= 0 && x < bounds.Width && y < bounds.Height {
			b.onClick()
		}
	})
	cw.MouseMove().Attach(func(x, y int, button walk.MouseButton) {
		if !b.hover {
			b.hover = true
			registerHover(b)
			cw.Invalidate()
		}
	})
	return b
}

func (b *darkButton) paint(canvas *walk.Canvas, _ walk.Rectangle) error {
	// walk passes only the update region; always paint the full client
	// area or partial repaints draw squashed duplicates.
	bounds := b.ClientBounds()
	bg := colPanel2
	fg := colText
	switch {
	case !b.enabled:
		bg = walk.RGB(0x22, 0x2e, 0x31)
		fg = colMuted
	case b.fill != nil:
		bg = *b.fill
		fg = colDarkText
	case b.selected || b.primary:
		bg = colAccent
		fg = colDarkText
	case b.danger:
		bg = walk.RGB(0x5a, 0x2a, 0x2a)
		fg = walk.RGB(0xff, 0xb3, 0xb3)
	case b.pressed:
		bg = walk.RGB(0x1d, 0x2f, 0x33)
	case b.hover:
		bg = walk.RGB(0x3f, 0x5a, 0x61)
	}
	if b.pressed && b.enabled && b.fill == nil && !b.selected && !b.primary {
		bg = walk.RGB(0x1d, 0x2f, 0x33)
	}
	br := brush(bg)
	defer br.Dispose()
	canvas.FillRoundedRectangle(br, bounds, walk.Size{Width: 3, Height: 3})
	penColor := walk.RGB(0x5a, 0x6e, 0x72)
	if b.selected || b.primary {
		penColor = colAccent
	}
	if pen, err := walk.NewCosmeticPen(walk.PenSolid, penColor); err == nil {
		defer pen.Dispose()
		canvas.DrawRoundedRectangle(pen, bounds, walk.Size{Width: 3, Height: 3})
	}
	if b.toggleMode {
		// Label on the left, pill switch on the right (original site).
		if font, err := walk.NewFont("Segoe UI", b.fontSize, walk.FontBold); err == nil {
			defer font.Dispose()
			rect := bounds
			rect.X += 12
			rect.Width -= 76
			canvas.DrawText(b.text, font, fg, rect,
				walk.TextLeft|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)
		}
		sw := walk.Rectangle{X: bounds.X + bounds.Width - 56, Y: bounds.Y + bounds.Height/2 - 11, Width: 44, Height: 22}
		track := walk.RGB(0x6b, 0x7d, 0x80)
		if b.toggleOn {
			track = colAccent
		}
		tb := brush(track)
		canvas.FillRoundedRectangle(tb, sw, walk.Size{Width: 22, Height: 22})
		tb.Dispose()
		knobX := sw.X + 3
		if b.toggleOn {
			knobX = sw.X + sw.Width - 19
		}
		kb := brush(walk.RGB(0x18, 0x22, 0x24))
		canvas.FillEllipse(kb, walk.Rectangle{X: knobX, Y: sw.Y + 3, Width: 16, Height: 16})
		kb.Dispose()
		return nil
	}
	if b.text != "" {
		style := walk.FontStyle(0)
		if b.selected || b.primary || b.subtext != "" {
			style = walk.FontBold
		}
		if font, err := walk.NewFont("Segoe UI", b.fontSize, style); err == nil {
			defer font.Dispose()
			rect := bounds
			leftPad := 0
			if b.align == walk.TextLeft {
				leftPad = 12
				if b.icon != "" {
					iconRect := walk.Rectangle{X: bounds.X + 12, Y: bounds.Y + bounds.Height/2 - 10, Width: 22, Height: 20}
					if isIconKind(b.icon) {
						drawIconKind(canvas, b.icon, iconRect, fg)
					} else {
						canvas.DrawText(b.icon, font, fg, iconRect,
							walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
					}
					leftPad = 46
				}
				rect.X += leftPad
				rect.Width -= leftPad + 8
			}
			if b.rightText != "" {
				rect.Width -= 96
				canvas.DrawText(b.rightText, font, colMuted,
					walk.Rectangle{X: bounds.X + bounds.Width - 96, Y: bounds.Y, Width: 84, Height: bounds.Height},
					walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
			}
			if b.subtext != "" {
				title := rect
				title.Y += 5
				title.Height = bounds.Height/2 - 2
				canvas.DrawText(b.text, font, fg, title,
					walk.TextLeft|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)
				if sf, err2 := walk.NewFont("Segoe UI", 8, 0); err2 == nil {
					sub := rect
					sub.Y += bounds.Height / 2
					sub.Height = bounds.Height/2 - 4
					canvas.DrawText(b.subtext, sf, colMuted, sub,
						walk.TextLeft|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)
					sf.Dispose()
				}
			} else {
				canvas.DrawText(b.text, font, fg, rect,
					b.align|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)
				if b.badge != "" {
					// Yellow Applying pill after the profile name.
					bw := 14 + len([]rune(b.badge))*7
					bx := bounds.X + leftPad + 8 + len([]rune(b.text))*7
					pill := walk.Rectangle{X: bx, Y: bounds.Y + bounds.Height/2 - 10, Width: bw, Height: 20}
					pb := brush(colAccent)
					canvas.FillRoundedRectangle(pb, pill, walk.Size{Width: 4, Height: 4})
					pb.Dispose()
					canvas.DrawText(b.badge, font, colDarkText, pill,
						walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
				}
			}
		}
	}
	return nil
}

func (b *darkButton) SetText(text string) {
	b.text = text
	if b.CustomWidget != nil {
		b.Invalidate()
	}
}

func (b *darkButton) Text() string { return b.text }

func (b *darkButton) SetEnabled(enabled bool) {
	b.enabled = enabled
	if b.CustomWidget != nil {
		b.CustomWidget.SetEnabled(enabled)
		b.Invalidate()
	}
}

func (b *darkButton) SetSelected(selected bool) {
	b.selected = selected
	if b.CustomWidget != nil {
		b.Invalidate()
	}
}

func (b *darkButton) SetPrimary(primary bool) {
	b.primary = primary
	if b.CustomWidget != nil {
		b.Invalidate()
	}
}

func (b *darkButton) SetDanger(danger bool) {
	b.danger = danger
	if b.CustomWidget != nil {
		b.Invalidate()
	}
}

// SetFillColor makes the whole button show a color (color presets).
func (b *darkButton) SetFillColor(c walk.Color) {
	b.fill = &c
	if b.CustomWidget != nil {
		b.Invalidate()
	}
}

// darkCheck is a custom checkbox: dark button with a box glyph + label.
type darkCheck struct {
	*darkButton
	checked  bool
	label    string
	onChange func()
}

func newDarkCheck(parent walk.Container) *darkCheck {
	c := &darkCheck{}
	c.darkButton = newDarkButton(parent, func() {
		c.checked = !c.checked
		c.refresh()
		if c.onChange != nil {
			c.onChange()
		}
	})
	c.align = walk.TextLeft
	c.toggleMode = true
	c.fontSize = 10
	c.SetMinMaxSize(walk.Size{Width: 190, Height: 34}, walk.Size{Width: 420, Height: 36})
	c.refresh()
	return c
}

func (c *darkCheck) refresh() {
	c.toggleOn = c.checked
	c.darkButton.SetText(c.label)
	c.SetSelected(false)
}

func (c *darkCheck) SetText(text string) {
	c.label = text
	c.refresh()
}

func (c *darkCheck) Checked() bool { return c.checked }

func (c *darkCheck) SetChecked(checked bool) {
	c.checked = checked
	c.refresh()
}

// darkCombo is a click-to-cycle selector (dark, readable), replacing the
// white themed ComboBox.
type darkCombo struct {
	*darkButton
	items    []string
	index    int
	onChange func()
}

func newDarkCombo(parent walk.Container) *darkCombo {
	c := &darkCombo{}
	c.darkButton = newDarkButton(parent, func() {
		if len(c.items) == 0 {
			return
		}
		c.index = (c.index + 1) % len(c.items)
		c.refresh()
		if c.onChange != nil {
			c.onChange()
		}
	})
	c.SetMinMaxSize(walk.Size{Width: 150, Height: 30}, walk.Size{Width: 260, Height: 32})
	return c
}

func (c *darkCombo) refresh() {
	text := ""
	if c.index >= 0 && c.index < len(c.items) {
		text = c.items[c.index]
	}
	c.darkButton.SetText(text + "  ▾")
}

func (c *darkCombo) SetModel(items []string) {
	c.items = items
	if c.index >= len(items) {
		c.index = 0
	}
	c.refresh()
}

func (c *darkCombo) CurrentIndex() int { return c.index }

func (c *darkCombo) SetCurrentIndex(index int) {
	c.index = index
	c.refresh()
}

// darkListStyler paints ListBox items dark with white text.
type darkListStyler struct{}

func (darkListStyler) ItemHeightDependsOnWidth() bool { return false }
func (darkListStyler) DefaultItemHeight() int         { return 24 }
func (darkListStyler) ItemHeight(index int, width int) int {
	return 24
}
func (darkListStyler) StyleItem(style *walk.ListItemStyle) {
	style.BackgroundColor = colPanel2
	style.TextColor = colText
	style.LineColor = colAccent
}

func styleDarkListBox(lb *walk.ListBox) {
	lb.SetBackground(brush(colPanel2))
	lb.SetItemStyler(darkListStyler{})
	if f, err := walk.NewFont("Segoe UI", 10, 0); err == nil {
		lb.SetFont(f)
	}
}

func styleDarkLineEdit(le *walk.LineEdit) {
	le.SetBackground(brush(colPanel2))
	le.SetTextColor(colText)
	if f, err := walk.NewFont("Segoe UI", 10, 0); err == nil {
		le.SetFont(f)
	}
}

func styleDarkNumberEdit(ne *walk.NumberEdit) {
	ne.SetBackground(brush(colPanel2))
	ne.SetTextColor(colText)
	if f, err := walk.NewFont("Segoe UI", 10, 0); err == nil {
		ne.SetFont(f)
	}
}

// segmented is the original site's segmented control: a grey track of
// segments, the selected one bright yellow with dark text. Replaces
// click-to-cycle combos for Win/Mac-style option groups, debounce
// modes, sleep timer, polling rate and palette categories.
type segmented struct {
	buttons  []*darkButton
	items    []string
	index    int
	onChange func()
}

func newSegmented(parent walk.Container, items []string, segWidth int) *segmented {
	track := composite(parent, walk.RGB(0x45, 0x5c, 0x61), false)
	sg := &segmented{items: items}
	for i, item := range items {
		idx := i
		b := newDarkButton(track, func() {
			if sg.index != idx {
				sg.index = idx
				sg.refresh()
				if sg.onChange != nil {
					sg.onChange()
				}
			}
		})
		b.SetText(item)
		b.fontSize = 9
		b.SetMinMaxSize(walk.Size{Width: segWidth, Height: 28}, walk.Size{Width: segWidth + 30, Height: 28})
		sg.buttons = append(sg.buttons, b)
	}
	sg.refresh()
	return sg
}

func (sg *segmented) refresh() {
	for i, b := range sg.buttons {
		b.SetSelected(i == sg.index)
	}
}

func (sg *segmented) CurrentIndex() int { return sg.index }

func (sg *segmented) SetCurrentIndex(index int) {
	if index >= 0 && index < len(sg.items) {
		sg.index = index
		sg.refresh()
	}
}

// darkSlider is a custom slider like the original site: yellow filled
// track, grey remainder, round knob. Drag or click to set.
type darkSlider struct {
	*walk.CustomWidget
	min, max, value int
	onChange        func()
}

func newDarkSlider(parent walk.Container, min, max, value int) *darkSlider {
	sl := &darkSlider{min: min, max: max, value: value}
	cw, err := walk.NewCustomWidget(parent, 0, sl.paint)
	if err != nil {
		return sl
	}
	sl.CustomWidget = cw
	cw.SetInvalidatesOnResize(true)
	cw.SetPaintMode(walk.PaintBuffered)
	cw.SetMinMaxSize(walk.Size{Width: 220, Height: 26}, walk.Size{Width: 520, Height: 26})
	set := func(x int) {
		b := cw.ClientBounds()
		if b.Width <= 16 {
			return
		}
		frac := float64(x-8) / float64(b.Width-16)
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		v := sl.min + int(frac*float64(sl.max-sl.min)+0.5)
		if v != sl.value {
			sl.value = v
			cw.Invalidate()
			if sl.onChange != nil {
				sl.onChange()
			}
		}
	}
	cw.MouseDown().Attach(func(x, y int, button walk.MouseButton) {
		if button == walk.LeftButton {
			set(x)
		}
	})
	cw.MouseMove().Attach(func(x, y int, button walk.MouseButton) {
		if button == walk.LeftButton {
			set(x)
		}
	})
	return sl
}

func (sl *darkSlider) paint(canvas *walk.Canvas, _ walk.Rectangle) error {
	bounds := sl.ClientBounds()
	track := walk.Rectangle{X: bounds.X + 8, Y: bounds.Y + bounds.Height/2 - 3, Width: bounds.Width - 16, Height: 6}
	gb := brush(walk.RGB(0x55, 0x68, 0x6c))
	canvas.FillRoundedRectangle(gb, track, walk.Size{Width: 6, Height: 6})
	gb.Dispose()
	frac := 0.0
	if sl.max > sl.min {
		frac = float64(sl.value-sl.min) / float64(sl.max-sl.min)
	}
	filled := track
	filled.Width = int(float64(track.Width) * frac)
	yb := brush(colAccent)
	if filled.Width > 0 {
		canvas.FillRoundedRectangle(yb, filled, walk.Size{Width: 6, Height: 6})
	}
	knobX := track.X + filled.Width - 9
	canvas.FillEllipse(yb, walk.Rectangle{X: knobX, Y: bounds.Y + bounds.Height/2 - 9, Width: 18, Height: 18})
	yb.Dispose()
	return nil
}

func (sl *darkSlider) Value() int { return sl.value }

func (sl *darkSlider) SetValue(v int) {
	if v < sl.min {
		v = sl.min
	}
	if v > sl.max {
		v = sl.max
	}
	sl.value = v
	if sl.CustomWidget != nil {
		sl.Invalidate()
	}
}

// hueBar is the rainbow gradient strip from Color Settings; clicking
// picks a saturated color and reports it via onPick.
type hueBar struct {
	*walk.CustomWidget
	onPick func(r, g, b int)
}

func newHueBar(parent walk.Container, onPick func(r, g, b int)) *hueBar {
	h := &hueBar{onPick: onPick}
	cw, err := walk.NewCustomWidget(parent, 0, h.paint)
	if err != nil {
		return h
	}
	h.CustomWidget = cw
	cw.SetInvalidatesOnResize(true)
	cw.SetPaintMode(walk.PaintBuffered)
	cw.SetMinMaxSize(walk.Size{Width: 260, Height: 22}, walk.Size{Width: 520, Height: 22})
	cw.MouseDown().Attach(func(x, y int, button walk.MouseButton) {
		if button != walk.LeftButton || h.onPick == nil {
			return
		}
		b := cw.ClientBounds()
		if b.Width <= 0 {
			return
		}
		r, g, bl := hueToRGB(float64(x) / float64(b.Width))
		h.onPick(r, g, bl)
	})
	return h
}

func hueToRGB(frac float64) (int, int, int) {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	h := frac * 6
	i := int(h) % 6
	f := h - float64(int(h))
	q := int(255 * (1 - f))
	t := int(255 * f)
	switch i {
	case 0:
		return 255, t, 0
	case 1:
		return q, 255, 0
	case 2:
		return 0, 255, t
	case 3:
		return 0, q, 255
	case 4:
		return t, 0, 255
	default:
		return 255, 0, q
	}
}

func (h *hueBar) paint(canvas *walk.Canvas, _ walk.Rectangle) error {
	bounds := h.ClientBounds()
	steps := 60
	for i := 0; i < steps; i++ {
		r, g, b := hueToRGB(float64(i) / float64(steps))
		br := brush(walk.RGB(byte(r), byte(g), byte(b)))
		x := bounds.X + bounds.Width*i/steps
		w := bounds.Width/steps + 1
		canvas.FillRectangle(br, walk.Rectangle{X: x, Y: bounds.Y + 2, Width: w, Height: bounds.Height - 4})
		br.Dispose()
	}
	return nil
}

// Hover cleanup: this walk version has no MouseLeave event, so a light
// watcher clears the hover state once the cursor leaves the button.
// Without it the hover highlight stuck forever (felt un-smooth).
var (
	hoverMu      sync.Mutex
	hoverButtons []*darkButton
	hoverOnce    sync.Once
	hoverUser32  = syscall.NewLazyDLL("user32.dll")
	procCursor   = hoverUser32.NewProc("GetCursorPos")
	procToScreen = hoverUser32.NewProc("ClientToScreen")
	procInval    = hoverUser32.NewProc("InvalidateRect")
)

type winPoint struct{ X, Y int32 }

func registerHover(b *darkButton) {
	hoverMu.Lock()
	hoverButtons = append(hoverButtons, b)
	hoverMu.Unlock()
	hoverOnce.Do(func() { go hoverWatcher() })
}

func hoverWatcher() {
	for {
		time.Sleep(140 * time.Millisecond)
		hoverMu.Lock()
		btns := hoverButtons
		hoverButtons = nil
		hoverMu.Unlock()
		if len(btns) == 0 {
			continue
		}
		var cur winPoint
		procCursor.Call(uintptr(unsafe.Pointer(&cur)))
		for _, b := range btns {
			if b.CustomWidget == nil || !b.hover {
				continue
			}
			origin := winPoint{}
			procToScreen.Call(uintptr(b.Handle()), uintptr(unsafe.Pointer(&origin)))
			cb := b.ClientBounds()
			inside := cur.X >= origin.X && cur.Y >= origin.Y &&
				cur.X < origin.X+int32(cb.Width) && cur.Y < origin.Y+int32(cb.Height)
			if inside {
				registerHover(b) // keep watching while hovered
			} else {
				b.hover = false
				b.pressed = false
				procInval.Call(uintptr(b.Handle()), 0, 1)
			}
		}
	}
}
