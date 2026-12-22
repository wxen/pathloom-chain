"""Assemble an explicit source-only archive in an independent local directory."""
from __future__ import annotations

import argparse
from hashlib import sha256
import io
import json
import os
from pathlib import Path
import re
import stat
import tempfile
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

BASE = Path(__file__).resolve().parent
FILES = (
    ".gitignore", "LICENSE", "README.md", "README.zh-CN.md", "DESIGN.md",
    "package.json", "package-lock.json", "index.mjs", "index.d.mts", "service.schema.json",
    "examples/api.mjs", "examples/mcp.mjs", "examples/probe.mjs",
    "test/lab.mjs", "test/network.test.mjs", "test/examples.test.mjs", "test/usage.mts", "package_sdk.py"
)
MANIFEST = "MANIFEST.sha256"
ARCHIVE = "request-proxy-sdk.zip"
FORBIDDEN = (
    rb"https://(?:client|pn)-[A-Za-z0-9_-]{12,}:[A-Za-z0-9_-]{24,}@",
    rb"/subscriptions/[A-Za-z0-9_-]{16}/[A-Za-z0-9_-]{43}",
    rb"-----BEGIN [A-Z ]*PRIVATE KEY-----",
    rb"https://[A-Za-z0-9_-]+:[A-Za-z0-9_-]+@(?!localhost\b|[A-Za-z0-9.-]+\.test\b|[A-Za-z0-9.-]+\.example\b)",
)


def check(ok):
    if not ok:
        raise SystemExit("Refused unexpected SDK input, output, or modified local file.")


def digest(data):
    return sha256(data).hexdigest()


def source_files():
    files = {}
    for name in FILES:
        source = BASE / name
        info = source.lstat()
        check(source.resolve() == source and stat.S_ISREG(info.st_mode) and info.st_size <= 1024 * 1024)
        data = source.read_bytes()
        check(not any(re.search(pattern, data) for pattern in FORBIDDEN))
        files[name] = data
    package = json.loads(files["package.json"])
    lock = json.loads(files["package-lock.json"])
    check(package["name"] == lock["name"] == lock["packages"][""]["name"] == "@pathloom/request-proxy")
    check(package["version"] == lock["version"] == lock["packages"][""]["version"])
    check(package["dependencies"] == lock["packages"][""]["dependencies"])
    check(package["devDependencies"] == lock["packages"][""]["devDependencies"])
    for name, module in lock["packages"].items():
        if name:
            check(module["resolved"].startswith("https://registry.npmjs.org/"))
            check(module["integrity"].startswith("sha512-"))
    files[MANIFEST] = "".join(f"{digest(data)}  {name}\n" for name, data in files.items()).encode()
    return files


def archive_bytes(files):
    buffer = io.BytesIO()
    with ZipFile(buffer, "w") as archive:
        for name, data in files.items():
            item = ZipInfo("request-proxy/" + name, date_time=(2026, 1, 1, 0, 0, 0))
            item.create_system = 3
            item.external_attr = (stat.S_IFREG | 0o600) << 16
            archive.writestr(item, data, compress_type=ZIP_DEFLATED)
    with ZipFile(buffer) as archive:
        check(archive.namelist() == ["request-proxy/" + name for name in files])
        check(archive.testzip() is None)
        check(all(archive.read("request-proxy/" + name) == data for name, data in files.items()))
    return buffer.getvalue()


def existing(path):
    try:
        info = path.lstat()
    except FileNotFoundError:
        return None
    check(stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid() and info.st_nlink == 1)
    check(info.st_size <= 1024 * 1024)
    return path.read_bytes()


def build(folder):
    folder = folder.absolute()
    check(not folder.is_symlink())
    folder.mkdir(mode=0o700, parents=True, exist_ok=True)
    folder = folder.resolve()
    check(folder != BASE and not folder.is_relative_to(BASE))
    check(folder.name != "credentials" and folder.stat().st_uid == os.getuid())
    for subdir in ("examples", "test"):
        path = folder / subdir
        path.mkdir(mode=0o700, exist_ok=True)
        check(path.resolve() == path and path.stat().st_uid == os.getuid())
    files = source_files()
    payload = archive_bytes(files)
    old_manifest = existing(folder / MANIFEST)
    previous = {}
    if old_manifest is not None:
        for row in old_manifest.decode().splitlines():
            checksum, name = row.split("  ", 1)
            check(name in FILES and re.fullmatch("[0-9a-f]{64}", checksum))
            previous[name] = checksum
    for name in FILES:
        current = existing(folder / name)
        check(current is None or current == files[name] or previous.get(name) == digest(current))
    old_archive = existing(folder / ARCHIVE)
    if old_archive is not None and old_archive != payload:
        check(old_manifest is not None)
        with ZipFile(io.BytesIO(old_archive)) as archive:
            check(set(archive.namelist()) == {"request-proxy/" + name for name in (*previous, MANIFEST)})
            check(archive.read("request-proxy/" + MANIFEST) == old_manifest)
            check(all(digest(archive.read("request-proxy/" + name)) == expected for name, expected in previous.items()))
    with tempfile.TemporaryDirectory(prefix=".request-proxy-sdk-", dir=folder) as draft:
        for name, data in {**files, ARCHIVE: payload}.items():
            output = Path(draft) / Path(name).name
            output.write_bytes(data)
            output.chmod(0o600)
            output.replace(folder / name)
    check(all((folder / name).read_bytes() == data for name, data in files.items()))
    print(json.dumps({"files": len(files), "archive": ARCHIVE, "sha256": digest(payload)}))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    build(parser.parse_args().output)
