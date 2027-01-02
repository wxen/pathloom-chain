#!/usr/bin/env bash
# Run on a disposable Linux test system with WireGuard already available.
# Only a fresh, empty network namespace may act as this test's gateway.
set -euo pipefail
umask 077
tool=$(realpath "${1:?Pass the path to the pathloom-ipv4 executable}")
for requirement in unshare nsenter ip wg wg-quick nft python3; do
  command -v "$requirement" >/dev/null
done
if [[ $# == 1 ]]; then
  exec unshare --net -- bash "$0" "$tool" "$(readlink /proc/self/ns/net)"
fi
[[ $# == 2 && "$(readlink /proc/self/ns/net)" != "$2" ]]
[[ "$(readlink /proc/self/ns/net)" != "$(readlink /proc/1/ns/net)" ]]
[[ "$(ip -o link show | wc -l)" -eq 1 && -e /sys/class/net/lo ]]
# The namespace must have no pre-existing nftables objects or non-loopback links.
[[ -z $(nft list tables) ]]
# Ubuntu can confine wg to /etc/wireguard. Never weaken that profile.
sync="$(dirname "$(realpath "$0")")/sync-peers.sh"
[[ -f $sync ]] || sync="$(dirname "$(realpath "$0")")/../sync-peers.sh"
[[ -f $sync ]] || { echo "Missing sync-peers.sh" >&2; exit 1; }
work=$(mktemp -d "${TMPDIR:-/etc/wireguard}/pathloom-lab.XXXXXXXX")
declare -a children=()
cleanup() {
  for pid in "${children[@]}"; do kill "$pid" 2>/dev/null || true; done
  wait 2>/dev/null || true
  rm -rf -- "$work"
}
trap cleanup EXIT
cd "$work"

# External source, laptop and phone each get a second, isolated namespace.
add_node() {
  local label=$1 ip4=$2 pid
  unshare --net -- sh -c 'touch "$1"; exec sleep 180' sh "$work/$label.ready" &
  pid=$!
  children+=("$pid")
  for _ in {1..100}; do [[ -e $label.ready ]] && break; sleep .02; done
  [[ -e $label.ready && $(readlink "/proc/$pid/ns/net") != "$(readlink /proc/self/ns/net)" ]]
  printf -v "$label" '%s' "$pid"
  ip link add "gw-$label" type veth peer name nic0 netns "$pid"
  ip link set "gw-$label" master eth0
  ip link set "gw-$label" up
  nsenter -t "$pid" -n ip link set lo up
  nsenter -t "$pid" -n ip address add "$ip4/24" dev nic0
  nsenter -t "$pid" -n ip link set nic0 up
}
ip link set lo up
ip link add eth0 type bridge
ip address add 192.0.2.10/24 dev eth0
ip address add 192.0.2.11/24 dev eth0
ip address add 198.51.100.1/24 dev eth0
ip link set eth0 up
add_node outside 198.51.100.7
add_node laptop 192.0.2.21
add_node phone 192.0.2.22
nsenter -t "$outside" -n ip address add 198.51.100.8/24 dev nic0
nsenter -t "$outside" -n ip route add default via 198.51.100.1
# This sysctl is network-namespace local. No configuration file is edited.
echo 1 >/proc/sys/net/ipv4/ip_forward

for node in gateway laptop phone; do
  wg genkey > "$node.key"
  wg pubkey < "$node.key" > "$node.pub"
done
cat > gateway.json <<JSON
{"schema":1,"environment":"example","publicKey":"$(cat gateway.pub)",
"endpoint":"192.0.2.10:51820","subnet":"10.71.0.0/24","capacity":2,
"wan":"eth0","hostTable":"pathloom_host","reservedTCP":[22,80,443,8443],
"sharedIPv4":"192.0.2.10","dedicatedIPv4":["192.0.2.11"]}
JSON
manage() {
  local cmd=$1
  shift
  "$tool" "$cmd" -state "$work/state" "$@" > "$work/status.json"
}
manage init -config gateway.json
manage issue -id laptop -public laptop.pub -mode shared
manage issue -id phone -public phone.pub -mode dedicated -ip 192.0.2.11
manage approve -id laptop -name web -proto tcp -listen 18443 -port 9443 -source 198.51.100.7/32
manage approve -id laptop -name rpc -proto udp -listen 18444 -port 9444 -source 198.51.100.7/32
manage gateway -out closed
nft -f - <<RULES
create table inet pathloom_host
create chain inet pathloom_host input { type filter hook input priority filter; policy drop; }
create chain inet pathloom_host forward { type filter hook forward priority filter; policy drop; }
add rule inet pathloom_host input ct state established,related accept
add rule inet pathloom_host input tcp dport { 22, 80, 443, 8443 } accept
add rule inet pathloom_host forward ct state established,related accept
RULES
nft -f closed/attach.nft
ip link add plwg0 type wireguard
ip address add 10.71.0.1/24 dev plwg0
bash "$sync" "$tool" state closed gateway.key
nft -f closed/rules.nft
ip link set plwg0 up
for node in laptop phone; do
  manage export -id "$node" -out "$node.grant.json"
  "$tool" profile -grant "$node.grant.json" -key "$node.key" -out "$node.conf" -allow-default-ipv4 -keepalive
  wg-quick strip "$work/$node.conf" > "$node.stripped"
  client=(nsenter -t "${!node}" -n)
  "${client[@]}" ip link add wgtest type wireguard
  "${client[@]}" wg setconf wgtest "$node.stripped"
  "${client[@]}" ip address add "$(awk '/^Address = / {print $3}' "$node.conf")" dev wgtest
  "${client[@]}" ip link set wgtest up
  "${client[@]}" ip route add default dev wgtest
done

cat > probe.py <<'PY'
import socket, sys, threading, time
from pathlib import Path

def serve_tcp(c, addr):
    with c:
        try:
            while c.recv(32):
                c.sendall(addr[0].encode())
        except (ConnectionResetError, BrokenPipeError):
            # A denied or expired test flow may reset an already accepted
            # socket. The client independently checks every required reply.
            return

def serve(kind, address, port, name):
    with socket.socket(type=kind) as s:
        s.bind((address, port))
        if kind == socket.SOCK_STREAM:
            s.listen()
        Path(name).touch()
        while True:
            if kind == socket.SOCK_STREAM:
                threading.Thread(target=serve_tcp, args=s.accept(), daemon=True).start()
            else:
                _, addr = s.recvfrom(32)
                s.sendto(addr[0].encode(), addr)

cmd, proto, target, port, *args = sys.argv[1:]
kind = {"tcp":socket.SOCK_STREAM, "udp":socket.SOCK_DGRAM}[proto]
port = int(port)
if cmd == "serve":
    serve(kind, target, port, args[0])
else:
    source, expected = args[:2]
    with socket.socket(type=kind) as s:
        s.settimeout(0.7 if expected == "blocked" else 3)
        s.bind((source, 0))
        try:
            s.connect((target, port))
            s.sendall(b"first")
            reply = s.recv(32).decode()
        except OSError:
            if expected != "blocked":
                raise
            sys.exit(0)
        if expected == "blocked" or reply != expected:
            raise SystemExit(f"unexpected {proto} result for {target}:{port}")
        if cmd == "hold":
            Path("held").touch()
            time.sleep(max(0, int(args[2]) + 0.3 - time.time()))
            s.settimeout(0.8)
            try:
                s.sendall(b"after")
                if s.recv(32):
                    raise SystemExit("expired TCP session still passes packets")
            except OSError:
                pass
PY
server() {
  local address=$2 port=$3
  nsenter -t "$1" -n python3 -IBS probe.py serve "$4" "$address" "$port" "$port.ready" &
  children+=("$!")
  for _ in {1..100}; do [[ -e $port.ready ]] && break; sleep .02; done
  [[ -e $port.ready ]]
}
server "$outside" 198.51.100.7 19443 tcp
server "$laptop" 10.71.0.2 9443 tcp
server "$laptop" 10.71.0.2 9444 udp
probe() {
  local pid=$1
  shift
  nsenter -t "$pid" -n python3 -IBS probe.py check "$@"
}
apply_test_bundle() {
  manage gateway -out "$1"
  nft -c -f "$1/rules.nft"
  nft -f "$1/rules.nft"
  bash "$sync" "$tool" state "$1" gateway.key
}
probe "$laptop" tcp 198.51.100.7 19443 0.0.0.0 192.0.2.10
probe "$phone" tcp 198.51.100.7 19443 0.0.0.0 192.0.2.11
probe "$phone" tcp 10.71.0.2 9443 0.0.0.0 blocked
probe "$outside" tcp 192.0.2.10 18443 198.51.100.7 blocked
echo "Shared and dedicated SNAT, peer isolation and closed approvals OK"

manage publish -name web -ttl 8s
manage publish -name rpc -ttl 60s
apply_test_bundle published
end=$(python3 -IBS -c 'import json; print(next(s["until"] for s in json.load(open("published/summary.json"))["services"] if s["name"] == "web"))')
nsenter -t "$outside" -n python3 -IBS probe.py hold tcp 192.0.2.10 18443 198.51.100.7 198.51.100.7 "$end" &
hold=$!

for _ in {1..200}; do [[ -e held ]] && break; sleep .02; done
[[ -e held ]]
probe "$outside" udp 192.0.2.10 18444 198.51.100.7 198.51.100.7
probe "$outside" tcp 192.0.2.10 18443 198.51.100.8 blocked
probe "$outside" udp 192.0.2.10 18444 198.51.100.8 blocked
probe "$outside" tcp 192.0.2.11 18443 198.51.100.7 blocked
manage unpublish -name rpc
apply_test_bundle removed
probe "$outside" udp 192.0.2.10 18444 198.51.100.7 blocked
wait "$hold"
probe "$outside" tcp 192.0.2.10 18443 198.51.100.7 blocked
echo "Source and destination restrictions, TCP expiry, established flow cutoff and UDP removal OK"

manage publish -name web -ttl 1h
apply_test_bundle reopened
probe "$outside" tcp 192.0.2.10 18443 198.51.100.7 198.51.100.7
manage pause -id laptop
apply_test_bundle paused
probe "$laptop" tcp 198.51.100.7 19443 0.0.0.0 blocked
manage resume -id laptop
apply_test_bundle resumed
probe "$outside" tcp 192.0.2.10 18443 198.51.100.7 blocked
manage revoke -id laptop
apply_test_bundle revoked
[[ "$(wg show plwg0 peers | wc -l)" -eq 1 ]]
probe "$phone" tcp 198.51.100.7 19443 0.0.0.0 192.0.2.11
nft -f revoked/disable.nft
probe "$phone" tcp 198.51.100.7 19443 0.0.0.0 blocked
echo "Pause, resume without publication, terminal revoke and emergency disable OK"
