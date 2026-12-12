"""Regenerate the x64 Go resource object using Pillow, llvm-rc and llvm-cvtres."""
from pathlib import Path
from subprocess import run
from tempfile import TemporaryDirectory

from PIL import Image

root = Path(__file__).resolve().parents[2]
output = root / "cmd/server/icon_windows_amd64.syso"
with TemporaryDirectory() as work:
    folder = Path(work)
    with Image.open(root / "docs/images/jumpvnc-icon.png") as image:
        image.save(folder / "server.ico", sizes=[(n, n) for n in (16, 20, 24, 32, 40, 48, 64, 256)])
    (folder / "icon.rc").write_text('1 ICON "server.ico"\n', encoding="ascii")
    run(["llvm-rc", "/no-preprocess", "/FO", "icon.res", "icon.rc"], cwd=work, check=True)
    run(["llvm-cvtres", "/machine:x64", "/timestamp:0", f"/out:{output}", "icon.res"], cwd=work, check=True)
