#!/usr/bin/env python3
"""Prepare an operator-reviewed hub folder without installing or starting it."""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import tempfile


def config(host, port):
    name = host.strip().lower()
    labels = name.split(".")
    if (len(name)>253 or len(labels)<2 or not re.fullmatch("[a-z]{2,63}", labels[-1])
            or not all(re.fullmatch("[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?", item) for item in labels)
            or name.endswith((".local",".internal",".onion",".invalid",".localhost"))
            or port not in range(1024,65536)):
        raise ValueError
    return {"role":"hub","title":"Pathloom","listen":":443","hosts":[name],
            "acme":True,"requireOTP":True,
            "sites":[{"id":"studio","label":"Studio","model":"TL-SG108E",
                      "labels":[str(n) for n in range(1,9)],"enabled":[3]}],
            "origins":[],"peers":[],"initialPlan":{"rules":[],"default":"deny"},
            "web":{"clients":True,"domains":["docs.example.org" if name!="docs.example.org" else "www.example.org"],"endpoint":"https://"+name},
            "nodes":{"keyFile":"/etc/pathloom/nodes.key","devicePort":port}}


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host",required=True,help="your own public DNS name, without a URL or password")
    parser.add_argument("--port",type=int,default=8443)
    parser.add_argument("--out",required=True,type=Path,help="new folder below a trusted directory")
    args=parser.parse_args()
    os.umask(0o077)
    data=config(args.host,args.port)
    target=args.out.absolute()
    if (not target.parent.is_dir() or target.parent.resolve()!=target.parent or target.exists()
            or target.is_symlink() or target.name in ("",".","..")):
        raise ValueError
    with tempfile.TemporaryDirectory(dir=target.parent) as td:
        tmp=Path(td)/"preview"
        tmp.mkdir(mode=0o700)
        (tmp/"hub.json").write_text(json.dumps(data,indent=2)+"\n")
        shutil.copyfile(Path(__file__).with_name("pathloom-hub.service"),tmp/"pathloom-hub.service")
        if target.exists() or target.is_symlink():
            raise ValueError
        tmp.rename(target)
    print("Ready for review. No account, keys, certificate, listeners or firewall rules created.")
    print("Review docs/nodes.md and the ACME subscriber agreement before starting an installation.")


if __name__=="__main__":
    try:
        main()
    except (OSError,ValueError):
        raise SystemExit("Check the hostname, device port, and unused private output location.") from None
