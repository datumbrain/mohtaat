#!/usr/bin/env python3
"""Draw the app's overview screen as docs/images/overview.svg.

Usage: scripts/make-overview-svg.py

The README and the site show this instead of a screenshot: it stays sharp,
follows light and dark mode, and holds made-up findings rather than anyone's
Mac. Colours, icons and fonts are read from the frontend, so a change there
needs only a rerun. The fonts are embedded because an SVG used as an image may
not load anything.
"""
import base64
import os
import re
from xml.sax.saxutils import escape

root = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")
lib = os.path.join(root, "frontend/src/lib")


def read(*parts):
    with open(os.path.join(*parts), encoding="utf-8") as f:
        return f.read()


# --- From the frontend: colours, icons, fonts ---------------------------------

css = read(root, "frontend/src/style.css")
NAMES = ("paper", "card", "card-sunken", "rule", "rule-strong", "ink", "ink-soft", "ink-faint",
         "keep", "keep-bg", "copy", "copy-bg", "link", "danger")
light_css, dark_css = css.split("@media (prefers-color-scheme: dark)", 1)


def tokens(text):
    found = {n: re.search(rf"--{n}:\s*(#[0-9a-f]+)", text) for n in NAMES}
    missing = [n for n, m in found.items() if not m]
    if missing:
        raise SystemExit(f"style.css has no {', '.join(missing)}")
    return ";".join(f"--{n}:{m[1]}" for n, m in found.items())


icons_ts = read(lib, "checkIcons.ts")
check_list = read(lib, "CheckList.svelte")
RING = re.search(r'const ring = "([^"]+)"', icons_ts)[1]


def paths(body):
    return [RING if q is None or q == "" else q
            for q in (m[1] for m in re.finditer(r'"([^"]+)"|\bring\b', body))]


def named(name, text):
    m = re.search(rf"{name}(?::[^=]*)?\s*=\s*\[(.*?)\]", text, re.S)
    if not m:
        raise SystemExit(f"no {name}")
    return paths(m[1])


CHECK = {m[1]: paths(m[2]) for m in re.finditer(r"^  (\w+): \[(.*?)\],$", icons_ts, re.M)}
TITLE = dict(re.findall(r'^  (\w+): "([^"]+)",$', icons_ts, re.M))
HOME, LIVE = named("HOME_ICON", icons_ts), named("LIVE_ICON", icons_ts)
KEY, DISK, BELL, HELP = (named(f"{n}_ICON", check_list) for n in ("KEY", "DISK", "BELL", "HELP"))


def face(family, weight, file):
    with open(os.path.join(root, "frontend/src/assets/fonts", file), "rb") as f:
        data = base64.b64encode(f.read()).decode()
    return (f'@font-face{{font-family:"{family}";font-weight:{weight};'
            f'src:url(data:font/woff2;base64,{data}) format("woff2")}}')


FONTS = "".join((
    face("Work Sans", 400, "WorkSans-Regular-latin.woff2"),
    face("Work Sans", 500, "WorkSans-Medium-latin.woff2"),
    face("Work Sans", 600, "WorkSans-SemiBold-latin.woff2"),
    face("Instrument Serif", 400, "InstrumentSerif-Regular-latin.woff2"),
    face("Space Mono", 700, "SpaceMono-Bold-latin.woff2"),
))

# --- Drawing ------------------------------------------------------------------

out = []
add = out.append


def text(x, y, s, size=10, fill="ink-soft", cls="", end=False, raw=False):
    """y is the line's middle; the baseline sits about a third of the size below."""
    anchor = ' text-anchor="end"' if end else ""
    klass = f' class="{cls}"' if cls else ""
    add(f'<text x="{x}" y="{y + size * 0.35:.2f}" font-size="{size}" fill="var(--{fill})"{klass}{anchor}>'
        f'{s if raw else escape(s)}</text>')


def rect(x, y, w, h, r=6, fill="card", stroke="rule"):
    s = f' stroke="var(--{stroke})"' if stroke else ""
    add(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{r}" fill="var(--{fill})"{s}/>')


def line(x1, y1, x2, y2, color="rule"):
    add(f'<path d="M{x1} {y1}H{x2}" stroke="var(--{color})"/>' if y1 == y2
        else f'<path d="M{x1} {y1}V{y2}" stroke="var(--{color})"/>')


def icon(cx, cy, ds, color="ink-soft", size=12):
    k = size / 24
    add(f'<g transform="translate({cx - size / 2} {cy - size / 2}) scale({k})" fill="none" stroke="var(--{color})" '
        f'stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">'
        + "".join(f'<path d="{d}"/>' for d in ds) + "</g>")


def chevron(cx, cy):
    add(f'<path d="M{cx - 3.2} {cy - 1.6}l3.2 3.2 3.2-3.2" fill="none" stroke="var(--ink-soft)" '
        'stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round"/>')


def button(x, y, w, h, s, size=10, dark=False):
    rect(x, y, w, h, 5, "ink" if dark else "card", "ink" if dark else "rule-strong")
    text(x + w / 2, y + h / 2, s, size, "paper" if dark else "ink-soft", "mid", raw=True)


L, T, R, B = 44, 30, 956, 632  # the window

add(f'<rect x="{L}" y="{T}" width="{R - L}" height="{B - T}" rx="12" fill="var(--paper)" filter="url(#shadow)"/>')
add('<g clip-path="url(#window)">')

# Title bar
for x, c in ((64, "#ec6a5e"), (82, "#f4bf4f"), (100, "#61c554")):
    add(f'<circle cx="{x}" cy="49" r="5.5" fill="{c}"/>')
add('<rect x="120.5" y="44.5" width="11" height="9" rx="2" fill="none" stroke="var(--ink-soft)"/>'
    '<path d="M121 45h4v8h-4z" fill="var(--ink-soft)"/>')
add('<path d="M156 45.5l-3.5 3.5 3.5 3.5M174.500 45.5l3.500 3.500-3.500 3.500" fill="none" stroke="var(--rule-strong)" '
    'stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/>')

# Sidebar
line(225.5, 70, 225.5, B)
rect(54, 76, 161, 23, 5, "ink", None)
icon(70, 87.5, HOME, "paper")
text(86, 87.5, "Overview", 10, "paper", "med")
text(209, 87.5, "46", 8.5, "paper", "mono", end=True)
icon(70, 111.5, LIVE)
text(86, 111.5, "Live")
text(209, 111.5, "7", 8.5, "danger", "mono", end=True)
text(60, 139, "CHECKS", 7.5, "ink-faint", "mono label")

COUNTS = {"settings": 0, "network": 2, "unsigned": 0, "locations": 1, "launch": 1, "btm": 0, "cron": 0,
          "profiles": 0, "extensions": 2, "netconfig": 4, "ssh": 1, "shell": 3, "privacy": 32}
for i, (cid, n) in enumerate(COUNTS.items()):
    y = round(159.7 + 23.95 * i, 2)
    icon(70, y, CHECK[cid])
    text(86, y, TITLE[cid])
    if n:
        text(209, y, str(n), 8.5, "copy" if cid == "locations" else "ink", "mono", end=True)
    else:
        add(f'<path d="M200.500 {y + .3}l2.500 2.500 5-5.800" fill="none" stroke="var(--keep)" stroke-width="1.5" '
            'stroke-linecap="round" stroke-linejoin="round"/>')

line(L, 482.5, 225, 482.5)
text(60, 497, "PERMISSIONS", 7.5, "ink-faint", "mono label")
for y, ds, s in ((517, KEY, "Admin helper"), (540, DISK, "Full Disk Access"), (563, BELL, "Notifications")):
    icon(70, y, ds)
    text(86, y, s)
    rect(190, y - 6.5, 19, 13, 2.5, "keep-bg", None)
    text(199.5, y, "ON", 7, "keep", "mono mid")
line(L, 581.5, 225, 581.5)
icon(70, 606.5, HELP)
text(86, 606.5, "Setup guide")

# Heading
text(237, 88, "46 things worth a closer look", 26, "copy", "serif")
for y, s in ((111, "Mohtaat looked in 13 places where malware usually hides, such as"),
             (127, "programs that start on their own, open network connections and shell"),
             (143, "startup files. Nothing on your Mac was changed.")):
    text(237, y, s, 10.8)
add('<circle cx="239.500" cy="162.500" r="2.200" fill="var(--ink-faint)"/>')
text(246, 162.5, "Watching in the background · last checked just now", 9.6, "ink-faint")
button(815.5, 148.5, 69, 21, "Scan all")
button(891.5, 148.5, 49, 21, "Export")

# What was found, what to do
rect(237.5, 182.5, 346, 138)
rect(594.5, 182.5, 346, 138)
text(250, 201, "What was found", 15.5, "ink", "serif")
for y, s in ((221, "1 is a technique malware uses, but legitimate apps use too."),
             (239, "45 are minor notes, usually harmless.")):
    add(f'<circle cx="254" cy="{y}" r="1.700" fill="var(--ink-soft)"/>')
    text(264, y, s)
u = '<tspan class="link" fill="var(--ink)">{}</tspan>'.format
text(250, 260, f'Most are in {u("Privacy permissions")} (32), {u("Proxy, DNS &amp; hosts")} (4) and', raw=True)
text(250, 275, f'{u("Shell startup files")} (3).', raw=True)
text(607, 201, "What to do", 15.5, "ink", "serif")
b = '<tspan class="bold" fill="var(--ink)">{}</tspan>'.format
for n, y, lines in (("1.", 221, ["Open each item below. It says in plain words why it was", "flagged."]),
                    ("2.", 254, [f'If you recognise it, like an app you installed, press {b("I know this")}',
                                 f'{b("one")}. It drops off this list and stays off on the next scan.']),
                    ("3.", 287, ["If you don’t, search its name before deleting anything. A flag",
                                 "is a question, not a verdict."])):
    text(608, y, n)
    for j, s in enumerate(lines):
        text(620, y + 15 * j, s, raw=True)


def section(y, ds, title, note, note_fill, desc, note_x):
    rect(237.5, y, 703, 138 if y < 400 else 160)
    chevron(254, y + 18.5)
    rect(266, y + 9, 19, 19, 4, "card-sunken", None)
    icon(275.5, y + 18.5, ds, size=11)
    text(293, y + 18.5, title, 11.2, "ink", "bold")
    text(note_x, y + 18.5, note, 10, note_fill)
    text(929, y + 18.5, "just now", 9.6, "ink-faint", end=True)
    line(238, y + 36.5, 940, y + 36.5)
    text(250, y + 49, desc, 10, "ink-faint")


section(331.5, CHECK["locations"], "Processes in odd places", "1 to review", "copy",
        "Processes running from temp, shared or hidden folders.", 436)
add('<circle cx="253.500" cy="408" r="6" fill="var(--copy-bg)"/><circle cx="253.500" cy="408" r="3.600" fill="var(--copy)"/>')
text(266, 408, "updater", 11, "ink", "bold")
text(266, 426, "you · pid 18453", 9.8, "ink-faint")
text(910, 408, "Medium", 9.8, "copy", "med", end=True)
chevron(922, 408)
line(238, 442.5, 940, 442.5)
add('<path d="M248.500 453l5.500 3-5.500 3z" fill="var(--ink-soft)"/>')
text(257, 456, "Raw output")

section(480.5, CHECK["network"], "Network connections", "2 to review", "ink-soft",
        "Established connections and listening ports, grouped by process.", 420)
add('<circle cx="253.500" cy="556" r="3.600" fill="var(--link)"/>')
text(266, 556, "file-sharing", 11, "ink", "bold")
text(266, 574, "Accepts connections from other machines on the network.", 10.4, "ink")
text(266, 591, "listening on 2 ports · pid 688, you", 9.8, "ink-faint")
text(910, 556, "Low", 9.8, "ink-soft", end=True)
chevron(922, 556)

# Filter bar
add(f'<rect x="226" y="602" width="{R - 226}" height="{B - 602}" fill="var(--paper)"/>')
line(226, 601.5, R, 601.5)
n = '<tspan dx="3" class="mono" font-size="8.5" opacity=".7">{}</tspan>'.format
for x, w, s, dark in ((237.5, 46, "All" + n(46), True), (289.5, 60, "Medium" + n(1), False),
                      (355.5, 52, "Low" + n(45), False), (421.5, 76, "Informational", False),
                      (503.5, 59, "Reviewed", False), (568.5, 69, "Collapse all", False)):
    button(x, 608.5, w, 17, s, 9.4, dark)
line(414.5, 611, 414.5, 624, "rule-strong")
rect(643.5, 608.5, 297, 17, 5, "card", "rule-strong")
text(651, 617, "Filter by name, path or detail…", 9.4, "ink-faint")

add("</g>")
add(f'<rect x="{L + .5}" y="{T + .5}" width="{R - L - 1}" height="{B - T - 1}" rx="11.500" fill="none" stroke="var(--rule-strong)"/>')

svg = f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="14 10 972 662" width="972" height="662" role="img" aria-labelledby="t">
<title id="t">Mohtaat’s overview screen with example findings</title>
<!-- Made by scripts/make-overview-svg.py. Edit that instead. -->
<style>{FONTS}
:root{{{tokens(light_css)}}}
@media (prefers-color-scheme:dark){{:root{{{tokens(dark_css)}}}}}
text{{font-family:"Work Sans",system-ui,sans-serif;letter-spacing:.1px}}
.serif{{font-family:"Instrument Serif",Georgia,serif;letter-spacing:-.2px}}
.mono{{font-family:"Space Mono",ui-monospace,Menlo,monospace;font-weight:700;letter-spacing:0}}
.label{{letter-spacing:.6px}}.med{{font-weight:500}}.bold{{font-weight:600}}.mid{{text-anchor:middle}}
.link{{text-decoration:underline;text-underline-offset:2px;text-decoration-color:var(--rule-strong)}}
</style>
<defs>
<clipPath id="window"><rect x="{L}" y="{T}" width="{R - L}" height="{B - T}" rx="12"/></clipPath>
<filter id="shadow" x="-10%" y="-10%" width="120%" height="125%"><feDropShadow dx="0" dy="8" stdDeviation="10" flood-color="#2a1a0c" flood-opacity=".28"/></filter>
</defs>
{chr(10).join(out)}
</svg>
'''
dest = os.path.join(root, "docs/images/overview.svg")
with open(dest, "w", encoding="utf-8") as f:
    f.write(svg)
print(f"wrote docs/images/overview.svg ({len(svg) // 1024} KB)")
