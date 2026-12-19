#!/usr/bin/env python3
"""Offline HTTPS and Unix integration checks. Run after building bin/pathloom.

Only a disposable, loopback-bound site is started. No existing state, user
profiles or credentials are used. The only CONNECT target is an unregistered
.test name. No positive outbound connection is attempted.
"""
import base64
from contextlib import closing, contextmanager
import http.client
from http.cookies import SimpleCookie
import json
import os
from pathlib import Path
import re
import signal
import socket
import ssl
import stat
import subprocess
import sys
import tempfile
import time


ROOT = Path(__file__).resolve().parents[1]
BINARY = ROOT / "bin" / "pathloom"
LOCAL = "127.0.0.1"
UNKNOWN = "unregistered.example.test"
AUTHORITY = UNKNOWN + ":443"
COOKIE = "__Host-pathloom"


class Failure(Exception):
    """Only fixed, non-sensitive messages may reach the console."""


def check(ok, message):
    if not ok:
        raise Failure(message)


class Site:
    def __init__(self, base, port):
        self.base = base
        self.state = base / "state"
        self.owner = base / "owner"
        self.sock = self.state / "workload.sock"
        self.port = port
        self.host = f"{LOCAL}:{port}"
        self.origin = "https://" + self.host
        self.cookie = self.csrf = ""
        self.env = {
            "HOME": str(base), "CURL_HOME": str(base), "XDG_CONFIG_HOME": str(base),
            "PATH": "/usr/bin:/bin:/usr/local/bin", "LC_ALL": "C", "NO_PROXY": "*",
        }
        # Keep one example catalog name only as inert metadata. Never send a
        # request to it. There are no peers, local backends or forwarding rules.
        config = json.loads((ROOT / "examples" / "local-web.json").read_text(encoding="utf-8"))
        switch = config["sites"][0]
        switch["enabled"] = [3]
        switch.pop("checks", None)
        self.target = {"site": switch["id"], "port": 3}
        self.catalog = config["web"]["domains"][0]
        check(self.catalog == "docs.example.org", "unexpected example catalog")
        config = {
            "title": config["title"], "role": "site", "hosts": [LOCAL],
            "listen": self.host, "sites": [switch], "requireOTP": False,
            "origins": [], "peers": [], "initialPlan": {"rules": [], "default": "deny"},
            "web": {"domains": [self.catalog], "clients": True, "workloadSocket": True,
                    "endpoint": self.origin},
        }
        path = base / "fixture.json"
        path.write_text(json.dumps(config), encoding="utf-8")
        self.options = ["-config", str(path), "-state", str(self.state)]
        self.process = dict(cwd=base, env=self.env, stderr=subprocess.DEVNULL)
        init = subprocess.run([str(BINARY), "init", *self.options, "-bundle", str(self.owner)],
                              stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                              timeout=20, **self.process)
        check(init.returncode == 0, "temporary initialization failed")
        cert = self.owner / "local.pem"
        (base / "proxy-ca.pem").write_bytes(cert.read_bytes())
        self.tls = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        self.tls.minimum_version = ssl.TLSVersion.TLSv1_3
        self.tls.load_verify_locations(cafile=str(cert))
        self.tls.set_alpn_protocols(["http/1.1"])

    @contextmanager
    def serving(self):
        child = subprocess.Popen([str(BINARY), "serve", *self.options],
                                 stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL,
                                 **self.process)
        try:
            deadline = time.monotonic() + 10
            while not self.sock.is_socket():
                check(child.poll() is None, "temporary server stopped during startup")
                check(time.monotonic() < deadline, "temporary server startup timed out")
                time.sleep(0.05)
            check(stat.S_IMODE(self.sock.lstat().st_mode) == 0o600, "workload socket permissions")
            self.exchange("GET", "/healthz", 200)
            yield
        finally:
            if child.poll() is None:
                child.terminate()
            try:
                child.wait(timeout=15)
            except subprocess.TimeoutExpired:
                child.kill()
                child.wait(timeout=5)
                raise Failure("temporary server shutdown timed out") from None
        check(child.returncode == 0, "temporary server shutdown failed")
        check(not self.sock.exists(), "workload socket not removed at shutdown")

    def exchange(self, method, path, status, *, unix=False, headers=None, payload=None):
        # Supply a connected socket directly. No DNS, redirect handling,
        # cookie jar, inherited proxy settings or default trust store.
        check(path == AUTHORITY if method == "CONNECT" else path.startswith("/"),
              "unexpected request target")
        fields = {"Host": AUTHORITY if method == "CONNECT" else self.host}
        fields.update(headers or {})
        body = None
        if payload is not None:
            fields.update({"Content-Type": "application/json", "Origin": self.origin})
            body = json.dumps(payload).encode("ascii")
        with socket.socket(socket.AF_UNIX if unix else socket.AF_INET, socket.SOCK_STREAM) as raw:
            raw.settimeout(4)
            raw.connect(str(self.sock) if unix else (LOCAL, self.port))
            with closing(http.client.HTTPConnection(LOCAL, self.port, timeout=4)) as conn:
                conn.auto_open = False
                conn.sock = raw if unix else self.tls.wrap_socket(raw, server_hostname=LOCAL)
                conn.request(method, path, body, fields)
                with conn.getresponse() as response:
                    check(response.status == status,
                          f"{method} expected {status}, received {response.status}")
                    check(response.getheader("Cache-Control") == "no-store", "missing no-store")
                    data = response.read(256 * 1024 + 1)
                    check(len(data) <= 256 * 1024, "unexpected response length")
                    return response.headers, data

    def login(self):
        self.exchange("GET", "/api/state", 401)
        key = (self.owner / "admin.txt").read_text(encoding="ascii").strip()
        headers, _ = self.exchange("POST", "/api/login", 200, payload={"key": key})
        cookie = SimpleCookie(headers["Set-Cookie"])[COOKIE]
        check(cookie["secure"] and cookie["httponly"] and cookie["samesite"] == "Strict",
              "unexpected session cookie attributes")
        self.cookie = cookie.OutputString(attrs=[]).split(";", 1)[0]
        snapshot = self.snapshot()
        self.csrf = snapshot["csrf"]
        check(self.csrf and not snapshot["web"]["frozen"], "missing CSRF or frozen fixture")

    def snapshot(self):
        _, data = self.exchange("GET", "/api/state", 200, headers={"Cookie": self.cookie})
        check(b"proxy-user" not in data and b'"digest"' not in data,
              "management snapshot exposed a client credential")
        return json.loads(data)

    def change(self, action, status=200, csrf=True, **values):
        headers = {"Cookie": self.cookie}
        if csrf:
            headers["X-CSRF-Token"] = self.csrf
        values.setdefault("version", self.snapshot()["version"])
        _, raw = self.exchange("POST", "/api/client/" + action, status, headers=headers, payload=values)
        return json.loads(raw)

    def health(self, allowed):
        _, body = self.exchange("GET", "/healthz", 200 if allowed else 503, unix=True)
        check(json.loads(body) == {"ok": allowed}, "unexpected workload health result")

    def profile(self, response):
        client = response["client"]
        check(client["target"] == self.target and client["domains"] == [self.catalog],
              "wrong authorization scope")
        check(set(response["profiles"]) == {"curl"}, "unexpected private CA export")
        raw = response["profiles"]["curl"].encode("ascii")
        # Validate the full file before handing it to curl. In particular
        # no extra URL, custom headers or alternate endpoint can be inserted.
        lines = raw.decode("ascii").splitlines()
        check(len(lines) == 7 and lines[:5] == [
            'noproxy = ""', 'proto = "=https"', 'proto-redir = "=https"',
            f'proxy = "{self.origin}"', "proxy-basic",
        ] and lines[-1] == 'proxy-cacert = "proxy-ca.pem"', "invalid curl profile options")
        match = re.fullmatch(r'proxy-user = "(client-[A-Za-z0-9_-]{16}):([A-Za-z0-9_-]{43})"', lines[5])
        check(match and match[1] == client["id"], "invalid device credential")
        credentials = (match[1] + ":" + match[2]).encode("ascii")
        auth = "Basic " + base64.b64encode(credentials).decode("ascii")
        return client["id"], raw, auth

    def feed(self, client, auth=None, status=200, expected=None):
        headers = {"Authorization": auth} if auth else {}
        reply, data = self.exchange("GET", f"/profiles/{client}/curl.conf", status, headers=headers)
        if status == 200:
            check(data == expected, "refreshed profile mismatch")
            check(reply.get_content_type() == "application/octet-stream"
                  and reply.get_content_disposition() == "attachment", "profile download headers")
        elif status == 401:
            check(reply.get("WWW-Authenticate", "").startswith("Basic "), "missing feed challenge")
            check(b"proxy-user" not in data, "refused profile returned credentials")

    def denied_curl(self, raw):
        # The generated profile itself must override NO_PROXY=*. No --noproxy
        # is added by this test. The static resolve record keeps the .test
        # name local even if a broken client fails to honor the profile.
        denied = self.snapshot()["web"]["activity"]["denied"]
        result = subprocess.run([
            "curl", "--disable", "--silent", "--config", "-", "--globoff",
            "--resolve", f"{UNKNOWN}:443:{LOCAL}", "--connect-timeout", "3", "--max-time", "6",
            "--output", os.devnull, "--write-out", "%{http_connect} %{proxy_ssl_verify_result}",
            "--url", "https://" + UNKNOWN + "/",
        ], input=raw, stdout=subprocess.PIPE, timeout=8, **self.process)
        check(result.returncode != 0 and result.stdout == b"403 0",
              "expected curl CONNECT 403 through a verified HTTPS proxy with NO_PROXY=*")
        check(self.snapshot()["web"]["activity"]["denied"] == denied + 1,
              "the temporary server did not record exactly one curl denial")


def lifecycle(site):
    site.login()
    site.health(False)
    site.exchange("GET", "/api/state", 405, unix=True)
    values = dict(name="Synthetic client", target=site.target, days=1,
                  limit=65536, domains=[site.catalog])
    initial = site.snapshot()["version"]
    site.change("save", status=401, csrf=False, **values)
    site.change("save", status=403, **dict(values, target=dict(site.target, port=4)))
    site.change("save", status=404, **dict(values, domains=[UNKNOWN]))
    check(site.snapshot()["version"] == initial, "rejected client change was committed")
    client, raw, auth = site.profile(site.change("save", **values))
    path = f"/profiles/{client}/curl.conf"
    site.feed(client, status=401)
    site.feed(client, auth, expected=raw)
    site.exchange("GET", path, 403, headers={"Cookie": site.cookie, "Authorization": auth})
    site.exchange("POST", path, 403, headers={"Authorization": auth})
    site.exchange("GET", "/api/state", 401, headers={"Authorization": auth})
    site.change("assign", status=409, version=initial, id=client)
    site.health(False)
    site.change("assign", id=client)
    site.health(True)
    headers, _ = site.exchange("CONNECT", AUTHORITY, 407)
    check(headers.get("Proxy-Authenticate", "").startswith("Basic "), "missing proxy challenge")
    site.exchange("CONNECT", AUTHORITY, 403, unix=True)
    site.exchange("CONNECT", AUTHORITY, 403, unix=True, headers={"Proxy-Authorization": auth})
    site.denied_curl(raw)
    state = site.snapshot()["web"]
    check(state["activity"]["accepted"] == 0 and state["activity"]["counted"] == 0
          and state["clients"][0]["used"] == 0, "denied request affected quota")
    site.change("assign", id="")
    site.health(False)
    site.change("assign", id=client)
    changed = site.change("save", id=client, **dict(values, name="Edited client"))
    check(changed["client"]["name"] == "Edited client" and "profiles" not in changed,
          "editing did not preserve private client credentials")
    site.feed(client, auth, expected=raw)
    same, current, replacement = site.profile(site.change("rotate", id=client))
    check(client == same and replacement != auth, "credential rotation failed")
    site.feed(client, auth, 401)
    site.exchange("CONNECT", AUTHORITY, 407, headers={"Proxy-Authorization": auth})
    site.feed(client, replacement, expected=current)
    site.health(True)
    site.denied_curl(current)
    site.change("revoke", id=client)
    site.feed(client, replacement, 401)
    site.health(False)
    site.exchange("CONNECT", AUTHORITY, 407, headers={"Proxy-Authorization": replacement})
    check(site.snapshot()["web"]["workload"] == "", "revocation retained assignment")

    # Use a second grant for a deterministic, separate expiry check.
    fresh, data, header = site.profile(site.change("save", **values))
    site.change("assign", id=fresh)
    site.feed(fresh, header, expected=data)
    site.health(True)
    return fresh, header


def expire_fixture(site, client):
    # Called only when the sole temporary server has stopped. Alter this
    # throwaway clock fixture rather than changing the system clock.
    path = site.state / "state.json"
    db = json.loads(path.read_bytes())
    entry = db["clients"][client]
    check(entry["revoked"] == 0 and db["workload"] == client, "unexpected expiry fixture")
    now = int(time.time())
    entry.update(created=now - 86410, expires=now - 10)
    path.write_bytes(json.dumps(db, separators=(",", ":")).encode("utf-8"))


def main():
    os.umask(0o077)
    with tempfile.TemporaryDirectory(dir="/tmp", prefix="plw-") as work:
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as reservation:
            reservation.bind((LOCAL, 0))
            site = Site(Path(work), reservation.getsockname()[1])
        with site.serving():
            expiring, auth = lifecycle(site)
        expire_fixture(site, expiring)
        with site.serving():
            site.health(False)
            site.feed(expiring, auth, 401)
            site.exchange("CONNECT", AUTHORITY, 407, headers={"Proxy-Authorization": auth})
            site.exchange("GET", "/api/state", 401, headers={"Cookie": site.cookie})
            site.login()
            site.change("assign", status=401, id=expiring)
            site.change("rotate", status=401, id=expiring)
            site.health(False)
    check(not site.base.exists(), "temporary files were not removed")
    print("PASS  Local TLS, login/CSRF, scoped client, Unix workload, Basic refresh, "
          "curl CONNECT=403 with NO_PROXY=*, rotation, revocation and expiry.")


def interrupted(*_):
    raise KeyboardInterrupt


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, interrupted)
    try:
        main()
    except Failure as error:
        sys.exit("Web smoke failed. " + str(error))
    except (Exception, KeyboardInterrupt) as error:
        # Protocol exceptions may contain tokens or other transient values.
        sys.exit("Web smoke interrupted. " + type(error).__name__)
