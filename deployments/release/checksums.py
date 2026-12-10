"""Publish one sha256sum-compatible manifest for the uploaded release packages."""

import hashlib
import json
import re
import subprocess
import sys
import tempfile
from pathlib import Path


def gh(*args):
    return subprocess.check_output(["gh", *args])


def make_manifest(assets):
    lines = []
    for name, asset in sorted(assets.items()):
        if name == "SHA256SUMS" or name.endswith(".sha256"):
            continue
        digest = asset.get("digest") or ""
        if asset["state"] != "uploaded" or not re.fullmatch(r"sha256:[0-9a-f]{64}", digest):
            raise ValueError(f"Missing uploaded SHA-256 digest for {name}")
        if any(char in name for char in "\r\n\\/"):
            raise ValueError(f"Invalid release filename: {name!r}")
        lines.append(f"{digest[7:]}  {name}\n")
    if not lines:
        raise ValueError("No packages found in release")
    return "".join(lines).encode()


def publish(tag):
    release = gh("release", "view", tag, "--json", "apiUrl", "--jq", ".apiUrl").decode().strip()
    pages = json.loads(gh("api", "--paginate", "--slurp", f"{release}/assets?per_page=100"))
    assets = {asset["name"]: asset for page in pages for asset in page}
    manifest = make_manifest(assets)
    expected_digest = "sha256:" + hashlib.sha256(manifest).hexdigest()
    if assets.get("SHA256SUMS", {}).get("digest") != expected_digest:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp, "SHA256SUMS")
            path.write_bytes(manifest)
            gh("release", "upload", tag, str(path), "--clobber")

    if gh("release", "download", tag, "--pattern", "SHA256SUMS", "--output", "-") != manifest:
        raise ValueError("Uploaded SHA256SUMS differs from the release manifest")
    for name, asset in assets.items():
        if name.endswith(".sha256") and name.removesuffix(".sha256") in assets:
            gh("api", "--method", "DELETE", asset["url"])


if __name__ == "__main__":
    publish(sys.argv[1])
