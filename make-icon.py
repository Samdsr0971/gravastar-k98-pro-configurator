#!/usr/bin/env python3
"""Generate the original app icon (dark rounded square, neon keyboard/display).

Drawn from scratch with Pillow shapes only -- no vendor logo or assets.
Outputs app.ico (16/24/32/48/64/128/256) and app-icon.png (256 preview).
"""
from PIL import Image, ImageDraw, ImageFilter

S = 1024  # supersample canvas
NEON = (216, 255, 62, 255)      # neon yellow-green accent
NEON_DIM = (150, 200, 40, 255)
TEAL = (38, 64, 70, 255)
KEY = (196, 214, 218, 255)
KEY_DARK = (52, 74, 80, 255)


def lerp(a, b, t):
    return tuple(int(a[i] + (b[i] - a[i]) * t) for i in range(4))


def draw_icon(size):
    img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)

    # --- dark rounded-square background with vertical gradient ---
    top, bottom = (24, 38, 42, 255), (7, 13, 15, 255)
    grad = Image.new("RGBA", (S, S))
    gd = ImageDraw.Draw(grad)
    for y in range(S):
        gd.line([(0, y), (S, y)], fill=lerp(top, bottom, y / S))
    mask = Image.new("L", (S, S), 0)
    ImageDraw.Draw(mask).rounded_rectangle([8, 8, S - 8, S - 8], radius=210, fill=255)
    img.paste(grad, (0, 0), mask)
    d = ImageDraw.Draw(img)
    d.rounded_rectangle([14, 14, S - 14, S - 14], radius=204, outline=(70, 110, 112, 255), width=10)

    # --- glow layer for neon parts ---
    glow = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    gd = ImageDraw.Draw(glow)
    gd.rounded_rectangle([128, 300, 896, 760], radius=64, outline=NEON, width=34)
    img.alpha_composite(glow.filter(ImageFilter.GaussianBlur(26)))
    d = ImageDraw.Draw(img)

    # --- keyboard body ---
    d.rounded_rectangle([128, 300, 896, 760], radius=64, fill=(16, 26, 29, 255),
                        outline=NEON, width=26)

    # --- TFT display strip (top of keyboard) with a little waveform ---
    d.rounded_rectangle([176, 348, 640, 448], radius=26, fill=(6, 18, 20, 255),
                        outline=TEAL, width=8)
    wave = [(210, 398), (280, 398), (315, 362), (355, 430), (395, 398),
            (470, 398), (505, 370), (540, 422), (575, 398), (610, 398)]
    d.line(wave, fill=NEON, width=16, joint="curve")

    # --- knob (top right) ---
    d.ellipse([688, 340, 848, 500], fill=KEY_DARK, outline=NEON, width=18)
    d.ellipse([744, 396, 792, 444], fill=NEON)
    d.line([(768, 352), (768, 392)], fill=NEON, width=16)

    # --- key grid: two rows of keys ---
    def key(x, y, w, h, fill):
        d.rounded_rectangle([x, y, x + w, y + h], radius=18, fill=fill)

    for row, y in enumerate((492, 584)):
        x = 176
        for col in range(6):
            fill = NEON if (row == 0 and col == 0) else KEY
            key(x, y, 92, 68, fill)
            x += 112
    # bottom row: two side keys + neon spacebar
    key(176, 676, 92, 56, KEY)
    key(280, 676, 92, 56, KEY)
    key(384, 676, 348, 56, NEON)
    key(744, 676, 104, 56, KEY)

    # --- side light bar under keyboard ---
    d.rounded_rectangle([220, 812, 804, 848], radius=18, fill=NEON_DIM)

    return img.resize((size, size), Image.LANCZOS)


def main():
    sizes = [16, 24, 32, 48, 64, 128, 256]
    imgs = [draw_icon(s) for s in sizes]
    imgs[-1].save("app-icon.png")
    imgs[-1].save("app.ico", format="ICO",
                  sizes=[(s, s) for s in sizes],
                  append_images=imgs[:-1])
    print("wrote app.ico and app-icon.png")


if __name__ == "__main__":
    main()
