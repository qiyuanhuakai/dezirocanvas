"""Prepare optional, separately licensed stroke references.

Usage: python tools/prepare_hanzi.py hanzi-writer-data-2.0.1.tgz hanzi
The pinned tarball is published at
https://registry.npmjs.org/hanzi-writer-data/-/hanzi-writer-data-2.0.1.tgz
The program reads no files from the network and extracts no paths.
"""
import base64
import hashlib
import json
from pathlib import Path
import sys
import tarfile
from io import BytesIO

# npm's published integrity for the exact upstream tarball.
INTEGRITY = "nbQwM+MaryGoq7pBMIZLCd3lFq03nXuJuwku1+6UbjL58uU+9OULVcMkoNvNuJSoIV7f1bbPRfD4D/LQa5S7qg=="
HEADER = """# ARPHIC PUBLIC LICENSE. Copyright (C) 1999 Arphic Technology Co., Ltd.
# 2026-12-26 DeziroCanvas. Converted hanzi-writer-data 2.0.1 (Make Me a Hanzi)
# to UTF-8 stroke medians, rounded coordinates and used 900 - y, omitted empty paths and
# glyph outlines. One line per character. Vertical bars separate strokes.
# Freely available under ARPHICPL.TXT in this folder. No warranty.
"""


def convert(archive, folder):
    payload = archive.read_bytes()
    if hashlib.sha512(payload).digest() != base64.b64decode(INTEGRITY):
        raise ValueError("Unexpected archive. Use the original 2.0.1 npm tarball.")
    folder.mkdir(parents=True, exist_ok=True)
    rows = []
    with tarfile.open(fileobj=BytesIO(payload), mode="r:gz") as tar:
        for entry in tar:
            if entry.name == "package/ARPHICPL.TXT":
                (folder / "ARPHICPL.TXT").write_bytes(tar.extractfile(entry).read())
                continue
            name = Path(entry.name).stem
            if not entry.name.endswith(".json") or len(name) != 1:
                continue
            lines = json.load(tar.extractfile(entry))["medians"]
            if not lines or not all(lines):
                continue
            strokes = [" ".join(f"{round(x)},{round(900-y)}" for x,y in line) for line in lines]
            rows.append(name + " " + " | ".join(strokes))
    text = HEADER + "\n".join(sorted(rows)) + "\n"
    (folder / "medians.txt").write_bytes(text.encode("utf8"))
    print(f"{len(rows)} references")


if __name__ == "__main__":
    convert(Path(sys.argv[1]), Path(sys.argv[2]))
