"""Start a disposable loopback hub for the nodes UI test. No production inputs."""
import base64
import hmac
import json
import os
from pathlib import Path
import secrets
import shutil
import signal
import socket
import ssl
import subprocess
import sys
import tempfile
import time


ROOT = Path(__file__).resolve().parents[1]
LOOPBACK = "127.0.0.1"


def build(home, env):
    compiler = shutil.which("go")
    if not compiler:
        raise SystemExit("Add Go to PATH")
    binary = home / "pathloom"
    for ext in ("mod", "sum"):
        shutil.copyfile(ROOT / ("go." + ext), home / ("fixture." + ext))
    buildenv = dict(env, GOPROXY="off", GOTOOLCHAIN="local", GOENV="off",
                    GOWORK="off", GOCACHE=str(home / "cache"),
                    GOMODCACHE=os.environ.get("GOMODCACHE", str(Path.home() / "go/pkg/mod")),
                    CGO_ENABLED="0")
    subprocess.run([compiler, "build", "-mod=readonly", "-modfile=" + str(home / "fixture.mod"),
                    "-buildvcs=false", "-trimpath", "-o", binary, "./cmd/pathloom"], check=True,
                   env=buildenv, cwd=ROOT, timeout=180)
    return binary


def prepare(home):
    with socket.socket() as management, socket.socket() as device:
        for sock in (management, device):
            sock.bind((LOOPBACK, 0))
        port = management.getsockname()[1]
        device_port = device.getsockname()[1]
    endpoint = f"{LOOPBACK}:{port}"
    key_file = home / "fixture.key"
    key_file.write_text(secrets.token_hex(32))
    config = {
        "role": "hub", "title": "Local dashboard", "listen": endpoint,
        "hosts": [LOOPBACK], "requireOTP": True,
        "sites": [{"id": "studio", "label": "Fixture", "model": "TL-SG108E",
                   "enabled": [3], "labels": [str(number) for number in range(1, 9)]}],
        "origins": [], "peers": [], "initialPlan": {"rules": [], "default": "deny"},
        "web": {"domains": ["docs.example.org"], "clients": True,
                "endpoint": "https://" + endpoint},
        "nodes": {"keyFile": str(key_file), "devicePort": device_port},
        "upstreams": [{"id": "sample", "label": "Inherited", "provider": "webshare",
                       "transport": "tls", "endpoint": "https://relay.example.org:9443",
                       "domains": ["docs.example.org"]}],
    }
    config_file = home / "fixture.json"
    config_file.write_text(json.dumps(config))
    return ["-config", config_file, "-state", home / "state"], port


def wait_ready(app, home, port):
    trust = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    trust.minimum_version = ssl.TLSVersion.TLSv1_3
    trust.load_verify_locations(cafile=str(home / "owner/local.pem"))
    for attempt in range(100):
        if app.poll() is not None:
            raise SystemExit("Loopback hub exited before startup")
        try:
            with socket.create_connection((LOOPBACK, port), timeout=1) as connection:
                with trust.wrap_socket(connection, server_hostname=LOOPBACK):
                    return
        except ConnectionRefusedError:
            time.sleep(0.05)
    raise SystemExit("Loopback hub did not start")


def temporary_login(home):
    key = (home / "owner/admin.txt").read_text().strip()
    seed = json.loads((home / "state/auth.json").read_bytes())["otp"]
    secret = base64.b32decode(seed)
    digest = hmac.digest(secret, (int(time.time()) // 30).to_bytes(8, "big"), "sha1")
    offset = digest[-1] & 15
    code = int.from_bytes(digest[offset:offset + 4], "big") & 0x7fffffff
    return json.dumps({"key": key, "otp": f"{code % 1000000:06}"}).encode()


def main():
    if len(sys.argv) != 1 or os.getuid() == 0:
        raise SystemExit(2)
    node = shutil.which("node")
    if not node:
        raise SystemExit("Add Node.js to PATH")
    os.umask(0o077)
    with tempfile.TemporaryDirectory(prefix="pathloom-nodes-", dir="/tmp") as tmp:
        home = Path(tmp).resolve()
        env = dict(PATH="/usr/bin:/bin:/usr/sbin:/sbin", HOME=str(home),
                   XDG_CONFIG_HOME=str(home / "prefs"), XDG_CACHE_HOME=str(home / "scratch"),
                   TMPDIR=str(home), LANG="en_US.UTF-8")
        binary = build(home, env)
        options, port = prepare(home)
        process = dict(cwd=home, env=env, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
        subprocess.run([binary, "init", *options, "-bundle", home / "owner"], **process,
                       check=True, timeout=20)
        with subprocess.Popen([binary, "serve", *options], **process) as hub:
            try:
                wait_ready(hub, home, port)
                with subprocess.Popen([node, ROOT / "scripts/nodes_ui_live.cjs", str(port)],
                                      cwd=home, stdin=subprocess.PIPE, env=env,
                                      start_new_session=True) as browser:
                    try:
                        browser.communicate(input=temporary_login(home), timeout=120)
                    finally:
                        if browser.poll() is None:
                            os.killpg(browser.pid, signal.SIGKILL)
                            browser.wait()
                    if browser.returncode:
                        raise SystemExit("Loopback browser checks failed")
            finally:
                if hub.poll() is None:
                    hub.terminate()
                try:
                    hub.wait(timeout=15)
                except subprocess.TimeoutExpired:
                    hub.kill()
                    hub.wait()
            if hub.returncode:
                raise SystemExit("Loopback server failed to stop")


if __name__ == "__main__":
    main()
