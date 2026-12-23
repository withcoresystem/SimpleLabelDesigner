#!/usr/bin/env python3
"""Build the bundled OpenMono Nerd character/icon catalog for the PWA.

Usage:
  scripts/build-openmono-catalog.py \
    /path/to/OpenMonoNerd-Regular.ttf \
    /path/to/nerd-fonts/glyphnames.json

Output:
  web/openmono-nerd/catalog.json

The font is OpenMono Nerd 1.002 (OFL-1.1). Nerd icon names come from
Nerd Fonts glyphnames.json (MIT, patched with Nerd Fonts 3.5.1). Only glyphs
present in the font's cmap are included.
"""

import json
import os
import struct
import sys
import unicodedata

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT_DIR = os.path.join(ROOT, "web", "openmono-nerd")

CATEGORY_LABELS = {
    "cod": "Codicons",
    "custom": "Nerd Fonts",
    "dev": "Devicons",
    "extra": "Hack Extra",
    "fa": "Font Awesome",
    "fae": "Font Awesome Extension",
    "iec": "Power Symbols",
    "indent": "Indentation",
    "indentation": "Indentation",
    "linux": "Font Logos",
    "md": "Material Design Icons",
    "oct": "Octicons",
    "pl": "Powerline",
    "ple": "Powerline Extra",
    "pom": "Pomicons",
    "seti": "Seti-UI",
    "weather": "Weather Icons",
    "fira": "Fira Code Progress",
}

BLOCKS = [
    (0x0020, 0x007E, "Basic Latin"),
    (0x00A0, 0x00FF, "Latin-1 Supplement"),
    (0x0100, 0x017F, "Latin Extended-A"),
    (0x0180, 0x024F, "Latin Extended-B"),
    (0x0250, 0x02AF, "IPA Extensions"),
    (0x02B0, 0x02FF, "Spacing Modifier Letters"),
    (0x0300, 0x036F, "Combining Diacritical Marks"),
    (0x0370, 0x03FF, "Greek and Coptic"),
    (0x0400, 0x052F, "Cyrillic and Cyrillic Supplement"),
    (0x1AB0, 0x1AFF, "Combining Diacritical Marks Extended"),
    (0x1C80, 0x1C8F, "Cyrillic Extended-C"),
    (0x1D00, 0x1D7F, "Phonetic Extensions"),
    (0x1E00, 0x1EFF, "Latin Extended Additional"),
    (0x2000, 0x206F, "General Punctuation"),
    (0x2070, 0x209F, "Superscripts and Subscripts"),
    (0x20A0, 0x20CF, "Currency Symbols"),
    (0x20D0, 0x20FF, "Combining Diacritical Marks for Symbols"),
    (0x2100, 0x214F, "Letterlike Symbols"),
    (0x2150, 0x218F, "Number Forms"),
    (0x2190, 0x21FF, "Arrows"),
    (0x2200, 0x22FF, "Mathematical Operators"),
    (0x2300, 0x23FF, "Miscellaneous Technical"),
    (0x2400, 0x243F, "Control Pictures"),
    (0x2460, 0x24FF, "Enclosed Alphanumerics"),
    (0x2500, 0x257F, "Box Drawing"),
    (0x2580, 0x259F, "Block Elements"),
    (0x25A0, 0x25FF, "Geometric Shapes"),
    (0x2600, 0x26FF, "Miscellaneous Symbols"),
    (0x2700, 0x27BF, "Dingbats"),
    (0x2800, 0x28FF, "Braille Patterns"),
    (0x2900, 0x297F, "Supplemental Arrows-B"),
    (0x2A00, 0x2AFF, "Supplemental Mathematical Operators"),
    (0x2B00, 0x2BFF, "Miscellaneous Symbols and Arrows"),
    (0x2E80, 0x2EFF, "CJK Radicals Supplement"),
    (0x3000, 0x303F, "CJK Symbols and Punctuation"),
    (0xE000, 0xF8FF, "Private Use Area"),
    (0xF900, 0xFAFF, "CJK Compatibility Ideographs"),
    (0xFB00, 0xFB4F, "Alphabetic Presentation Forms"),
    (0xFE00, 0xFE0F, "Variation Selectors"),
    (0xFF00, 0xFFEF, "Halfwidth and Fullwidth Forms"),
    (0x1F000, 0x1F02F, "Mahjong Tiles"),
    (0x1F300, 0x1F5FF, "Miscellaneous Symbols and Pictographs"),
    (0x1F600, 0x1F64F, "Emoticons"),
    (0x1F900, 0x1F9FF, "Supplemental Symbols and Pictographs"),
    (0x20000, 0x2A6DF, "CJK Unified Ideographs Extension B"),
    (0xE0000, 0xE007F, "Tags"),
]


def block_for(cp: int) -> str:
    for start, end, name in BLOCKS:
        if start <= cp <= end:
            return name
    return "Other"


def read_cmap(path: str) -> set[int]:
    data = open(path, "rb").read()
    if len(data) < 12:
        raise ValueError("font too small")
    num_tables = struct.unpack_from(">H", data, 4)[0]
    cmap_offset = None
    for index in range(num_tables):
        record = 12 + index * 16
        tag = data[record:record + 4]
        offset, length = struct.unpack_from(">II", data, record + 8)
        if tag == b"cmap":
            cmap_offset = offset
            break
    if cmap_offset is None:
        raise ValueError("font has no cmap table")
    num_subtables = struct.unpack_from(">H", data, cmap_offset + 2)[0]
    candidates = []
    for index in range(num_subtables):
        platform, encoding, sub_offset = struct.unpack_from(">HHI", data, cmap_offset + 4 + index * 8)
        absolute = cmap_offset + sub_offset
        fmt = struct.unpack_from(">H", data, absolute)[0]
        candidates.append((fmt, platform, encoding, absolute))
    # Prefer format 12 (full Unicode), then format 4.
    chosen = None
    for fmt in (12, 4):
        matches = [item for item in candidates if item[0] == fmt]
        if matches:
            matches.sort(key=lambda item: (item[1] != 3, item[2], item[1]))
            chosen = matches[-1]
            break
    if chosen is None:
        raise ValueError("unsupported cmap format")
    fmt, _, _, offset = chosen
    codepoints: set[int] = set()
    if fmt == 12:
        groups = struct.unpack_from(">I", data, offset + 12)[0]
        pos = offset + 16
        for _ in range(groups):
            start, end, glyph = struct.unpack_from(">III", data, pos)
            pos += 12
            for cp in range(start, end + 1):
                if glyph + (cp - start) != 0:
                    codepoints.add(cp)
    else:
        seg_count = struct.unpack_from(">H", data, offset + 6)[0] // 2
        end_codes = struct.unpack_from(f">{seg_count}H", data, offset + 14)
        start_pos = offset + 16 + seg_count * 2
        start_codes = struct.unpack_from(f">{seg_count}H", data, start_pos)
        delta_pos = start_pos + seg_count * 2
        id_deltas = struct.unpack_from(f">{seg_count}h", data, delta_pos)
        range_pos = delta_pos + seg_count * 2
        id_ranges = struct.unpack_from(f">{seg_count}H", data, range_pos)
        for seg in range(seg_count):
            start = start_codes[seg]
            end = end_codes[seg]
            if start == 0xFFFF:
                continue
            for cp in range(start, end + 1):
                if id_ranges[seg] == 0:
                    glyph = (cp + id_deltas[seg]) & 0xFFFF
                else:
                    glyph_pos = range_pos + seg * 2 + id_ranges[seg] + (cp - start) * 2
                    if glyph_pos + 2 > len(data):
                        continue
                    glyph = struct.unpack_from(">H", data, glyph_pos)[0]
                    if glyph != 0:
                        glyph = (glyph + id_deltas[seg]) & 0xFFFF
                if glyph != 0:
                    codepoints.add(cp)
    return codepoints


def category_for(name: str) -> str:
    prefix = name.split("-", 1)[0]
    return CATEGORY_LABELS.get(prefix, prefix)


def main() -> None:
    if len(sys.argv) != 3:
        print(f"usage: {sys.argv[0]} /path/to/OpenMonoNerd-Regular.ttf /path/to/glyphnames.json", file=sys.stderr)
        sys.exit(2)
    font_path = os.path.abspath(sys.argv[1])
    glyphnames_path = os.path.abspath(sys.argv[2])
    codepoints = read_cmap(font_path)
    glyph_data = json.load(open(glyphnames_path, encoding="utf-8"))
    metadata = glyph_data.pop("METADATA", {})

    icon_codes: set[int] = set()
    icons = []
    for name, item in glyph_data.items():
        code = str(item.get("code", "")).lower()
        if not code:
            continue
        try:
            cp = int(code, 16)
        except ValueError:
            continue
        if cp not in codepoints:
            continue
        icon_codes.add(cp)
        category = category_for(name)
        search = name.replace("-", " ").replace("_", " ")
        icons.append({
            "id": name,
            "name": search,
            "category": category,
            "code": f"{cp:x}",
            "char": chr(cp),
        })
    icons.sort(key=lambda item: item["id"])

    characters = []
    for cp in sorted(codepoints):
        if cp < 0x20 or cp == 0x7F or cp in icon_codes:
            continue
        if 0xE000 <= cp <= 0xF8FF:
            # Private-use glyphs that are not named Nerd icons.
            continue
        ch = chr(cp)
        name = unicodedata.name(ch, "")
        if not name:
            cat = unicodedata.category(ch)
            if cat.startswith("C"):
                continue
            name = f"U+{cp:04X}"
        display = name.title().replace(" And ", " and ")
        characters.append({
            "code": f"{cp:x}",
            "name": display.lower() if len(display) < 2 else display,
            "block": block_for(cp),
            "char": ch,
        })

    categories = sorted({item["category"] for item in icons})
    os.makedirs(OUT_DIR, exist_ok=True)
    catalog = {
        "set": "openmono-nerd",
        "fontFamily": "OpenMono Nerd",
        "version": "1.002",
        "nerdFontsVersion": metadata.get("version", "3.5.1"),
        "license": "SIL OFL 1.1 + third-party icon licenses (see /licenses/openmono-nerd/)",
        "source": "https://github.com/anomalyco/openmono",
        "categories": categories,
        "icons": icons,
        "characters": characters,
    }
    out_path = os.path.join(OUT_DIR, "catalog.json")
    with open(out_path, "w", encoding="utf-8") as handle:
        json.dump(catalog, handle, ensure_ascii=False, separators=(",", ":"))
    print(
        f"OpenMono Nerd 1.002: {len(icons)} icons, {len(characters)} characters, "
        f"{len(categories)} icon categories -> {out_path} ({os.path.getsize(out_path)} bytes)"
    )


if __name__ == "__main__":
    main()
