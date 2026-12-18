#!/usr/bin/env python3
"""Approximate renders of piglet's screens after the TUI polish.

These are NOT captures of the app: the Go code could not be compiled where they were
made. Each screen is laid out by hand from the rules in the changed Go code
(frontend/dialog, ctxwindow, agents, sidebar, layout, pig-question) and drawn with
the default dark theme's colours, at 120x40 cells.
"""

import sys
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

W, H = 120, 40
FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"
FONT_B = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf"


def hx(s):
    s = s.lstrip("#")
    return tuple(int(s[i:i + 2], 16) for i in (0, 2, 4))


BG = hx("24232c")
C = {
    "text": hx("e2e0e8"), "muted": hx("b9b7c4"), "subtle": hx("9693a3"), "most": hx("8f8c9e"),
    "primary": hx("a798d7"), "secondary": hx("8b87a1"), "sep": hx("56546a"), "selbg": hx("3b3750"),
    "selfg": hx("ffffff"), "success": hx("7bc48a"), "warning": hx("e0b34f"), "info": hx("8ab4f8"),
    "error": hx("e57373"), "free": hx("4a4858"),
}


def mix(a, b, t):
    return tuple(round(x + (y - x) * t) for x, y in zip(a, b))


class Screen:
    def __init__(self, w=W, h=H):
        self.w, self.h = w, h
        self.cells = [[(" ", C["text"], None, False) for _ in range(w)] for _ in range(h)]

    def put(self, x, y, text, fg="text", bg=None, bold=False):
        if not 0 <= y < self.h:
            return x
        fgc = C[fg] if isinstance(fg, str) else fg
        bgc = C[bg] if isinstance(bg, str) else bg
        for ch in text:
            if 0 <= x < self.w:
                self.cells[y][x] = (ch, fgc, bgc, bold)
            x += 1
        return x

    def fill(self, x, y, w, bg):
        for i in range(w):
            ch, fg, _, b = self.cells[y][x + i]
            self.cells[y][x + i] = (ch, fg, C[bg], b)

    def clear(self, x, y, w, h):
        for j in range(h):
            for i in range(w):
                self.cells[y + j][x + i] = (" ", C["text"], None, False)

    def png(self, path, note):
        size = 16
        font, bold = ImageFont.truetype(FONT, size), ImageFont.truetype(FONT_B, size)
        cw, ch = round(font.getlength("M")), round(size * 1.3)
        pad, band = cw * 2, 34
        img = Image.new("RGB", (self.w * cw + 2 * pad, self.h * ch + 2 * pad + band), BG)
        d = ImageDraw.Draw(img)
        d.rectangle([0, 0, img.width, band], fill=hx("3d3a1e"))
        d.text((pad, 8), note, font=font, fill=C["warning"])
        for y, row in enumerate(self.cells):
            for x, (c, fg, bg, b) in enumerate(row):
                x0, y0 = pad + x * cw, band + pad + y * ch
                if bg:
                    d.rectangle([x0, y0, x0 + cw - 1, y0 + ch - 1], fill=bg)
                if c == "█":
                    d.rectangle([x0, y0 + 1, x0 + cw - 2, y0 + ch - 2], fill=fg)
                elif c == "▀":
                    d.rectangle([x0, y0, x0 + cw - 1, y0 + ch // 2 - 1], fill=fg)
                elif c == "▄":
                    d.rectangle([x0, y0 + ch // 2, x0 + cw - 1, y0 + ch - 1], fill=fg)
                elif c != " ":
                    d.text((x0, y0 + (ch - size) // 2 - 1), c, font=bold if b else font, fill=fg)
        img.save(path)


NOTE = "Renderização aproximada a partir do código novo, não é captura do app (o Go não compilou aqui)"


# ---- shared pieces -------------------------------------------------------------------------------------------------

def frame(s, x, y, w, h, title=None, meta=None):
    """dialog.Render: rounded border in primary; title row ' Title ╱╱╱ meta ' and a blank row."""
    inner = w - 2
    s.clear(x, y, w, h)
    s.put(x, y, "╭" + "─" * inner + "╮", "primary")
    for j in range(1, h - 1):
        s.put(x, y + j, "│", "primary")
        s.put(x + w - 1, y + j, "│", "primary")
    s.put(x, y + h - 1, "╰" + "─" * inner + "╯", "primary")
    if title:
        room = inner - 2
        gap = 1 if meta else 0
        fill = room - (len(meta) if meta else 0) - gap
        cx = s.put(x + 2, y + 1, title, "primary")
        hatch = fill - len(title) - 1
        cx += 1
        for i in range(hatch):
            s.put(cx + i, y + 1, "╱", mix(C["primary"], C["secondary"], i / max(hatch, 1)))
        if meta:
            s.put(x + 2 + fill + gap, y + 1, meta, "subtle")
    return x + 1, y + (3 if title else 1)


def help_row(s, x, y, hints):
    for i, (key, desc) in enumerate(hints):
        if i:
            x = s.put(x, y, " • ", "most")
        x = s.put(x, y, key, "muted", bold=True)
        x = s.put(x, y, " " + desc, "most")


def section(s, x, y, title, width, right=None):
    """dialog.SectionHeader: 'Title ───', optional labels at the rule's end."""
    cx = s.put(x, y, title + " ", "muted", bold=True)
    rule = width - len(title) - 1 - (len(right) + 1 if right else 0)
    cx = s.put(cx, y, "─" * rule, "sep")
    if right:
        s.put(cx + 1, y, right, "most")


def leader(s, x, y, label, value, width, lfg="text", vfg="text"):
    """dialog.ValueLines: 'Label ····· value', a space on both sides of the dots."""
    dots = width - len(label) - len(value) - 2
    cx = s.put(x, y, label, lfg)
    cx = s.put(cx + 1, y, "·" * dots, "sep")
    s.put(cx + 1, y, value, vfg)


def chat(s, x, y, w, blocks):
    for kind, lines in blocks:
        if kind == "gap":
            y += 1
            continue
        if kind == "meta":
            s.put(x + 2, y, lines[0], "most")
            y += 2
            continue
        for i, line in enumerate(lines):
            s.put(x, y, "│", "sep" if kind != "user" else "primary")
            s.put(x + 2, y, line[:w - 2], "muted" if i == 0 else ("text" if kind == "user" else "subtle"))
            y += 1
        y += 1
    return y


CHAT = [
    ("user", ["User", "todo plan the work"]),
    ("think", ["Thought for <1s", "Calling todo."]),
    ("tool", ["✓ To-Do 0/2 · Doing first task", "", "  ⋯ Doing first task", "  ● Second task"]),
    ("asst", ["Assistant", "Done with tool. Two tasks are on the list."]),
    ("meta", ["◇ mock-1 via mock in <1s · 12 tok/s · in 400 · out 5 · cache 60%"]),
    ("user", ["User", "ask which approach"]),
    ("think", ["Thought for <1s", "Calling ask."]),
]


def logo(s, x, y):
    letters = [("█▀▀▀▄", "█▀▀▀ ", "▀    "), ("▀█▀", " █ ", "▀▀▀"), ("▄▀▀▀▀", "█  ▀█", " ▀▀▀▀")]
    rows = [" ".join(l[i] for l in letters) for i in range(3)]
    s.put(x + len(rows[0]) - 5, y, "1.9.0", "subtle")
    for i, row in enumerate(rows):
        for j, ch in enumerate(row):
            s.put(x + j, y + 1 + i, ch, mix(C["primary"], C["secondary"], j / len(row)))


def sidebar(s, x, y, w):
    logo(s, x, y)
    y += 5
    s.put(x, y, "/tmp/truffle-mock-3J8Ef8/work", "muted")
    y += 2
    s.put(x, y, "CONTEXT", "primary", bold=True)
    s.put(x + w - 9, y, "2%", "text", bold=True)
    s.put(x + w - 6, y, "3k/128k", "subtle")
    y += 1
    s.put(x, y, "█", "primary")
    s.put(x + 1, y, "░" * (w - 1), "sep")
    y += 1
    s.put(x, y, "Prune saved 0", "subtle")
    y += 2
    s.put(x, y, "▸ SPEED", "primary", bold=True)
    s.put(x + 20, y, "▸ CACHE", "primary", bold=True)
    s.put(x, y + 1, "12 tok/s", "muted")
    s.put(x + 20, y + 1, "60% hit", "muted")
    y += 3
    s.put(x, y, "$0.00", "muted")
    y += 2

    def empty(title, note):
        nonlocal y
        cx = s.put(x, y, "▸ " + title + " ", "subtle")
        rule = w - len(title) - 2 - 1 - len(note) - 1
        cx = s.put(cx, y, "─" * rule, "sep")
        s.put(cx + 1, y, note, "most")
        y += 2

    empty("LSPs", "no servers")
    empty("MCPs", "no servers")
    empty("Skills", "no skills")
    cx = s.put(x, y, "▾ Agents ", "subtle")
    s.put(cx, y, "─" * (w - 9), "sep")
    s.put(x, y + 2, "Mode", "subtle")
    s.put(x + 6, y + 2, "default", "text")
    y += 4
    cx = s.put(x, y, "▾ To-do ", "subtle")
    s.put(cx, y, "─" * (w - 8), "sep")
    s.put(x, y + 2, "⋯ Doing first task", "warning")
    s.put(x, y + 3, "● Second task", "subtle")


def base(editor=True):
    """The sidebar layout at 120x40: chat x=1..77, editor rows 34..37, sidebar from x=80, help on row 39."""
    s = Screen()
    chat(s, 1, 1, 76, CHAT)
    sidebar(s, 80, 1, 38)
    if editor:
        s.put(1, 34, "▌", "primary")
        s.put(3, 34, "Ready for instructions", "most")
    help_row(s, 1, 39, [("enter", "send"), ("ctrl+j", "newline"), ("ctrl+p", "commands"), ("?", "keys")])
    s.put(58, 39, "mock · Mock Model · Medium", "subtle")
    return s


# ---- screens -------------------------------------------------------------------------------------------------------

def questions():
    """A docked overlay takes the editor's place, framed at the editor's full width (dialog.Docked)."""
    s = base(editor=False)
    body = 13
    h = body + 2
    x, y, w = 1, 38 - h, 77
    s.clear(1, y - 1, 77, h + 1)
    frame(s, x, y, w, h)
    ix = x + 1
    cy = y + 1
    cx = s.put(ix + 2, cy, "Questions ", "primary")
    for i in range(w - 2 - 2 - 10 - 1):
        s.put(cx + i, cy, "╱", mix(C["primary"], C["secondary"], i / 60))
    s.put(ix + 2, cy + 2, " Choice ", "selfg", "selbg", bold=True)
    s.put(ix + 2, cy + 4, "Pick one?", "text", bold=True)
    s.put(ix + 2, cy + 6, "▸ ○ Alpha", "primary")
    s.put(ix + 6, cy + 7, "first option", "subtle")
    s.put(ix + 4, cy + 8, "○ Beta", "text")
    s.put(ix + 6, cy + 9, "second option", "subtle")
    s.put(ix + 4, cy + 10, "○ Type something…", "text")
    help_row(s, ix + 2, cy + 12, [("↑/↓", "move"), ("enter", "choose"), ("esc", "dismiss")])
    return s


def context():
    s = base()
    w, h, x = 73, 32, 3
    y = (H - h) // 2
    ix, iy = frame(s, x, y, w, h, "Context", "mock-1")
    text = 68
    tx = ix + 1
    rows = []

    used, window = 2807, 128000
    rows.append(("head",))
    cats = [("system", "System Prompt", 887, "primary", []),
            ("builtin", "Built-in tools", 520, "success", [("edit", 277), ("read", 153), ("write", 90)]),
            ("custom", "Extension tools", 1400, "warning",
             [("agent", 680), ("ask", 313), ("todo", 182), ("bash", 139), ("goal", 101)]),
            ("buffer", "Auto-compact buffer", 16000, "subtle", [])]
    free = window - used - 16000

    def short(n):
        return f"{n / 1000:.1f}k".replace(".0k", "k") if n >= 1000 else str(n)

    def pct(n):
        p = n * 100 / window
        return "<1%" if 0 < p < 1 else f"{round(p)}%"

    # grid: 3 rows of 68 cells, categories then free space, the buffer last
    cells = text * 3
    per = window / cells
    seq = []
    for cid, _, tok, col, _ in cats[:3]:
        seq += [col] * max(1, round(tok / per))
    nbuf = round(16000 / per)
    seq += ["free"] * (cells - len(seq) - nbuf) + ["subtle"] * nbuf

    yy = iy
    s.put(tx, yy, short(used), "text", bold=True)
    s.put(tx + len(short(used)), yy, f" of {short(window)} tokens used", "muted")
    s.put(tx + text - 2, yy, pct(used), "text", bold=True)
    yy += 1
    for r in range(3):
        for c in range(text):
            s.put(tx + c, yy, "█", seq[r * text + c])
        yy += 1
    s.put(tx, yy, f"One cell is about {round(per)} tokens", "most")
    yy += 2
    section(s, tx, yy, "Usage", text, f"{'tokens':>7}{'%':>6}")
    yy += 1

    def row(swatch, label, tok, focused=False, child=False):
        nonlocal yy
        right = f"{short(tok):>7}"
        p = f"{pct(tok):>6}"
        if child:
            left, lx, room = "    " + label, tx, text
        else:
            s.put(tx, yy, "█", swatch)
            left, lx, room = label, tx + 2, text - 2
        rroom = room - 13
        dots = rroom - len(left) - 1
        if focused:
            line = left + " " + "·" * dots + right + p
            s.put(lx, yy, line, "selfg", "selbg")
        else:
            s.put(lx, yy, left, "most" if child else "text")
            s.put(lx + len(left) + 1, yy, "·" * dots, "sep")
            s.put(lx + rroom, yy, right, "most" if child else "subtle")
            s.put(lx + rroom + 7, yy, p, "most")
        yy += 1

    for i, (cid, label, tok, col, kids) in enumerate(cats):
        row(col, label, tok, focused=i == 0)
        for k, t in kids:
            row(None, k, t, child=True)
    row("free", "Free space", free)
    yy += 1
    section(s, tx, yy, "Pruning", text)
    yy += 1
    for label, value in [("Status", "on"), ("Saved", "0 tokens over 6 requests"),
                         ("Last", "0 tokens left out of the last request"), ("Pending", "0 results, 0 tokens")]:
        leader(s, tx, yy, label, value, text)
        yy += 1
    # scrollbar: one more row (Cache) is below
    for j in range(iy, y + h - 3):
        if j < y + h - 4:
            s.put(x + w - 2, j, "┃", "secondary")
    help_row(s, tx, y + h - 2, [("esc", "close"), ("↑/↓", "choose"), ("enter", "preview"), ("c", "copy"),
                                ("w", "window/content %")])
    return s


def commands():
    s = base()
    groups = [("Model", [("Switch Model", "ctrl+l"), ("Reasoning Effort", ""), ("Next Model", ""),
                         ("Previous Model", "")]),
              ("Context & pruning", [("Context", "ctrl+shift+c"), ("Pruning", ""), ("Prune Now", "/prune now"),
                                     ("Prune On", "/prune on"), ("Prune Off", "/prune off"),
                                     ("Pruned Results", "ctrl+shift+r")]),
              ("Agents", [("Agents", "ctrl+shift+a"), ("Switch Mode", "/agent")]),
              ("Session", [("Sessions", "ctrl+shift+j"), ("To-Do List", "ctrl+shift+t"), ("Cost", "/cost")])]
    lines = sum(1 + len(g[1]) for g in groups)
    w, h, x = 73, 0, 3
    h = 2 + 2 + 2 + lines + 2
    y = (H - h) // 2
    ix, iy = frame(s, x, y, w, h, "Commands", "62%")
    inner = w - 2
    s.put(ix + 1, iy, ">", "primary")
    s.put(ix + 3, iy, " ", "text", "text")
    s.put(ix + 4, iy, "Type to filter", "most")
    yy = iy + 2
    first = True
    for g, items in groups:
        section(s, ix + 1, yy, g, inner - 2)
        yy += 1
        for title, detail in items:
            if first:
                line = " ▸ " + title
                line += " " * (inner - len(line) - len(detail) - 1) + detail + " "
                s.put(ix, yy, line, "selfg", "selbg")
                first = False
            else:
                s.put(ix + 3, yy, title, "text")
                s.put(ix + inner - 1 - len(detail), yy, detail, "most")
            yy += 1
    help_row(s, ix + 1, y + h - 2, [("↑/↓", "choose"), ("enter", "run"), ("esc", "close")])
    return s


def agents():
    s = base()
    modes = [("explore", "subagent", "Fast read-only search of the codebase. Answers where things are."),
             ("general", "subagent", "General subagent for multi-step tasks such as research."),
             ("investigate", "primary", "Works one hard problem through: reproduce, narrow, fix."),
             ("orchestrate", "primary", "Coordinates subagents: splits the work, runs them in parallel."),
             ("plan", "primary", "Plans without changing files. Edits are denied."),
             ("research", "subagent", "Investigates a question across the code, docs and the web."),
             ("review", "subagent", "Read-only review of a diff, branch or files.")]
    w, x = 73, 3
    h = 2 + 2 + 3 + 1 + 1 + len(modes) + 2
    y = (H - h) // 2
    ix, iy = frame(s, x, y, w, h, "Agents", "mode default")
    inner = w - 2
    text = inner - 2
    tx = ix + 1
    section(s, tx, iy, "Subagents", text)
    s.put(tx, iy + 1, "No subagents yet. The agent tool starts one, or mention a subagent", "subtle")
    s.put(tx, iy + 2, "mode with @ in the prompt.", "subtle")
    yy = iy + 4
    section(s, tx, yy, "Agents", text)
    yy += 1
    room = text - 2
    name_w = min(max(len(m[0]) for m in modes), max(8, room // 4))
    role_w = min(max(len(m[1]) for m in modes), max(8, room // 4))
    for i, (name, role, desc) in enumerate(modes):
        active = " active" if name == "orchestrate" else ""
        droom = room - name_w - 1 - role_w - 1 - len(active)
        d = desc if len(desc) <= droom else desc[:droom - 1] + "…"
        if i == 0:
            line = "▸ " + name.ljust(name_w) + " " + role.ljust(role_w) + " " + d
            s.put(tx, yy, line.ljust(text), "selfg", "selbg")
        else:
            cx = s.put(tx + 2, yy, name.ljust(name_w) + " ", "text")
            cx = s.put(cx, yy, role.ljust(role_w) + " ", "subtle")
            s.put(cx, yy, d.ljust(droom) if active else d, "subtle")
            if active:
                s.put(tx + text - len(active) + 1, yy, active.strip(), "success")
        yy += 1
    help_row(s, tx, y + h - 2, [("↑/↓", "choose"), ("enter", "open"), ("esc", "close")])
    return s


def sessions():
    s = base()
    items = [("read the README file", "now", True), ("plan the pruning work", "2h ago", False),
             ("fix the agents table alignment", "yesterday", False), ("investigate the slow startup", "3d ago", False)]
    w, x = 73, 3
    h = 2 + 2 + 2 + 1 + len(items) + 2
    y = (H - h) // 2
    ix, iy = frame(s, x, y, w, h, "Sessions")
    inner = w - 2
    s.put(ix + 1, iy, ">", "primary")
    s.put(ix + 3, iy, " ", "text", "text")
    s.put(ix + 4, iy, "Type to filter", "most")
    yy = iy + 2
    s.put(ix + 5, yy, "New session", "text")
    yy += 1
    for i, (title, when, current) in enumerate(items):
        if i == 0:
            line = " ▸ ● " + title
            line += " " * (inner - len(line) - len(when) - 1) + when + " "
            s.put(ix, yy, line, "selfg", "selbg")
        else:
            s.put(ix + 5, yy, title, "text")
            s.put(ix + inner - 1 - len(when), yy, when, "most")
        yy += 1
    help_row(s, ix + 1, y + h - 2, [("enter", "choose"), ("r", "rename"), ("d", "delete"), ("esc", "close")])
    return s


def sidebar_screen():
    s = base()
    return s


def composer():
    """layout.ComputeComposer at 120x40: column of 100 centred, no sidebar, no header, framed editor."""
    s = Screen()
    col, left = 100, 1 + (118 - 100) // 2
    frame_h = 4 + 2
    cy = 38 - frame_h
    chat(s, left, 1, col - 1, CHAT + [("tool", ["✓ Ask · Which approach?", "", "  Alpha"]),
                                      ("asst", ["Assistant", "Going with Alpha, as you picked."]),
                                      ("meta", ["◇ mock-1 via mock in 1s · 12 tok/s · in 400 · out 20 · cache 60%"])])
    # composer frame
    s.put(left, cy, "╭─ ", "sep")
    cx = s.put(left + 3, cy, "PIG", "primary", bold=True)
    details = "~/work • 2%"
    fill = col - 6 - 3 - 3 + 1 - len(details)
    cx = s.put(cx + 1, cy, "╱" * fill, "sep")
    s.put(cx + 1, cy, "~/work", "muted")
    s.put(cx + 7, cy, " • ", "subtle")
    s.put(cx + 10, cy, "2%", "subtle")
    s.put(left + col - 3, cy, " ─╮", "sep")
    for j in range(1, frame_h - 1):
        s.put(left, cy + j, "│", "sep")
        s.put(left + col - 1, cy + j, "│", "sep")
    s.put(left, cy + frame_h - 1, "╰" + "─" * (col - 2) + "╯", "sep")
    s.put(left + 2, cy + 1, "▌", "primary")
    s.put(left + 4, cy + 1, "Ready for instructions", "most")
    help_row(s, 1, 39, [("enter", "send"), ("ctrl+j", "newline"), ("ctrl+p", "commands"), ("?", "keys")])
    s.put(84, 39, "mock · Mock Model · Medium", "subtle")
    return s


SCREENS = {
    "01-questions": (questions, "Questions na largura toda do editor"),
    "02-context": (context, "Context refeito"),
    "03-commands": (commands, "Commands com seções e atalhos"),
    "04-agents": (agents, "Agents com colunas alinhadas"),
    "05-sessions": (sessions, "Sessions com gutter fixo"),
    "06-sidebar-vazia": (sidebar_screen, "Sidebar: seções vazias em uma linha"),
    "07-layout-composer": (composer, "Layout composer, sem sidebar"),
}


def main():
    out = Path(sys.argv[1] if len(sys.argv) > 1 else "screens")
    out.mkdir(parents=True, exist_ok=True)
    for name, (fn, label) in SCREENS.items():
        fn().png(out / f"{name}.png", f"{label} · {NOTE}")
        print(out / f"{name}.png")


if __name__ == "__main__":
    main()
