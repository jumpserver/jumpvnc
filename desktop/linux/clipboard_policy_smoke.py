#!/usr/bin/env python3
"""Exercise real X11 clipboard policy against a raw, unmodified RFB client.

Run inside a disposable Xvfb desktop, with xclip and OpenSSL 3 installed:
  JUMPVNC_CLIPBOARD_SMOKE_XVFB=1 xvfb-run -a python3 clipboard_policy_smoke.py /path/to/svnc-desktop
"""
import os
import socket
import struct
import subprocess
import sys
import tempfile
import time
import zlib

CAPS, REQUEST, PEEK, NOTIFY, PROVIDE = (1 << n for n in range(24, 29))
PASSWORD = b"test1234"


def receive(sock, n):
    data = bytearray()
    while len(data) < n:
        part = sock.recv(n - len(data))
        if not part:
            raise EOFError("RFB socket closed")
        data.extend(part)
    return bytes(data)


def client_cut(sock, data, extended=False):
    sock.sendall(struct.pack(">B3xi", 6, -len(data) if extended else len(data)) + data)


def flag_message(sock, flags, payload=b""):
    client_cut(sock, struct.pack(">I", flags) + payload, True)


def connect(port, preamble=b""):
    for _ in range(100):
        try:
            sock = socket.create_connection(("127.0.0.1", port), timeout=1)
            break
        except OSError:
            time.sleep(.05)
    else:
        raise RuntimeError("backend did not start")
    if preamble:
        sock.sendall(preamble)
    assert receive(sock, 12) == b"RFB 003.008\n"
    sock.sendall(b"RFB 003.008\n")
    assert 2 in receive(sock, receive(sock, 1)[0])
    sock.sendall(b"\x02")
    challenge = receive(sock, 16)
    key = bytes(int(f"{b:08b}"[::-1], 2) for b in PASSWORD)
    response = subprocess.check_output(["openssl", "enc", "-des-ecb", "-provider", "legacy", "-nopad", "-K", key.hex()], input=challenge)
    sock.sendall(response)
    assert receive(sock, 4) == b"\x00" * 4
    sock.sendall(b"\x01")
    init = receive(sock, 24)
    assert init[4] == 32
    receive(sock, struct.unpack(">I", init[-4:])[0])
    return sock


def local_clipboard(text=None):
    args = ["xclip", "-selection", "clipboard"]
    if text is None:
        return subprocess.check_output(args + ["-o"]).decode()
    subprocess.run(args + ["-i"], input=text.encode(), stdout=subprocess.DEVNULL,
                   stderr=subprocess.DEVNULL, check=True)


def remote_clipboard(sock, expected, allow, extended):
    local_clipboard(expected)
    # The backend waits for the first framebuffer update before publishing a selection.
    sock.sendall(struct.pack(">BBHHHH", 3, 0, 0, 0, 1, 1))
    framed = False
    deadline = time.monotonic() + 1.5
    saw = False
    while not (framed and saw) and time.monotonic() < deadline:
        sock.settimeout(max(.01, deadline - time.monotonic()))
        try:
            kind = receive(sock, 1)[0]
        except socket.timeout:
            break
        if kind == 0:
            count = struct.unpack(">xH", receive(sock, 3))[0]
            for _ in range(count):
                width, height, encoding = struct.unpack(">4xHHi", receive(sock, 12))
                assert encoding == 0
                receive(sock, width * height * 4)
            framed = True
            if extended and not allow:
                flag_message(sock, PEEK)
                flag_message(sock, REQUEST | 1)
            continue
        assert kind == 3, f"unexpected RFB message {kind}"
        size = struct.unpack(">3xi", receive(sock, 7))[0]
        payload = receive(sock, abs(size))
        if size < 0:
            flags = struct.unpack(">I", payload[:4])[0]
            if flags & CAPS:
                continue
            if flags & NOTIFY:
                assert allow, "received a prohibited clipboard notification"
                flag_message(sock, REQUEST | 1)
                continue
            assert flags == PROVIDE | 1
            clear = zlib.decompress(payload[4:])
            n = struct.unpack(">I", clear[:4])[0]
            assert n == len(clear) - 4
            text = clear[4:].rstrip(b"\x00").decode()
        else:
            text = payload.decode("latin1")
        assert allow, "received a prohibited remote clipboard: " + repr(text)
        if text == expected:
            saw = True
    assert framed, "did not receive the initial framebuffer update"
    assert saw == allow, f"expected remote clipboard allowed={allow}, got={saw}, extended={extended}"


def case(binary, password_file, flags, to_remote, to_local, extended):
    with socket.socket() as reserving:
        reserving.bind(("127.0.0.1", 0))
        port = reserving.getsockname()[1]
    local_clipboard("initial")
    with tempfile.TemporaryFile() as log:
        server = subprocess.Popen([binary, "--listen", f"127.0.0.1:{port}",
                                   "--password-file", password_file, *flags], stdout=log, stderr=log)
        try:
            with connect(port) as sock:
                encodings = [0, -1063131698] if extended else [0]  # Raw, optional ExtendedClipboard.
                sock.sendall(struct.pack(">BBH" + "i" * len(encodings), 2, 0, len(encodings), *encodings))
                if extended:
                    # Zero requests Notify/Request. Nonzero accepts unsolicited Provide.
                    maximum = 0 if extended == "notify" else 65536
                    flag_message(sock, CAPS | REQUEST | PEEK | NOTIFY | PROVIDE | 1, struct.pack(">I", maximum))
                remote = "remote 中文 😀" if extended else "remote café"
                remote_clipboard(sock, remote, to_local, extended)
                sent = "local 中文 😀" if extended else "local café"
                if extended:
                    clear = sent.encode() + b"\x00"
                    raw = struct.pack(">I", len(clear)) + clear
                    if extended == "notify":
                        # noVNC flushes the stream without a final trailer.
                        compressor = zlib.compressobj()
                        payload = compressor.compress(raw) + compressor.flush(zlib.Z_FULL_FLUSH)
                    else:
                        payload = zlib.compress(raw)
                    flag_message(sock, PROVIDE | 1, payload)
                else:
                    client_cut(sock, sent.encode("latin1"))
                time.sleep(.3)
                expected = sent if to_remote else remote
                assert local_clipboard() == expected, "incoming direction not enforced"
                if not flags:
                    oversized = b"x" * (64 * 1024 + 1)
                    if extended:
                        raw = struct.pack(">I", len(oversized)) + oversized
                        flag_message(sock, PROVIDE | 1, zlib.compress(raw))
                    else:
                        client_cut(sock, oversized)
                    time.sleep(.3)
                    assert local_clipboard() == expected, "oversized text replaced the clipboard"
        except Exception:
            log.seek(0)
            print(log.read().decode(errors="replace"), file=sys.stderr)
            raise
        finally:
            server.terminate()
            server.wait(timeout=5)
    print(f"PASS extended={extended} toRemote={to_remote} toLocal={to_local} flags={flags}", flush=True)


if __name__ == "__main__":
    # Keep clipboard writes confined to the disposable Xvfb requested above.
    if os.getenv("JUMPVNC_CLIPBOARD_SMOKE_XVFB") != "1":
        raise SystemExit("Run explicitly in a disposable Xvfb: JUMPVNC_CLIPBOARD_SMOKE_XVFB=1 xvfb-run -a python3 ...")
    with tempfile.NamedTemporaryFile() as password_file:
        password_file.write(PASSWORD)
        password_file.flush()
        cases = [([], True, True), (["--disable-clipboard-to-remote"], False, True),
                 (["--disable-clipboard-to-local"], True, False),
                 (["--disable-clipboard-to-remote", "--disable-clipboard-to-local"], False, False),
                 (["--view-only"], False, True),
                 (["--view-only", "--disable-clipboard-to-local"], False, False)]
        for extended in [False, "provide", "notify"]:
            for flags, to_remote, to_local in cases:
                case(sys.argv[1], password_file.name, flags, to_remote, to_local, extended)
