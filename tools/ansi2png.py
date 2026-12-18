#!/usr/bin/env python3
"""ansi2png: render terminal output with ANSI colours to a PNG.

Reads a piglet golden file (frontend/testdata/golden/*.golden) or a capture from
`tmux capture-pane -e -p` and draws it as a terminal would, cell by cell.

Usage:
    python3 ansi2png.py INPUT.golden [OUTPUT.png] [--font PATH] [--size 16]
                        [--bg '#1e1e2e'] [--fg '#cdd6f4'] [--cols N]

Needs Pillow (`pip install pillow`) and a monospace TTF font. The default font is
DejaVu Sans Mono when it is installed; pass --font for another one (JetBrains Mono,
the font you use in your terminal, and so on).

Understood escape codes: SGR colours (16, 256 and 24-bit, fore and back), bold,
faint, italic, underline, reverse, their resets, and cursor column moves
(ESC[nG), which piglet uses to place segments of a row. Anything else is skipped.
"""

import argparse
import re
import sys
import unicodedata
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

CSI = re.compile(r"\x1b\[([0-9;:?]*)([A-Za-z])|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)")

BASE16 = [
    (0x1E, 0x1E, 0x2E), (0xF3, 0x8B, 0xA8), (0xA6, 0xE3, 0xA1), (0xF9, 0xE2, 0xAF),
    (0x89, 0xB4, 0xFA), (0xF5, 0xC2, 0xE7), (0x94, 0xE2, 0xD5), (0xBA, 0xC2, 0xDE),
    (0x58, 0x5B, 0x70), (0xF3, 0x8B, 0xA8), (0xA6, 0xE3, 0xA1), (0xF9, 0xE2, 0xAF),
    (0x89, 0xB4, 0xFA), (0xF5, 0xC2, 0xE7), (0x94, 0xE2, 0xD5), (0xA6, 0xAD, 0xC8),
]

FONT_CANDIDATES = [
    "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
    "/Library/Fonts/DejaVuSansMono.ttf",
    "/System/Library/Fonts/Menlo.ttc",
    "C:/Windows/Fonts/consola.ttf",
]


def xterm256(n):
    if n < 16:
        return BASE16[n]
    if n < 232:
        n -= 16
        steps = [0, 95, 135, 175, 215, 255]
        return steps[n // 36], steps[(n // 6) % 6], steps[n % 6]
    v = 8 + (n - 232) * 10
    return v, v, v


def hexcolour(s):
    s = s.lstrip("#")
    return tuple(int(s[i:i + 2], 16) for i in (0, 2, 4))


def cell_width(ch):
    if unicodedata.combining(ch):
        return 0
    return 2 if unicodedata.east_asian_width(ch) in ("W", "F") else 1


class Pen:
    def __init__(self):
        self.reset()

    def reset(self):
        self.fg = None
        self.bg = None
        self.bold = self.faint = self.italic = self.underline = self.reverse = False

    def sgr(self, params):
        nums = [int(p) if p.isdigit() else 0 for p in re.split(r"[;:]", params)] if params else [0]
        i = 0
        while i < len(nums):
            n = nums[i]
            if n == 0:
                self.reset()
            elif n == 1:
                self.bold = True
            elif n == 2:
                self.faint = True
            elif n == 3:
                self.italic = True
            elif n == 4:
                self.underline = True
            elif n == 7:
                self.reverse = True
            elif n == 22:
                self.bold = self.faint = False
            elif n == 23:
                self.italic = False
            elif n == 24:
                self.underline = False
            elif n == 27:
                self.reverse = False
            elif 30 <= n <= 37:
                self.fg = BASE16[n - 30]
            elif 90 <= n <= 97:
                self.fg = BASE16[n - 90 + 8]
            elif 40 <= n <= 47:
                self.bg = BASE16[n - 40]
            elif 100 <= n <= 107:
                self.bg = BASE16[n - 100 + 8]
            elif n == 39:
                self.fg = None
            elif n == 49:
                self.bg = None
            elif n in (38, 48) and i + 1 < len(nums):
                if nums[i + 1] == 2 and i + 4 < len(nums):
                    colour = tuple(nums[i + 2:i + 5])
                    i += 4
                elif nums[i + 1] == 5 and i + 2 < len(nums):
                    colour = xterm256(nums[i + 2])
                    i += 2
                else:
                    colour = None
                if n == 38:
                    self.fg = colour
                else:
                    self.bg = colour
            i += 1

    def snapshot(self):
        return (self.fg, self.bg, self.bold, self.faint, self.italic, self.underline, self.reverse)


def parse(text):
    """Returns rows of cells: (char, width, style snapshot)."""
    pen = Pen()
    rows = []
    for line in text.split("\n"):
        cells = {}
        col = 0
        pos = 0
        for m in CSI.finditer(line):
            for ch in line[pos:m.start()]:
                w = cell_width(ch)
                if w == 0:
                    continue
                cells[col] = (ch, w, pen.snapshot())
                for extra in range(1, w):
                    cells.pop(col + extra, None)
                col += w
            pos = m.end()
            if m.group(2) == "m":
                pen.sgr(m.group(1))
            elif m.group(2) == "G":
                col = max(0, int(m.group(1) or 1) - 1)
            elif m.group(2) == "C":
                col += int(m.group(1) or 1)
        for ch in line[pos:]:
            w = cell_width(ch)
            if w == 0:
                continue
            cells[col] = (ch, w, pen.snapshot())
            col += w
        rows.append(cells)
    while rows and not rows[-1]:
        rows.pop()
    return rows


def faded(c, bg):
    return tuple((a + b) // 2 for a, b in zip(c, bg))


def render(rows, out, font_path, size, bg, fg, cols):
    font = ImageFont.truetype(font_path, size)
    bold = font
    bold_path = font_path.replace(".ttf", "-Bold.ttf")
    if Path(bold_path).exists():
        bold = ImageFont.truetype(bold_path, size)
    left, top, right, bottom = font.getbbox("M")
    cw = round(font.getlength("M"))
    ch = round(size * 1.25)
    width = cols or max((max(r) + r[max(r)][1] for r in rows if r), default=1)
    pad = cw
    img = Image.new("RGB", (width * cw + 2 * pad, len(rows) * ch + 2 * pad), bg)
    draw = ImageDraw.Draw(img)
    for y, cells in enumerate(rows):
        for x, (char, w, st) in sorted(cells.items()):
            if cols and x >= cols:
                continue
            cfg, cbg, is_bold, is_faint, _, underline, reverse = st
            f, b = cfg or fg, cbg or bg
            if reverse:
                f, b = b, f
            if is_faint:
                f = faded(f, b)
            x0, y0 = pad + x * cw, pad + y * ch
            if b != bg:
                draw.rectangle([x0, y0, x0 + w * cw - 1, y0 + ch - 1], fill=b)
            if char != " ":
                draw.text((x0, y0 + (ch - size) // 2), char, font=bold if is_bold else font, fill=f)
            if underline:
                draw.line([x0, y0 + ch - 2, x0 + w * cw - 1, y0 + ch - 2], fill=f)
    img.save(out)


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("input")
    ap.add_argument("output", nargs="?")
    ap.add_argument("--font", default=next((p for p in FONT_CANDIDATES if Path(p).exists()), None))
    ap.add_argument("--size", type=int, default=16)
    ap.add_argument("--bg", default="#1e1e2e")
    ap.add_argument("--fg", default="#cdd6f4")
    ap.add_argument("--cols", type=int, default=0, help="crop or pad to this many columns")
    args = ap.parse_args()
    if not args.font:
        sys.exit("ansi2png: no monospace font found; pass --font /path/to/font.ttf")
    out = args.output or str(Path(args.input).with_suffix(".png"))
    text = Path(args.input).read_text(encoding="utf-8", errors="replace")
    render(parse(text), out, args.font, args.size, hexcolour(args.bg), hexcolour(args.fg), args.cols)
    print(out)


if __name__ == "__main__":
    main()
