#!/usr/bin/env python3
"""pack_icons: losslessly recompress yy's PNG icons and the PNG images in app.ico.

The icons stay the same pixels; only their zlib streams are recompressed with
zopfli, which saves about 10% over zlib level 9 (most of it in the 256x256
icon). The BMP images of app.ico are left alone. Run after replacing an icon,
then regenerate the Windows resource object:

    pip install zopfli
    python -B scripts/pack_icons.py
    YY_WINRES_UPDATE=1 go test ./cmd/yy -run TestWindowsResources -count=1

zopfli is deterministic, so the same pixels always pack to the same bytes.
"""

import pathlib
import struct
import sys
import zlib

try:
    import zopfli.zlib
except ImportError:
    sys.exit("pack_icons needs zopfli: pip install zopfli")

ROOT = pathlib.Path(__file__).resolve().parent.parent
PNGS = [
    "internal/app/resources/icon.png",
    "internal/platform/resources/tray-16.png",
    "internal/platform/resources/tray-20.png",
    "internal/platform/resources/tray-24.png",
    "internal/platform/resources/tray-32.png",
    "internal/platform/resources/tray-40.png",
    "internal/platform/resources/tray-48.png",
]
ICO = "cmd/yy/app.ico"
PNG_SIG = b"\x89PNG\r\n\x1a\n"


def chunk(kind: bytes, body: bytes) -> bytes:
    crc = zlib.crc32(kind + body) & 0xFFFFFFFF
    return struct.pack(">I", len(body)) + kind + body + struct.pack(">I", crc)


def recompress_png(data: bytes) -> bytes:
    """Return data with its IDAT stream recompressed by zopfli."""
    if data[:8] != PNG_SIG:
        raise ValueError("not a PNG")
    pos = 8
    chunks = []
    idat = b""
    while pos < len(data):
        (size,) = struct.unpack_from(">I", data, pos)
        kind = data[pos + 4 : pos + 8]
        body = data[pos + 8 : pos + 8 + size]
        chunks.append((kind, body))
        if kind == b"IDAT":
            idat += body
        pos += 12 + size
    raw = zlib.decompress(idat)
    packed = zopfli.zlib.compress(raw, numiterations=15)
    out = PNG_SIG
    for kind, body in chunks:
        if kind == b"IDAT":
            continue
        out += chunk(kind, body)
        if kind == b"IHDR":
            out += chunk(b"IDAT", packed)
    return out


def pack_png(path: pathlib.Path) -> tuple[int, int]:
    before = path.read_bytes()
    after = recompress_png(before)
    if len(after) < len(before):
        path.write_bytes(after)
    return len(before), path.stat().st_size


def pack_ico(path: pathlib.Path) -> tuple[int, int]:
    """Recompress the PNG entries of an ICO file and rewrite its directory."""
    src = path.read_bytes()
    reserved, typ, count = struct.unpack_from("<HHH", src, 0)
    if reserved != 0 or typ != 1 or count == 0:
        raise ValueError("not an ICO")
    entries = []
    for i in range(count):
        e = src[6 + 16 * i : 6 + 16 * (i + 1)]
        size, off = struct.unpack_from("<II", e, 8)
        entries.append((e[:8], src[off : off + size]))
    out = bytearray(struct.pack("<HHH", reserved, typ, count))
    out += b"\0" * (16 * count)
    for i, (head, data) in enumerate(entries):
        if data[:8] == PNG_SIG:
            packed = recompress_png(data)
            if len(packed) < len(data):
                data = packed
        off = len(out)
        out += data
        out[6 + 16 * i : 6 + 16 * (i + 1)] = head + struct.pack("<II", len(data), off)
    before = len(src)
    path.write_bytes(bytes(out))
    return before, len(out)


def main() -> int:
    for rel in PNGS:
        path = ROOT / rel
        raw, size = pack_png(path)
        print(f"{rel}: {raw} -> {size}")
    raw, size = pack_ico(ROOT / ICO)
    print(f"{ICO}: {raw} -> {size}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
