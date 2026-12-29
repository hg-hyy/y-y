#!/usr/bin/env python3
"""Compress the text assets yy embeds into its binary.

The readable text stays in the repository (and stays the file tests and
archtest read); the .gz beside it is what //go:embed links in. The archive
carries no file name and a zero timestamp, so the same source always packs to
the same bytes. Run this after editing a source file: internal/archtest fails
while any .gz is stale.

The gzip stream is encoded by zopfli when it is installed (a few percent
smaller than zlib level 9, and deterministic); without zopfli the script falls
back to the standard library so the assets can still be regenerated.
"""
import gzip
import io
import pathlib
import sys

try:
    import zopfli.gzip as zopfli_gzip
except ImportError:
    zopfli_gzip = None

ROOT = pathlib.Path(__file__).resolve().parent.parent

FILES = [
    "internal/app/changelog.md",
    "internal/app/changelog.zh.md",
    "internal/remote/web/index.html",
    "internal/remote/web/session.js",
    "internal/remote/web/markdown.js",
    "internal/remote/web/app.js",
    "internal/remote/web/app.css",
    "internal/prompt/yy.md",
    "internal/prompt/shell_powershell.md",
]


def gzip_bytes(raw: bytes) -> bytes:
    if zopfli_gzip is not None:
        return zopfli_gzip.compress(raw, numiterations=15)
    buf = io.BytesIO()
    with gzip.GzipFile(filename="", mode="wb", fileobj=buf, mtime=0, compresslevel=9) as gz:
        gz.write(raw)
    return buf.getvalue()


def pack(src: pathlib.Path) -> tuple[int, int]:
    raw = src.read_bytes()
    dst = src.with_name(src.name + ".gz")
    dst.write_bytes(gzip_bytes(raw))
    return len(raw), dst.stat().st_size


def main() -> int:
    if zopfli_gzip is None:
        print("pack_text: zopfli not installed; using gzip level 9 (larger)", file=sys.stderr)
    for rel in FILES:
        raw, size = pack(ROOT / rel)
        print(f"{rel}: {raw} -> {size}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
