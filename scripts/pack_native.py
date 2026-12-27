#!/usr/bin/env python3
"""pack_native: gzip the embedded terminal library for yy.exe.

internal/platform embeds ghostty-vt.dll.gz, not the DLL itself: the library
is 2.2 MB and compresses to 0.9 MB, and gzip is linked into yy.exe anyway
(the updater and net/http), so the decoder adds no code. Run this after
replacing the DLL (and updating ghosttyVTSum/ghosttyVTSize in
native_windows.go):

    python -B scripts/pack_native.py

The gzip header carries no file name or timestamp, so the same DLL always
packs to the same bytes and git shows no diff. zopfli encodes the stream when
it is installed (about 3.5% smaller than zlib level 9, and deterministic);
without it the script falls back to the standard library.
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
SRC = ROOT / "internal" / "platform" / "native" / "windows_amd64" / "ghostty-vt.dll"
DST = SRC.with_name(SRC.name + ".gz")


def gzip_bytes(raw: bytes) -> bytes:
    if zopfli_gzip is not None:
        return zopfli_gzip.compress(raw, numiterations=15)
    buf = io.BytesIO()
    with gzip.GzipFile(filename="", mode="wb", fileobj=buf, mtime=0, compresslevel=9) as gz:
        gz.write(raw)
    return buf.getvalue()


def pack(src=SRC, dst=DST):
    """Write src gzip compressed to dst; return (raw size, packed size)."""
    raw = pathlib.Path(src).read_bytes()
    pathlib.Path(dst).write_bytes(gzip_bytes(raw))
    return len(raw), pathlib.Path(dst).stat().st_size


def main():
    if zopfli_gzip is None:
        print("pack_native: zopfli not installed; using gzip level 9 (larger)", file=sys.stderr)
    raw, packed = pack()
    print(f"pack_native: {SRC.name} {raw} -> {DST.name} {packed}")


if __name__ == "__main__":
    main()
