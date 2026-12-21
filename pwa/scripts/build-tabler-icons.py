#!/usr/bin/env python3
"""Build the bundled Tabler Icons catalog for the PWA SVG Icons dialog.

Usage:
  scripts/build-tabler-icons.py /path/to/tabler-icons-3.60.0

Outputs:
  web/tabler-icons/catalog.json
  web/tabler-icons/LICENSE
"""

import json
import os
import re
import shutil
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT_DIR = os.path.join(ROOT, "web", "tabler-icons")


def read_icon(path: str) -> tuple[str, list[str], str]:
    raw = open(path, encoding="utf-8").read()
    tags: list[str] = []
    category = ""
    for line in raw.splitlines():
        tag_match = re.search(r"tags:\s*\[([^\]]*)\]", line)
        if tag_match:
            tags = [part.strip() for part in tag_match.group(1).split(",") if part.strip()]
        cat_match = re.search(r"category:\s*(.+)", line)
        if cat_match:
            category = cat_match.group(1).strip()
    start = raw.find(">", raw.find("<svg"))
    end = raw.rfind("</svg>")
    if start < 0 or end < 0:
        raise ValueError(f"invalid SVG file: {path}")
    body = raw[start + 1:end].strip()
    body = re.sub(r">\s+<", "><", body)
    body = re.sub(r"\s+", " ", body)
    return body, tags, category


def build_variant(source_icons: str, variant: str, metadata: dict[str, tuple[list[str], str]] | None = None):
    folder = os.path.join(source_icons, variant)
    items = []
    if not os.path.isdir(folder):
        return items
    for filename in sorted(os.listdir(folder)):
        if not filename.endswith(".svg"):
            continue
        icon_id = filename[:-4]
        body, tags, category = read_icon(os.path.join(folder, filename))
        if metadata and icon_id in metadata:
            fallback_tags, fallback_category = metadata[icon_id]
            if not tags:
                tags = fallback_tags
            if not category:
                category = fallback_category
        items.append({"id": icon_id, "category": category, "tags": tags, "body": body})
    return items


def main() -> None:
    if len(sys.argv) != 2:
        print(f"usage: {sys.argv[0]} /path/to/tabler-icons-<version>", file=sys.stderr)
        sys.exit(2)
    package_dir = os.path.abspath(sys.argv[1])
    package_json = json.load(open(os.path.join(package_dir, "package.json"), encoding="utf-8"))
    version = package_json.get("version", "")
    source_icons = os.path.join(package_dir, "icons")

    outline = build_variant(source_icons, "outline")
    outline_metadata = {item["id"]: (item["tags"], item["category"]) for item in outline}
    filled = build_variant(source_icons, "filled", outline_metadata)

    os.makedirs(OUT_DIR, exist_ok=True)
    catalog = {
        "set": "tabler-icons",
        "version": version,
        "license": "MIT",
        "source": "https://github.com/tabler/tabler-icons",
        "outline": outline,
        "filled": filled,
    }
    with open(os.path.join(OUT_DIR, "catalog.json"), "w", encoding="utf-8") as handle:
        json.dump(catalog, handle, ensure_ascii=False, separators=(",", ":"))
    license_path = os.path.join(package_dir, "LICENSE")
    if os.path.exists(license_path):
        shutil.copyfile(license_path, os.path.join(OUT_DIR, "LICENSE"))
    else:
        with open(os.path.join(OUT_DIR, "LICENSE"), "w", encoding="utf-8") as handle:
            handle.write("Tabler Icons (https://github.com/tabler/tabler-icons) — MIT License\n")
    print(
        f"Tabler Icons {version}: {len(outline)} outline, {len(filled)} filled -> "
        f"{os.path.join(OUT_DIR, 'catalog.json')} "
        f"({os.path.getsize(os.path.join(OUT_DIR, 'catalog.json'))} bytes)"
    )


if __name__ == "__main__":
    main()
