#!/usr/bin/env python3
"""Replay incremental Raw updates and compare them with a disposable Xvfb desktop."""
import os
import socket
import struct
import subprocess
import sys
import tempfile

from Xlib import X, display
from clipboard_policy_smoke import PASSWORD, connect, receive

TOKEN = "x" * 26
# Separate the cursor from the pixels, as XGetImage does.
RAW_CURSOR = struct.pack(">BBHii", 2, 0, 2, 0, -239)


def update(sock, width, height, pixels, incremental=False):
    sock.sendall(struct.pack(">BBHHHH", 3, incremental, 0, 0, width, height))
    kind, count = struct.unpack(">BxH", receive(sock, 4))
    assert kind == 0
    for _ in range(count):
        x, y, w, h, enc = struct.unpack(">HHHHi", receive(sock, 12))
        if enc == -239:
            receive(sock, (4 * w + (w + 7) // 8) * h)
            continue
        assert enc == 0 and x + w <= width and y + h <= height
        data = receive(sock, 4 * w * h)
        for row in range(h):
            pos = ((y + row) * width + x) * 4
            pixels[pos:pos + 4 * w] = data[row * w * 4:(row + 1) * w * 4]


def check_monitors(port):
    d = display.Display()
    width, height = d.screen().width_in_pixels, d.screen().height_in_pixels
    split, top = width * 2 // 5, height // 5
    primary = (d.intern_atom("Right"), split, 0, width - split, height, 0)
    left = (d.intern_atom("Left"), 0, top, split, height - top, 0)

    def xrandr(*args):
        subprocess.run(["xrandr", *args], check=True, stdout=subprocess.DEVNULL)

    def layout(sock, incremental):
        sock.sendall(struct.pack(">BBHHHH", 3, incremental, 0, 0, width, height))
        assert struct.unpack(">BxH", receive(sock, 4)) == (0, 1)
        assert struct.unpack(">HHHHi", receive(sock, 12)) == (0, 0, width, height, -308)
        count = struct.unpack(">B3x", receive(sock, 4))[0]
        return [struct.unpack(">IHHHHI", receive(sock, 16)) for _ in range(count)]

    xrandr("--output", "screen", "--primary")
    xrandr("--setmonitor", "Right", f"{width - split}/120x{height}/150+{split}+0", "screen")
    left_size = f"{split}/80x{height - top}/120"
    try:
        xrandr("--setmonitor", "Left", f"{left_size}+0+{top}", "none")
        with connect(port) as sock:
            sock.settimeout(4)
            sock.sendall(struct.pack(">BBHiii", 2, 0, 3, 0, -239, -308))
            assert layout(sock, False) == [primary, left]
            sock.sendall(struct.pack(">BBHH", 5, 0, 19, top + 31))
            update(sock, width, height, bytearray(width * height * 4), True)
            # Removing only the left monitor leaves the root and pixel data unchanged.
            xrandr("--delmonitor", "Left")
            assert layout(sock, True) == [primary]
            pointer = d.screen().root.query_pointer()
            assert (pointer.root_x, pointer.root_y) == (19, top + 31)
            # Reattaching at a new position preserves the monitor identifier.
            xrandr("--setmonitor", "Left", f"{left_size}+0+0", "none")
            assert layout(sock, True) == [primary, (left[0], 0, 0, split, height - top, 0)]
    finally:
        xrandr("--delmonitor", "Left")
        xrandr("--delmonitor", "Right")
        d.close()
    print("PASS X11 monitor layout and same-size hotplug")


def check_watermarks(port):
    d = display.Display()
    screen = d.screen()
    width, height = screen.width_in_pixels, screen.height_in_pixels

    def desktop():
        return screen.root.get_image(0, 0, width, height, X.ZPixmap, 0xFFFFFFFF).data

    def preamble(op, key, position, text, opacity, style=b""):
        if len(style) == 4:
            op |= 0x80
        header = struct.pack(">2sBBBH", b"WM", op, opacity, len(position), len(text))
        return TOKEN.encode() + header + key + position + style + text

    def client(key, position=b"", text=b"", opacity=0, style=b""):
        sock = connect(port, preamble(1, key, position, text, opacity, style))
        sock.sendall(RAW_CURSOR)
        return sock

    def change(key, position=b"", text=b"", opacity=0, reply=b"Y", style=b""):
        with socket.create_connection(("127.0.0.1", port), timeout=2) as control:
            assert receive(control, 12) == b"RFB 003.008\n"
            control.sendall(preamble(2, key, position, text, opacity, style))
            assert control.recv(1) == reply

    frames = {}

    def frame(sock, incremental=False):
        if not incremental:
            frames[sock] = bytearray(width * height * 4)
        update(sock, width, height, frames[sock], incremental)
        return frames[sock][::4]

    clean = desktop()
    alice_key, bob_key = b"A" * 26, b"B" * 26
    blue = bytes((0, 0, 255, 0))
    with client(alice_key) as alice, client(bob_key, b"bottom-right", b"bob", 40, blue) as bob:
        base, mid = clean[::4], width * height // 2
        assert frame(alice) == base
        b = frame(bob)
        assert b[mid:] != base[mid:] and b[:mid] == base[:mid], "unexpected bottom-right watermark"
        assert b != frames[bob][2::4], "initial blue style missing"

        # Even an idle desktop must repaint on an incremental request, on the same socket.
        change(alice_key, b"top-left", "王 (alice)".encode(), 40)
        a = frame(alice, True)
        assert a[:mid] != base[:mid] and a[mid:] == base[mid:], "unexpected top-left watermark"
        change(b"X" * 26, reply=b"N")
        change(alice_key, b"invalid", b"bad", 40, reply=b"")
        assert frame(alice) == a and frame(bob) == b, "failed update changed a watermark"
        change(alice_key, b"bottom-left", b"updated", 70)
        moved = frame(alice, True)
        assert moved[:mid] == base[:mid] and moved[mid:] != base[mid:], "old watermark left behind"
        change(alice_key, b"bottom-left", b"updated", 70, style=blue)
        small = frame(alice, True)
        assert small != frames[alice][2::4], "local color change missing"
        change(alice_key, b"bottom-left", b"updated", 70, style=bytes((0, 0, 255, 48)))
        large = frame(alice, True)
        assert large != small, "local size change missing"
        change(alice_key, b"tile", b"invalid", 70, reply=b"", style=bytes((0, 0, 0, 101)))
        assert frame(alice) == large, "invalid font size replaced the previous watermark"
        change(alice_key, b"bottom-left", b"updated", 70)
        assert frame(alice, True) == moved, "local style did not reset"
        fields = "王 (alice)\nJV-WIN-10-R\n2001:db8::1\n2001:db8::2\nABCDEFGHIJ\n2026-12-29 16:".encode()
        change(alice_key, b"tile", fields + b"01", 60)
        previous = frame(alice, True)
        change(alice_key, b"tile", fields + b"02", 60)
        assert frame(alice, True) != previous, "last line of the local watermark did not update"
        style = struct.pack(">BBBBHHH", 255, 0, 0, 20, 200, 150, 315)
        change(alice_key, b"core", b"Alice\nAsset\nTeam", 70, style=style)
        frame(alice, True)
        assert frames[alice][2::4] != clean[2::4], "Core watermark missing"
        assert all(a >= b for a, b in zip(frames[alice][2::4], clean[2::4])), "wrong Core red"
        assert all(a <= b for a, b in zip(frames[alice][::4], base)), "wrong Core blue"
        change(alice_key, b"core", b"invalid", 70, reply=b"", style=bytes(10))
        change(alice_key)
        assert frame(alice, True) == base, "watermark still visible after disable"
        assert frame(bob) == b, "watermark leaked or accumulated"
        assert desktop() == clean, "watermark changed local desktop"
    if os.getenv("SVNC_TEST_H264") == "1":
        # A watermark edit invalidates the previous video reference picture.
        key = b"V" * 26
        with connect(port, preamble(1, key, b"", b"", 0)) as video:
            video.settimeout(10)
            video.sendall(struct.pack(">BBHi", 2, 0, 1, 50))
            for edit in (None, (b"tile", b"video", 60), (b"", b"", 0)):
                if edit:
                    change(key, *edit)
                video.sendall(struct.pack(">BBHHHH", 3, bool(edit), 0, 0, width, height))
                assert struct.unpack(">BxH", receive(video, 4)) == (0, 1)
                x, y, w, h, enc, length, flags = struct.unpack(">HHHHiII", receive(video, 20))
                assert (x, y, w, h, enc) == (0, 0, width, height, 50)
                assert flags & 2 and 0 < length <= 16 * 1024 * 1024
                units = receive(video, length).split(b"\x00\x00\x01")[1:]
                assert {5, 7, 8} <= {unit[0] & 31 for unit in units if unit}, "missing IDR/SPS/PPS"
        print("PASS live H.264 watermark refresh")
    d.close()
    print("PASS per-client live watermarks")


def check(port):
    d = display.Display()
    screen = d.screen()
    root = screen.root
    width, height = screen.width_in_pixels, screen.height_in_pixels
    pixels = bytearray(width * height * 4)
    window = root.create_window(31, 47, 183, 97, 0, screen.root_depth, X.InputOutput,
                                X.CopyFromParent, background_pixel=0x19745F)
    window.map()
    d.sync()
    with connect(port) as sock:
        sock.sendall(RAW_CURSOR)

        def verify(incremental):
            d.sync()
            expected = root.get_image(0, 0, width, height, X.ZPixmap, 0xFFFFFFFF).data
            update(sock, width, height, pixels, incremental)
            for channel in range(3):
                assert pixels[channel::4] == expected[channel::4], "stale or misplaced pixels"

        verify(False)
        gc = window.create_gc(foreground=0xFEFAEE)
        window.draw_text(gc, 13, 27, "X11 capture")
        verify(True)
        window.copy_area(gc, window, 0, 12, 183, 85, 0, 0)
        verify(True)
        cover = root.create_window(54, 51, 71, 43, 0, screen.root_depth, X.InputOutput,
                                   X.CopyFromParent, background_pixel=0xDD5522)
        cover.map()
        verify(True)
        cover.destroy()
        verify(True)
        window.configure(x=width - 183, y=height - 97)
        verify(True)
        window.fill_rectangle(gc, 182, 96, 1, 1)
        verify(True)
        window.unmap()
        verify(True)
    print("PASS X11 capture, DAMAGE available =", d.has_extension("DAMAGE"))
    d.close()


if __name__ == "__main__":
    if os.getenv("JUMPVNC_CAPTURE_SMOKE_XVFB") != "1":
        raise SystemExit("Run in a disposable Xvfb with JUMPVNC_CAPTURE_SMOKE_XVFB=1")
    with tempfile.NamedTemporaryFile() as password:
        password.write(PASSWORD)
        password.flush()
        for verify, args in [(check, []), (check_monitors, []), (check_watermarks, ["--watermark"])]:
            with socket.socket() as reserving:
                reserving.bind(("127.0.0.1", 0))
                port = reserving.getsockname()[1]
            with subprocess.Popen([sys.argv[1], "--listen", f"127.0.0.1:{port}",
                                   "--password-file", password.name, *args],
                                  env=dict(os.environ, JUMPVNC_WATERMARK_TOKEN=TOKEN)) as server:
                try:
                    verify(port)
                finally:
                    server.terminate()
