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
        # Separate the cursor from the pixels, as XGetImage does.
        sock.sendall(struct.pack(">BBHii", 2, 0, 2, 0, -239))

        def verify(incremental):
            d.sync()
            expected = root.get_image(0, 0, width, height, X.ZPixmap, 0xFFFFFFFF).data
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
        with socket.socket() as reserving:
            reserving.bind(("127.0.0.1", 0))
            port = reserving.getsockname()[1]
        with subprocess.Popen([sys.argv[1], "--listen", f"127.0.0.1:{port}",
                               "--password-file", password.name]) as server:
            try:
                check(port)
            finally:
                server.terminate()
