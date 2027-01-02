#!/usr/bin/env python3
"""Produce deterministic archives from a clean, committed checkout (Python 3.12+)."""
from __future__ import annotations

import argparse
import gzip
import hashlib
import io
import os
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile


ROOT = Path(__file__).resolve().parents[1]
APP = "github.com/wxen/pathloom-chain/cmd/pathloom"


def git(*args: str) -> bytes:
    return subprocess.check_output(["git", *args], cwd=ROOT)


def sha(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def check_build(program: Path, work: Path, env: dict[str, str]) -> None:
    compiled = subprocess.check_output(["go", "version", "-m", str(program)],
                                       cwd=work, env=env, text=True).splitlines()
    if not any(line.strip() == "path\t" + APP for line in compiled):
        raise ValueError("unexpected executable")
    expected = {}
    for row in (work / "third_party/modules.tsv").read_text().splitlines()[1:]:
        module, version, _, _, digest = row.split()
        expected[module] = (version, digest)
    selected = {}
    for line in compiled[1:]:
        raw = line.split()
        if not raw:
            continue
        if raw[0] == "=>":
            raise ValueError("release must not use locally replaced modules")
        if raw[0] == "dep":
            selected[raw[1]] = tuple(raw[2:])
    if expected != selected:
        raise ValueError("dependency set differs from third-party notices")
    for row in (work / "third_party/SHA256SUMS").read_text().splitlines():
        digest, name = row.split()
        if sha(work / "third_party" / name) != digest:
            raise ValueError("notice digest does not match")


def make_archive(target: Path, prefix: str, files: dict[str, bytes], epoch: int) -> None:
    with target.open("xb") as raw, gzip.GzipFile(mode="wb", fileobj=raw, filename="", mtime=0) as compressed:
        with tarfile.open(fileobj=compressed, mode="w|", format=tarfile.USTAR_FORMAT) as tar:
            for name in sorted(files):
                info = tarfile.TarInfo(prefix + "/" + name)
                info.size, info.mtime = len(files[name]), epoch
                info.mode = 0o755 if name.startswith("bin/") or name.endswith((".py", ".sh")) else 0o644
                tar.addfile(info, io.BytesIO(files[name]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, default=ROOT / "dist")
    args = parser.parse_args()
    if git("status", "--porcelain", "--untracked-files=normal"):
        raise SystemExit("Refusing to package uncommitted changes")
    commit = git("rev-parse", "HEAD").decode().strip()
    stamp = int(git("show", "-s", "--format=%ct", "HEAD"))
    tree = git("archive", "--format=tar", "HEAD")
    env = dict(os.environ, GOWORK="off", GOTOOLCHAIN="local", CGO_ENABLED="0", GOOS="linux", GOFLAGS="")
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        with tarfile.open(fileobj=io.BytesIO(tree)) as src:
            if any(not m.isfile() and not m.isdir() for m in src):
                raise SystemExit("Only ordinary files and directories are permitted")
            src.extractall(work, filter="data")
        version = re.search(r"^## ([0-9]+\.[0-9]+\.[0-9]+) ", (work / "CHANGELOG.md").read_text(), re.M)
        if not version:
            raise SystemExit("missing version")
        release = "pathloom-chain-v" + version[1]
        files = {p.relative_to(work).as_posix():p.read_bytes() for p in work.rglob("*") if p.is_file()}
        files["COMMIT"] = (commit + "\n").encode()
        output = args.out.resolve() / release
        if output.exists():
            raise SystemExit("Choose a new --out directory to preserve the prior release")
        args.out.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(dir=args.out) as staging:
            staged = Path(staging) / release
            staged.mkdir()
            make_archive(staged / (release + "-source.tar.gz"), release, files, stamp)
            for arch in ("amd64", "arm64"):
                executable = work / ("pathloom-linux-" + arch)
                buildenv = dict(env, GOARCH=arch)
                subprocess.run(["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o",
                                str(executable), "./cmd/pathloom"], check=True, cwd=work, env=buildenv)
                check_build(executable, work, buildenv)
                helper = work / ("pathloom-check-linux-" + arch)
                subprocess.run(["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o",
                                str(helper), "./cmd/pathloom-check"], check=True, cwd=work, env=buildenv)
                metadata = subprocess.check_output(["go", "version", "-m", str(helper)],
                                                   cwd=work, env=buildenv, text=True)
                if not any(row.strip()=="path\t"+APP+"-check" for row in metadata.splitlines()):
                    raise ValueError("unexpected diagnostic executable")
                # Keep the operator bundle focused on runtime and deployment.
                # Source, UI test fixtures and separate SDKs have their own archives.
                packaged = {p: b for p, b in files.items()
                            if p.startswith(("deploy/", "docs/", "examples/", "third_party/"))
                            or p in {"LICENSE", "LICENSING.md", "SECURITY.md", "CHANGELOG.md", "COMMIT",
                                     "README.md", "README.zh-CN.md", "compatibility/README.md",
                                     "compatibility/README.zh-CN.md", "ipv4/README.md", "ipv4/README.zh-CN.md",
                                     "ipv4/GATEWAY.md", "ipv4/GATEWAY.zh-CN.md", "ipv4/SDK.md",
                                     "ipv4/sdk/README.md", "ipv4/sdk/README.zh-CN.md",
                                     "sdk/request-proxy/README.md", "sdk/request-proxy/README.zh-CN.md"}}
                packaged["START-HERE.md"] = files["deploy/START-HERE.md"].replace(b"](../docs/",b"](docs/")
                for program in (executable, helper):
                    packaged["bin/" + program.name] = program.read_bytes()
                packaged["BINARY.sha256"] = "".join(
                    sha(program) + "  bin/" + program.name + "\n"
                    for program in (executable, helper)
                ).encode()
                make_archive(staged / (release + "-linux-" + arch + ".tar.gz"), release, packaged, stamp)
            entries = [sha(f) + "  " + f.name for f in sorted(staged.glob("*.tar.gz"))]
            (staged / "SHA256SUMS").write_text("\n".join(entries)+"\n")
            staged.rename(output)
        print(output)


if __name__ == "__main__":
    main()
