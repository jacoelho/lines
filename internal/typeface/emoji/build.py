"""Builds emoji.ttf and sequences.txt from Noto Emoji and the emoji list of Unicode.

    uv run --no-project --with fonttools --with uharfbuzz python build.py NotoEmoji[wght].ttf emoji-test.txt

Sources:
    https://github.com/google/fonts/tree/main/ofl/notoemoji
    https://unicode.org/Public/emoji/latest/emoji-test.txt

The Go font package cannot join characters into one glyph. Each glyph that only a sequence reaches therefore gets
a private code point, and sequences.txt maps the sequence to it.
"""

import io
import sys
from pathlib import Path

import uharfbuzz as hb
from fontTools import subset
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

PRIVATE = 0xF0000
VARIANT = 0xFE0F
JOINER = 0x200D
KEYCAP = 0x20E3
TONES = range(0x1F3FB, 0x1F400)

source, listing = sys.argv[1:3]
here = Path(__file__).parent

font = instantiateVariableFont(TTFont(source), {"wght": 400})
data = io.BytesIO()
font.save(data)
order, cmap = font.getGlyphOrder(), font.getBestCmap()
shaper = hb.Font(hb.Face(data.getvalue()))


def glyph(points):
    buffer = hb.Buffer()
    buffer.add_codepoints(points)
    buffer.guess_segment_properties()
    hb.shape(shaper, buffer)
    names = [order[i.codepoint] for i, p in zip(buffer.glyph_infos, buffer.glyph_positions) if p.x_advance]
    return names[0] if len(names) == 1 and names[0] != ".notdef" else None


sequences, toned = {}, []
for line in Path(listing).read_text(encoding="utf8").splitlines():
    points, _, status = line.split("#")[0].partition(";")
    if not status or status.strip() == "component":
        continue
    points = [int(p, 16) for p in points.split()]
    plain = tuple(p for p in points if p != VARIANT and p not in TONES)
    if len(plain) == 1:
        continue
    if name := glyph(points):
        if sequences.setdefault(plain, name) != name:
            sys.exit(f"skin tone or variant changes the glyph of {points}")

codes = {name: code for code, name in cmap.items() if code > 0x7F and code not in (JOINER, VARIANT, KEYCAP)}
keep = {code: name for name, code in codes.items()}
keep.update({c: n for c, n in cmap.items() if c > 0x7F and c not in (JOINER, VARIANT, KEYCAP)})
for name in sorted(set(sequences.values()) - set(codes)):
    codes[name] = PRIVATE + len(codes)
    keep[codes[name]] = name

for table in font["cmap"].tables:
    if table.format == 12:
        table.cmap = keep
font["cmap"].tables = [t for t in font["cmap"].tables if t.format == 12]
for tag in ("GSUB", "GPOS", "STAT", "vhea", "vmtx", "gasp", "prep"):
    if tag in font:
        del font[tag]

options = subset.Options(hinting=False, notdef_outline=True, name_IDs=[0, 1, 2, 13, 14])
options.glyph_names = False
subsetter = subset.Subsetter(options)
subsetter.populate(unicodes=keep)
subsetter.subset(font)
font.save(here / "emoji.ttf")

rows = [f"{''.join(map(chr, s))}\t{chr(codes[n])}\n" for s, n in sorted(sequences.items())]
(here / "sequences.txt").write_text("".join(rows), encoding="utf8")
print(len(keep), "characters,", len(rows), "sequences")
