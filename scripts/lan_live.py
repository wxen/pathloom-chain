"""Run a disposable loopback hub and two synthetic LAN gateways.

Usage from the repository root: python3 -I -B -S scripts/lan_live.py
Uses the existing Node UI fixture builder, local Go modules and installed
Playwright. There are no options for a deployed endpoint or existing state.
"""
import base64
import hashlib
import json
import os
from pathlib import Path
import runpy
import secrets
import shutil
import signal
import subprocess
import sys
import tempfile


ROOT = Path(__file__).resolve().parents[1]
FIXTURE = runpy.run_path(str(ROOT / "scripts/nodes_ui_live.py"))


def register(home):
    tokens = {site: secrets.token_urlsafe(32) for site in ("alpha", "bravo")}
    sites = []
    for site, key in tokens.items():
        digest = base64.urlsafe_b64encode(hashlib.sha256(key.encode()).digest())
        sites.append({"id": site, "name": "Demo " + site, "write": site == "alpha",
                      "digest": digest.rstrip(b"=").decode()})
    with (home / "state/lan.v1.json").open("x") as target:
        json.dump({"schema": 1, "sites": sites}, target)
    return tokens


def exercise(home, env, port, tokens):
    node = shutil.which("node")
    if not node:
        raise SystemExit("Node.js is required")
    payload = json.loads(FIXTURE["temporary_login"](home))
    payload["sites"] = tokens
    with subprocess.Popen([node, ROOT / "scripts/lan_live.cjs", str(port)],
                          cwd=home, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          env=env, start_new_session=True) as browser:
        try:
            summary, _ = browser.communicate(input=json.dumps(payload).encode(), timeout=110)
        finally:
            if browser.poll() is None:
                os.killpg(browser.pid, signal.SIGKILL)
                browser.wait()
        if browser.returncode:
            raise SystemExit("Loopback LAN UI failed")
    return json.loads(summary)


def main():
    if len(sys.argv) != 1 or os.getuid() == 0:
        raise SystemExit(2)
    os.umask(0o077)
    with tempfile.TemporaryDirectory(prefix="pathloom-lan-", dir="/tmp") as tmp:
        home = Path(tmp).resolve()
        env = dict(PATH="/usr/bin:/bin:/usr/sbin:/sbin", HOME=str(home), TMPDIR=str(home),
                   XDG_CONFIG_HOME=str(home / "prefs"), XDG_CACHE_HOME=str(home / "scratch"),
                   LANG="en_US.UTF-8")
        binary = FIXTURE["build"](home, env)
        options, port = FIXTURE["prepare"](home)
        config = home / "fixture.json"
        data = json.loads(config.read_bytes())
        if data["listen"] != f"127.0.0.1:{port}" or data.get("acme"):
            raise SystemExit("The test requires loopback listeners")
        data["upstreams"] = []
        config.write_text(json.dumps(data))
        process = dict(cwd=home, env=env, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
        subprocess.run([binary, "init", *options, "-bundle", home / "owner"],
                       check=True, timeout=20, **process)
        tokens = register(home)
        with subprocess.Popen([binary, "serve", *options], **process) as hub:
            try:
                FIXTURE["wait_ready"](hub, home, port)
                result = exercise(home, env, port, tokens)
            finally:
                if hub.poll() is None:
                    hub.terminate()
                try:
                    hub.wait(timeout=15)
                except subprocess.TimeoutExpired:
                    hub.kill()
                    hub.wait()
            if hub.returncode:
                raise SystemExit("Loopback server did not stop cleanly")
    if home.exists():
        raise SystemExit("Temporary directory not removed")
    print(json.dumps(dict(result, cleaned=True), sort_keys=True))


if __name__ == "__main__":
    main()
