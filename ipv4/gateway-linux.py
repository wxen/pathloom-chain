#!/usr/bin/env python3
"""Explicit Linux operator actions for one dedicated Pathloom interface."""
import argparse
import fcntl
import ipaddress
import json
import os
from pathlib import Path
import stat
import subprocess
import sys
import tempfile
import time

WG = "plwg0"
MARK = "pathloom-ipv4-v1"
TABLE = "pathloom_ipv4"
CHAINS = {"pl4_input", "pl4_forward", "pl4_dnat", "pl4_snat"}
BASE = Path("/etc/wireguard/pathloom-ipv4")
SYNC = Path(__file__).resolve().with_name("sync-peers.sh")
ENV = {"PATH": "/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL": "C"}


class Refusal(Exception):
    pass


def require(condition, message):
    if not condition:
        raise Refusal(message)


def run(*args, data=None):
    proc = subprocess.run(args, input=data, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                          env=ENV, timeout=30, check=False)
    require(proc.returncode == 0, f"{Path(args[0]).name} failed. Check prerequisites and the current revision.")
    return proc.stdout


def inspect(*args):
    return json.loads(run(*args))


def trusted(path, *, private=False, directory=False):
    st = path.lstat()
    require(path.is_absolute() and path.resolve() == path and st.st_uid == 0
            and (stat.S_ISDIR(st.st_mode) if directory else stat.S_ISREG(st.st_mode))
            and st.st_mode & (0o077 if private else 0o022) == 0, "Check ownership and permissions of installation files.")


def check_host(items, host, attached):
    """Verify base policies and owned hooks before replacing or deleting anything."""
    handles = {}
    for name in ("input", "forward"):
        chains = [x["chain"] for x in items if "chain" in x and x["chain"]["name"] == name]
        require(len(chains) == 1 and chains[0].get("type") == "filter" and chains[0].get("hook") == name
                and chains[0].get("policy") == "drop" and chains[0].get("prio") == 0,
                "Host input and forward must be filter priority 0, policy drop.")
        target = "pl4_" + name
        occupancy = [x["chain"] for x in items if "chain" in x and x["chain"]["name"] == target]
        rules = [x["rule"] for x in items if "rule" in x and x["rule"]["chain"] == name]
        tag = "pathloom-ipv4-" + name
        owners = [rule for rule in rules if rule.get("comment") == tag]
        if not attached:
            require(not occupancy and not owners, "Host chain name conflict.")
            continue
        require(len(occupancy) == 1 and "hook" not in occupancy[0] and len(owners) == 1 and owners[0] == rules[0]
                and owners[0].get("expr") == [{"jump": {"target": target}}]
                and owners[0]["table"] == host and owners[0]["family"] == "inet",
                "Missing or modified Pathloom host hooks. Check order before proceeding.")
        handle = owners[0]["handle"]
        require(isinstance(handle, int) and handle > 0, "Cannot verify the hook handle.")
        handles[name] = handle
    return handles


def hooks(host):
    tables = inspect("nft", "-j", "list", "tables")["nftables"]
    attached = any(x.get("table", {}).get("family") == "ip" and
                   x["table"]["name"] == TABLE for x in tables)
    if attached:
        objects = inspect("nft", "-j", "-a", "list", "table", "ip", TABLE)["nftables"]
        tables = [x["table"] for x in objects if "table" in x]
        names = {x["chain"]["name"] for x in objects if "chain" in x}
        require(len(tables) == 1 and tables[0].get("comment") == MARK and names == CHAINS,
                "An unrelated or modified table occupies the Pathloom name.")
    items = inspect("nft", "-j", "-a", "list", "table", "inet", host)["nftables"]
    return check_host(items, host, attached)


def detach(host, handles):
    lines = []
    for name in ("input", "forward"):
        lines += [f"delete rule inet {host} {name} handle {handles[name]}",
                  f"flush chain inet {host} pl4_{name}",
                  f"delete chain inet {host} pl4_{name}"]
    lines.append(f"delete table ip {TABLE}")
    data = ("\n".join(lines) + "\n").encode()
    run("nft", "-c", "-f", "-", data=data)
    run("nft", "-f", "-", data=data)


def owned_link(owner):
    links = inspect("ip", "-j", "-d", "link", "show")
    link = next((x for x in links if x["ifname"] == WG), None)
    if link is None:
        return False
    require(link.get("ifalias") == MARK and link.get("linkinfo", {}).get("info_kind") == "wireguard",
            "An unrelated interface has the reserved name.")
    actual = run("wg", "show", WG, "public-key").decode().strip()
    require(actual in ("", "(none)", owner["publicKey"]), "The interface belongs to another gateway.")
    return True


def preflight(summary, addresses, routes, lab):
    require(summary["environment"] == ("example" if lab else "assigned") and summary["interface"] == WG
            and summary.get("hostTable"), "Use an assigned gateway and an existing drop-policy host table.")
    assigned = {a["local"] for dev in addresses if dev["ifname"] == summary["wan"] and "UP" in dev.get("flags", [])
                for a in dev.get("addr_info", []) if a.get("family") == "inet" and a.get("scope") == "global"}
    required = {summary["localEndpoint"], *summary["localExits"]}
    require(required <= assigned, "The declared endpoint and active exits must be assigned on the selected WAN.")
    network = ipaddress.ip_interface(summary["address"]).network
    for rule in routes:
        dest = rule.get("dst", "default")
        if dest in ("default", "0.0.0.0/0") or rule.get("dev") == WG:
            continue
        require(not ipaddress.ip_network(dest, strict=False).overlaps(network),
                "The tunnel subnet overlaps another host route.")


def stop(receipt):
    if not receipt.exists():
        require(not any(x["ifname"] == WG for x in inspect("ip", "-j", "link", "show")),
                "An interface exists without an ownership receipt. Refusing automatic removal.")
        return
    trusted(receipt, private=True)
    owner = json.loads(receipt.read_bytes())
    if owned_link(owner):
        run("ip", "link", "set", "dev", WG, "down")
        run("ip", "link", "delete", "dev", WG)
    handles = hooks(owner["host"])
    if handles:
        detach(owner["host"], handles)
    receipt.unlink()


def write_receipt(receipt, owner):
    with receipt.open("x", encoding="utf-8") as stream:
        json.dump(owner, stream)
        stream.flush()
        os.fsync(stream.fileno())


def activate(options, receipt):
    base, tool = options.base, options.tool
    state, bundle, key = base / "state", base / options.bundle, base / "gateway.key"
    trusted(tool)
    trusted(SYNC)
    trusted(state, directory=True, private=True)
    trusted(bundle, directory=True, private=True)
    trusted(key, private=True)
    # The CLI re-derives the reviewed bundle byte for byte and checks the local
    # private/public pairing. No key bytes enter Python, stdout, argv or env.
    with tempfile.TemporaryDirectory(dir="/etc/wireguard", prefix="pathloom-check.") as temp:
        run(tool, "gateway-profile", "-state", state, "-bundle", bundle, "-key", key,
            "-out", Path(temp) / "plwg0.conf")
    summary = json.loads((bundle / "summary.json").read_bytes())
    host = summary.get("hostTable")
    preflight(summary, inspect("ip", "-j", "-4", "address", "show"),
              inspect("ip", "-j", "-4", "route", "show", "table", "all"), options.lab)
    require(Path("/proc/sys/net/ipv4/ip_forward").read_text().strip() == "1",
            "IPv4 forwarding is disabled. This helper never changes sysctls.")
    active = [s for s in summary["services"] if s.get("until", 0) > int(time.time())]
    if options.action == "start":
        require(not active, "Service windows require an explicit apply-published action.")
    if options.action == "apply-published":
        require(active and all(s["status"] == "published" for s in active),
                "No reviewed active publications. Use start for egress only.")
    owner = {"host": host, "publicKey": summary["publicKey"], "address": summary["address"]}
    present = owned_link(owner)
    attached = bool(hooks(host))
    if receipt.exists():
        trusted(receipt, private=True)
        require(json.loads(receipt.read_bytes()) == owner, "The existing gateway owner does not match.")
    else:
        require(not present and not attached, "An existing interface or filter requires manual ownership review.")
    if present:
        addresses = inspect("ip", "-j", "-4", "address", "show", "dev", WG)
        require([a["local"] + "/" + str(a["prefixlen"]) for a in addresses[0]["addr_info"]] == [owner["address"]],
                "The managed interface address changed.")
    attach = (bundle / "attach.nft").read_bytes()
    rules = (bundle / "rules.nft").read_bytes()
    disable = (bundle / "disable.nft").read_bytes()
    for data in (rules, disable):
        run("nft", "-c", "-f", "-", data=(b"" if attached else attach) + data)
    if options.action == "check":
        print(f"Validated revision {summary['revision']}. Reviewed active publications: {len(active)}. No network changes.")
        return
    if not receipt.exists():
        write_receipt(receipt, owner)
    try:
        if not attached:
            run("nft", "-f", "-", data=attach)
            require(hooks(host), "Attachment verification failed.")
        run("nft", "-f", "-", data=disable)
        if not present:
            run("ip", "link", "add", WG, "type", "wireguard")
            run("ip", "link", "set", "dev", WG, "alias", MARK)
            run("ip", "address", "add", owner["address"], "dev", WG)
        run("bash", SYNC, tool, state, bundle, key)
        require(run("wg", "show", WG, "listen-port").decode().strip() == summary["endpoint"].split(":")[-1],
                "WireGuard listen port mismatch.")
        require(inspect(tool, "status", "-state", state)["revision"] == summary["revision"],
                "State changed during deployment.")
        run("ip", "link", "set", "dev", WG, "up")
        run("nft", "-f", "-", data=rules)
        require(owned_link(owner) and hooks(host), "Unable to verify the applied gateway.")
    except BaseException:
        # Stop only our resources. Do not restore a possibly revoked peer set.
        stop(receipt)
        raise
    print(f"Applied revision {summary['revision']} with {len(active)} reviewed publications.")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("action", choices=["check", "start", "apply-published", "stop"])
    p.add_argument("--base", type=Path, default=BASE)
    p.add_argument("--tool", type=Path, default=Path("/usr/local/bin/pathloom-ipv4"))
    p.add_argument("--bundle", default="current")
    p.add_argument("--lab", action="store_true", help="TEST-NET only, in a disposable network namespace")
    options = p.parse_args()
    os.umask(0o077)
    require(sys.platform == "linux" and os.geteuid() == 0, "Use a Linux gateway administrator account.")
    require(options.bundle not in ("", ".", "..") and Path(options.bundle).name == options.bundle,
            "Select a bundle by directory name.")
    require(options.base.parent == Path("/etc/wireguard"), "Use a private directory inside /etc/wireguard.")
    runtime = Path("/run/pathloom-ipv4")
    if options.lab:
        require(os.readlink("/proc/self/ns/net") != os.readlink("/proc/1/ns/net"),
                "Lab mode requires an isolated Linux network namespace.")
        runtime = options.base / "lab-runtime"
    if options.action != "stop" or options.lab:
        trusted(options.base, directory=True, private=True)
    runtime.mkdir(mode=0o700, exist_ok=True)
    trusted(runtime, directory=True, private=True)
    with (runtime / "lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        receipt = runtime / "owner.json"
        if options.action == "stop":
            stop(receipt)
            print("Managed gateway stopped. Enrollment data retained.")
        else:
            activate(options, receipt)


if __name__ == "__main__":
    try:
        main()
    except Refusal as error:
        sys.exit(str(error))
    except (OSError, subprocess.SubprocessError, ValueError, KeyError, TypeError, IndexError):
        sys.exit("Gateway operation failed. Verify local files, ownership, host policy and installed tools.")
