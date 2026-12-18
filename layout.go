package main

// K98 Pro key layout in visual order with the device's real key IDs
// (from the public site layout: main cluster first Esc=1..Fn=72, then
// arrows/numpad/nav INS=98, DEL=99, PGUP=102, PGDN=103, END=101).
// IDs are NOT visual-sequential: e.g. S=44, D=45, INS=98. Using visual
// order scrambled every legend and remapped the wrong physical key.
type layoutKey struct {
	ID    int
	Label string
	Usage uint32 // default HID usage / keycode value
	Units float64
	Row   int
}

var layoutRows = []struct {
	labels []string
	ids    []int
	usages []uint32
	units  []float64
}{
	{[]string{"Esc", "F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12", "INS"},
		[]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 98},
		[]uint32{0x29, 0x3a, 0x3b, 0x3c, 0x3d, 0x3e, 0x3f, 0x40, 0x41, 0x42, 0x43, 0x44, 0x45, 0x49}, nil},
	{[]string{"~", "1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "-", "=", "Bksp", "DEL", "Num", "/", "*", "-"},
		[]int{14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 99, 78, 79, 80, 81},
		[]uint32{0x35, 0x1e, 0x1f, 0x20, 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x2d, 0x2e, 0x2a, 0x4c, 0x53, 0x54, 0x55, 0x56},
		[]float64{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 1, 1, 1, 1, 1}},
	{[]string{"Tab", "Q", "W", "E", "R", "T", "Y", "U", "I", "O", "P", "[", "]", "\\", "PGUP", "7", "8", "9", "+"},
		[]int{28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 102, 92, 93, 94, 82},
		[]uint32{0x2b, 0x14, 0x1a, 0x08, 0x15, 0x17, 0x1c, 0x18, 0x0c, 0x12, 0x13, 0x2f, 0x30, 0x31, 0x4b, 0x5f, 0x60, 0x61, 0x57},
		[]float64{1.5, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1.5, 1, 1, 1, 1, 1}},
	{[]string{"Caps", "A", "S", "D", "F", "G", "H", "J", "K", "L", ";", "'", "Enter", "PGDN", "4", "5", "6"},
		[]int{42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 103, 89, 90, 91},
		[]uint32{0x39, 0x04, 0x16, 0x07, 0x09, 0x0a, 0x0b, 0x0d, 0x0e, 0x0f, 0x33, 0x34, 0x28, 0x4e, 0x5c, 0x5d, 0x5e},
		[]float64{1.75, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2.25, 1, 1, 1, 1}},
	{[]string{"Shift", "Z", "X", "C", "V", "B", "N", "M", ",", ".", "/", "Shift", "↑", "END", "1", "2", "3", "Ent"},
		[]int{55, 56, 57, 58, 59, 60, 61, 62, 63, 64, 65, 66, 74, 101, 86, 87, 88, 83},
		[]uint32{0x20000, 0x1d, 0x1b, 0x06, 0x19, 0x05, 0x11, 0x10, 0x36, 0x37, 0x38, 0x200000, 0x52, 0x4d, 0x59, 0x5a, 0x5b, 0x58},
		[]float64{2.25, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1.75, 1, 1, 1, 1, 1, 1}},
	{[]string{"Ctrl", "Win", "Alt", "Space", "Alt", "Fn", "←", "↓", "→", "0", "."},
		[]int{67, 68, 69, 70, 71, 72, 76, 75, 77, 85, 84},
		[]uint32{0x10000, 0x80000, 0x40000, 0x2c, 0x400000, 0x0d000000, 0x50, 0x51, 0x4f, 0x62, 0x63},
		[]float64{1.25, 1.25, 1.25, 6.25, 1, 1, 1, 1, 1, 2, 1}},
}

var layoutKeys []layoutKey
var layoutByID = map[int]layoutKey{}

func init() {
	for r, row := range layoutRows {
		for i, label := range row.labels {
			units := 1.0
			if row.units != nil {
				units = row.units[i]
			}
			k := layoutKey{ID: row.ids[i], Label: label, Usage: row.usages[i], Units: units, Row: r}
			layoutKeys = append(layoutKeys, k)
			layoutByID[k.ID] = k
		}
	}
}

// Remap palette actions by category (original-site tabs). Values are
// ByteTech keycode u32s: basic = HID usage; combos = modifier byte in
// bits 8..15 style encoding seen in the public catalog (Ctrl+C=0x00010600);
// media = 0x020000xx consumer usage; mouse = 0x0101xxxx-ish catalog values.
type paletteAction struct {
	Name  string
	Value uint32
}

var paletteCategories = []string{"Basic", "Controls", "Lighting", "Mouse", "Macro", "Combos"}

func basicPalette() []paletteAction {
	var out []paletteAction
	for _, k := range layoutKeys {
		out = append(out, paletteAction{k.Label, k.Usage})
	}
	out = append(out,
		paletteAction{"PRTSC", 0x46}, paletteAction{"LOCK", 0x47}, paletteAction{"PAUSE", 0x48},
		paletteAction{"HOME", 0x4a}, paletteAction{"Fn", 0x0d000000}, paletteAction{"Fn1", 0x0d010000},
		paletteAction{"Disabled", 0})
	return out
}

var paletteByCategory = map[string][]paletteAction{
	// Site Controls row order (icon tiles): Fn, Fn1, volume, brightness,
	// media transport, mute, music/mail/calc/computer/browser/search.
	// Values are consumer usages in the 0x020000xx catalog encoding;
	// Fn/Fn1 use the same special values as the Basic palette.
	"Controls": {
		{"Fn", 0x0d000000}, {"Fn1", 0x0d010000},
		{"Volume Up", 0x020000e9}, {"Volume Down", 0x020000ea},
		{"Brightness Up", 0x0200006f}, {"Brightness Down", 0x02000070},
		{"Previous Song", 0x020000b6}, {"Next Song", 0x020000b5},
		{"Pause", 0x020000b1}, {"Play", 0x020000b0},
		{"Mute", 0x020000e2}, {"Music", 0x02000183},
		{"Email", 0x0200018a}, {"Calculator", 0x02000192},
		{"My Computer", 0x02000194}, {"Browser", 0x02000223},
		{"Search", 0x02000221},
	},
	"Lighting": {
		{"Lighting On/Off", 0}, {"Brightness Up", 0}, {"Brightness Down", 0},
		{"Effect Next", 0}, {"Speed Up", 0}, {"Speed Down", 0},
	},
	"Mouse": {
		{"Left Button", 0x01010100}, {"Right Button", 0x01020100}, {"Middle Button", 0x01030100},
		{"Forward", 0x01050100}, {"Back", 0x01040100},
	},
	"Combos": {
		{"Ctrl + C", 0x00010600}, {"Ctrl + V", 0x00011900}, {"Ctrl + X", 0x00011b00},
		{"Ctrl + Z", 0x00011d00}, {"Ctrl + A", 0x00010400}, {"Ctrl + S", 0x00011600},
		{"Alt + Tab", 0x00042b00}, {"Alt + F4", 0x00043d00}, {"Win + D", 0x00080700},
		{"Win + E", 0x00080800}, {"Win + L", 0x00080f00}, {"Ctrl + Shift + Esc", 0x00032900},
		{"Ctrl + >", 0x00013700}, {"Ctrl + ;", 0x00013300}, {"Ctrl + Tab", 0x00012b00},
		{"Ctrl + Shift + Tab", 0x00032b00}, {"Win + A", 0x00080400}, {"Win + I", 0x00080c00},
		{"Win + Tab", 0x00082b00}, {"Alt + Enter", 0x00042800}, {"Win + Shift + S", 0x000a1600},
		{"Ctrl + F", 0x00010900}, {"Ctrl + P", 0x00011300}, {"Ctrl + W", 0x00011a00},
	},
}
