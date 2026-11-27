#!/usr/bin/env python3
"""Generate DockUp PNG icons without third-party image libraries."""
from __future__ import annotations

import math
import struct
import zlib
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]

BG_TOP = (12, 44, 62, 255)
BG_BOTTOM = (15, 92, 118, 255)
WHITE = (245, 250, 252, 255)
CYAN = (54, 211, 231, 255)


def blend(dst, src):
    sa = src[3] / 255
    da = dst[3] / 255
    out_a = sa + da * (1 - sa)
    if out_a == 0:
        return 0, 0, 0, 0
    return tuple(
        round((src[i] * sa + dst[i] * da * (1 - sa)) / out_a) for i in range(3)
    ) + (round(out_a * 255),)


def rounded_rect(pixels, size, x0, y0, x1, y1, radius, color):
    for y in range(max(0, int(y0)), min(size, int(math.ceil(y1)))):
        for x in range(max(0, int(x0)), min(size, int(math.ceil(x1)))):
            px, py = x + 0.5, y + 0.5
            cx = min(max(px, x0 + radius), x1 - radius)
            cy = min(max(py, y0 + radius), y1 - radius)
            if (px - cx) ** 2 + (py - cy) ** 2 <= radius**2:
                pixels[y][x] = blend(pixels[y][x], color)


def triangle(pixels, size, points, color):
    (ax, ay), (bx, by), (cx, cy) = points
    min_y = max(0, int(min(ay, by, cy)))
    max_y = min(size, int(math.ceil(max(ay, by, cy))))
    for y in range(min_y, max_y):
        py = y + 0.5
        for x in range(size):
            px = x + 0.5
            d1 = (px - bx) * (ay - by) - (ax - bx) * (py - by)
            d2 = (px - cx) * (by - cy) - (bx - cx) * (py - cy)
            d3 = (px - ax) * (cy - ay) - (cx - ax) * (py - ay)
            if not ((d1 < 0 or d2 < 0 or d3 < 0) and (d1 > 0 or d2 > 0 or d3 > 0)):
                pixels[y][x] = blend(pixels[y][x], color)


def draw(icon_size: int, scale: int = 4) -> bytes:
    size = icon_size * scale
    pixels = [[(0, 0, 0, 0) for _ in range(size)] for _ in range(size)]
    for y in range(size):
        t = y / max(1, size - 1)
        color = tuple(round(BG_TOP[i] + (BG_BOTTOM[i] - BG_TOP[i]) * t) for i in range(4))
        for x in range(size):
            pixels[y][x] = color

    margin = size * 0.03
    rounded_rect(pixels, size, margin, margin, size - margin, size - margin, size * 0.2, (10, 33, 48, 255))
    for y in range(size):
        t = y / max(1, size - 1)
        color = tuple(round(BG_TOP[i] + (BG_BOTTOM[i] - BG_TOP[i]) * t) for i in range(4))
        for x in range(size):
            px, py = x + 0.5, y + 0.5
            cx = min(max(px, margin + size * 0.2), size - margin - size * 0.2)
            cy = min(max(py, margin + size * 0.2), size - margin - size * 0.2)
            if (px - cx) ** 2 + (py - cy) ** 2 <= (size * 0.2) ** 2:
                pixels[y][x] = color

    left, right = size * 0.2, size * 0.62
    bar_h = size * 0.105
    for row, y in enumerate((0.53, 0.67, 0.81)):
        y0 = size * y - bar_h / 2
        rounded_rect(pixels, size, left, y0, right, y0 + bar_h, bar_h * 0.22, WHITE)
        slot = bar_h * 0.34
        rounded_rect(
            pixels,
            size,
            left + bar_h * 0.42,
            y0 + bar_h / 2 - slot / 2,
            left + bar_h * 0.42 + slot,
            y0 + bar_h / 2 + slot / 2,
            slot * 0.18,
            BG_TOP,
        )

    arrow_x = size * 0.77
    shaft_w = size * 0.085
    rounded_rect(
        pixels,
        size,
        arrow_x - shaft_w / 2,
        size * 0.3,
        arrow_x + shaft_w / 2,
        size * 0.7,
        shaft_w * 0.3,
        CYAN,
    )
    triangle(
        pixels,
        size,
        [
            (arrow_x, size * 0.16),
            (arrow_x - size * 0.15, size * 0.36),
            (arrow_x + size * 0.15, size * 0.36),
        ],
        CYAN,
    )

    if scale > 1:
        out = [[(0, 0, 0, 0) for _ in range(icon_size)] for _ in range(icon_size)]
        for y in range(icon_size):
            for x in range(icon_size):
                acc = [0, 0, 0, 0]
                for sy in range(scale):
                    for sx in range(scale):
                        px = pixels[y * scale + sy][x * scale + sx]
                        for i in range(4):
                            acc[i] += px[i]
                out[y][x] = tuple(round(v / (scale * scale)) for v in acc)
        pixels = out

    raw = b"".join(b"\x00" + b"".join(bytes(pixel) for pixel in row) for row in pixels)
    def chunk(kind: bytes, data: bytes) -> bytes:
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF)

    header = struct.pack(">IIBBBBB", icon_size, icon_size, 8, 6, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b"")


def main() -> None:
    (ROOT / "PACKAGE_ICON.PNG").write_bytes(draw(72))
    (ROOT / "PACKAGE_ICON_256.PNG").write_bytes(draw(256))
    images = ROOT / "ui" / "images"
    images.mkdir(parents=True, exist_ok=True)
    for size in (16, 24, 32, 48, 64, 72, 256):
        (images / f"icon_{size}.png").write_bytes(draw(size))


if __name__ == "__main__":
    main()
