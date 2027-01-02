#!/usr/bin/env python3
"""Build offline, allowlisted Pathloom IPv4 archives in an isolated source tree."""
import argparse
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import tarfile
import tempfile
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

BASE = Path(__file__).resolve().parent
VERSION = "0.1.0"
NAME = "pathloom-ipv4-v" + VERSION
MODULE = "github.com/wxen/pathloom-chain"
SYS = "golang.org/x/sys v0.51.0"
SDK = ("client.go", "codec.go", "config.go", "gateway.go", "keys.go", "registry.go",
       "service.go", "example_test.go", "gateway_test.go", "registry_test.go")
CLI = tuple("cmd/pathloom-ipv4/" + n for n in
            ("main.go", "files.go", "private_unix.go", "private_windows.go", "main_test.go"))
DOCS = ("LICENSE", "README.md", "README.zh-CN.md", "SDK.md", "GATEWAY.md", "GATEWAY.zh-CN.md")
NODE = ("sdk/LICENSE", "sdk/README.md", "sdk/README.zh-CN.md", "sdk/package.json", "sdk/index.mjs", "sdk/index.d.mts")
LINUX = ("gateway-linux.py", "pathloom-ipv4.service", "sync-peers.sh", "tests/check-linux.sh",
         "tests/traffic-linux.sh", "tests/controller-linux.sh", "tests/controller_test.py")
EXTRA = ("Makefile", ".gitignore", "package.py", "tests/sdk.test.mjs", "tests/usage.mts")
TERMS = ("third_party/go/LICENSE", "third_party/go/NOTICES", "third_party/go/PATENTS")
FORBID = (
    rb"-----BEGIN [A-Z ]*PRIVATE KEY-----",
    rb"PrivateKey\s*=\s*[a-zA-Z0-9+/]{43}=",
    rb"https?://[^/\s:@]+:[^/\s@]+@",
    rb"/U" rb"sers/[^/\s]+/", rb"/h" rb"ome/[^/\s]+/",
    rb"/subscriptions/[a-zA-Z0-9_-]{12,}/[a-zA-Z0-9_-]{32,}",
)


def check(condition, message):
    if not condition:
        raise SystemExit(message)


def read(path):
    info = path.lstat()
    check(path.resolve() == path and stat.S_ISREG(info.st_mode) and info.st_size <= 2**20,
          "Unexpected input type or size for " + path.name)
    raw = path.read_bytes()
    check(not any(re.search(pattern, raw) for pattern in FORBID), "Private-looking source input in " + path.name)
    return raw


def sha(data):
    return hashlib.sha256(data).hexdigest()


def manifest(files):
    return "".join(sha(data) + "  " + name + "\n" for name, data in sorted(files.items())).encode()


def executable(name):
    return name.startswith("bin/") or name.endswith((".sh", "gateway-linux.py"))


def archive(directory, name, files, kind="tar.gz", npm=False):
    target = directory / (name + "." + kind)
    prefix = "package" if npm else name
    entries = dict(files)
    if not npm:
        entries["MANIFEST.sha256"] = manifest(entries)
    entries = {prefix + "/" + n: x for n, x in sorted(entries.items())}
    if kind == "zip":
        with ZipFile(target, "x") as out:
            for n, data in entries.items():
                item = ZipInfo(n, date_time=(2027, 1, 2, 0, 0, 0))
                item.create_system = 3
                item.external_attr = (stat.S_IFREG | (0o755 if executable(n.split("/", 1)[1]) else 0o644)) << 16
                out.writestr(item, data, compress_type=ZIP_DEFLATED)
        with ZipFile(target) as verify:
            check(verify.testzip() is None and verify.namelist() == list(entries) and
                  all(verify.read(k) == v for k, v in entries.items()), "ZIP verification failed")
    else:
        with target.open("xb") as raw, gzip.GzipFile(filename="", fileobj=raw, mode="wb", mtime=0) as gz:
            with tarfile.open(fileobj=gz, mode="w|", format=tarfile.USTAR_FORMAT) as out:
                for n, data in entries.items():
                    item = tarfile.TarInfo(n)
                    item.size = len(data)
                    item.mode = 0o755 if executable(n.split("/", 1)[1]) else 0o644
                    out.addfile(item, io.BytesIO(data))
        with tarfile.open(target) as verify:
            check(verify.getnames() == list(entries) and all(m.isfile() for m in verify.getmembers()) and
                  all(verify.extractfile(k).read() == v for k, v in entries.items()), "Tar verification failed")
    return target


def materialize(directory, files):
    for n, raw in files.items():
        path = directory / n
        path.parent.mkdir(exist_ok=True, parents=True)
        path.write_bytes(raw)


def command(args, cwd, env):
    return subprocess.check_output(args, cwd=cwd, env=env, text=True).strip()


def release(out):
    inputs = {name: read(BASE / name) for name in (*SDK, *CLI, *DOCS, *NODE, *LINUX, *EXTRA)}
    terms = {name: read(BASE.parent / name) for name in TERMS}
    check(inputs["LICENSE"] == inputs["sdk/LICENSE"], "Project licenses differ")
    package = json.loads(inputs["sdk/package.json"])
    check(package["name"] == "@pathloom/ipv4" and package["version"] == VERSION, "SDK version mismatch")
    sums = read(BASE.parent / "go.sum").decode().splitlines()
    sys_sums = [s for s in sums if s.startswith(SYS + " ") or s.startswith(SYS + "/go.mod ")]
    check(len(sys_sums) == 2 and SYS in read(BASE.parent / "go.mod").decode(), "Unexpected module selection")
    source = {"ipv4/" + name: raw for name, raw in inputs.items()}
    source.update(terms)
    source["go.mod"] = f"module {MODULE}\n\ngo 1.26.0\n\nrequire {SYS}\n".encode()
    source["go.sum"] = ("\n".join(sys_sums) + "\n").encode()
    source["LICENSE"] = inputs["LICENSE"]
    source["README.md"] = b"# Pathloom IPv4\n\n[English](ipv4/README.md) / [Chinese](ipv4/README.zh-CN.md)\n"
    docs = {n: inputs[n] for n in (*DOCS, *NODE)}
    go_sdk = {n: inputs[n] for n in SDK}
    go_sdk["LICENSE"] = inputs["LICENSE"]
    go_sdk["README.md"] = b"# Pathloom IPv4 Go SDK\n\n" + inputs["SDK.md"].split(b"\n\n", 2)[2]
    go_sdk["go.mod"] = f"module {MODULE}/ipv4\n\ngo 1.26.0\n".encode()
    node_sdk = {n.removeprefix("sdk/"): inputs[n] for n in NODE}
    out.mkdir(parents=True, exist_ok=True)
    final = out / NAME
    check(not final.exists(), "Use a new --out directory to preserve the existing release.")
    env = dict(os.environ, GOPROXY="off", GOWORK="off", GOTOOLCHAIN="local", GOFLAGS="", CGO_ENABLED="0")
    with tempfile.TemporaryDirectory(dir=out) as tmp:
        tmp = Path(tmp)
        checkout = tmp / "source"
        materialize(checkout, source)
        materialize(tmp / "sdk", go_sdk)
        stage = tmp / NAME
        stage.mkdir()
        command(["go", "test", "-buildvcs=false", "./..."], tmp / "sdk", env)
        command(["go", "test", "-buildvcs=false", "./..."], checkout, env)
        version = command(["go", "env", "GOVERSION"], checkout, env)
        goroot = Path(command(["go", "env", "GOROOT"], checkout, env))
        for term in ("LICENSE", "PATENTS"):
            check(read(goroot / term) == terms["third_party/go/" + term], "Review Go notices before packaging.")
        info = {"version": VERSION, "toolchain": version, "binaries": {}}
        archive(stage, NAME + "-source", source, "zip")
        archive(stage, NAME + "-go-sdk", go_sdk, "zip")
        npm = archive(stage, NAME + "-node-sdk", node_sdk, "tgz", npm=True)
        smoke = tmp / "npm-smoke"
        smoke.mkdir()
        local = dict(env, HOME=str(smoke), npm_config_userconfig=str(smoke / "empty.npmrc"),
                     npm_config_cache=str(smoke / "cache"), npm_config_offline="true")
        command(["npm", "install", "--offline", "--ignore-scripts", "--no-fund", "--no-audit", str(npm)], smoke, local)
        command(["node", "--input-type=module", "-e",
                 "import {IPv4Admin,writeProfile} from '@pathloom/ipv4'; if(!IPv4Admin||!writeProfile) process.exit(1)"], smoke, local)
        native = command(["go", "env", "GOOS", "GOARCH"], checkout, env).splitlines()
        for system in ("linux", "darwin", "windows"):
            for arch in ("amd64", "arm64"):
                target = system + "-" + arch
                binary = "pathloom-ipv4" + (".exe" if system == "windows" else "")
                executable_path = tmp / binary
                selected = dict(env, GOOS=system, GOARCH=arch)
                command(["go", "build", "-trimpath", "-buildvcs=false", "-mod=readonly", "-ldflags=-s -w",
                         "-o", str(executable_path), "./ipv4/cmd/pathloom-ipv4"], checkout, selected)
                metadata = command(["go", "version", "-m", str(executable_path)], checkout, env)
                check("path\t" + MODULE + "/ipv4/cmd/pathloom-ipv4" in metadata
                      and "GOOS=" + system in metadata and "GOARCH=" + arch in metadata and "=>" not in metadata,
                      "Unexpected binary metadata")
                deps = [" ".join(line.split()[1:]) for line in metadata.splitlines() if line.strip().startswith("dep\t")]
                check(deps == ([sys_sums[0]] if system == "windows" else []), "Unexpected module in binary")
                payload = executable_path.read_bytes()
                check(str(BASE).encode() not in payload and str(Path.home()).encode() not in payload,
                      "Unexpected build path in binary")
                info["binaries"][target] = sha(payload)
                if [system, arch] == native:
                    check(command([str(executable_path), "version"], tmp, env) == VERSION, "Program version mismatch")
                    check(json.loads(command([str(executable_path), "demo"], tmp, env))["capacity"]["active"] == 2,
                          "Native binary failed its offline rehearsal")
                files = {**docs, **terms, "bin/" + binary: payload}
                if system == "linux":
                    files.update({n: inputs[n] for n in LINUX})
                archive(stage, NAME + "-" + target, files, "zip" if system == "windows" else "tar.gz")
        (stage / "BUILD.json").write_text(json.dumps(info, indent=2, sort_keys=True) + "\n")
        (stage / "SHA256SUMS").write_bytes(manifest({p.name: p.read_bytes() for p in stage.iterdir()}))
        stage.rename(final)
    print(final)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, default=BASE / "dist")
    release(parser.parse_args().out.resolve())
