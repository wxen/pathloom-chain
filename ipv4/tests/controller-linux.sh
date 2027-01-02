#!/usr/bin/env bash
# A separate, synthetic Linux namespace exercises the actual deployment helper.
set -euo pipefail
umask 077
tool=$(realpath "${1:?Pass the path to the pathloom-ipv4 executable}")
if [[ $# == 1 ]]; then
  exec unshare --net -- bash "$0" "$tool" "$(readlink /proc/self/ns/net)"
fi
[[ $# == 2 && "$(readlink /proc/self/ns/net)" != "$2" ]]
[[ "$(readlink /proc/self/ns/net)" != "$(readlink /proc/1/ns/net)" ]]
[[ "$(ip -o link show | wc -l)" -eq 1 && -z $(nft list tables) ]]
scripts=$(dirname "$(realpath "$0")")
[[ -f "$scripts/gateway-linux.py" ]] || scripts="$(dirname "$scripts")"
work=$(mktemp -d /etc/wireguard/pathloom-lab.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
install -m 0700 "$tool" "$work/pathloom-ipv4"
install -m 0700 "$scripts/sync-peers.sh" "$scripts/gateway-linux.py" "$work/"
cd "$work"
tool="$work/pathloom-ipv4"
ip link set lo up
ip link add eth0 type dummy
ip address add 192.0.2.10/24 dev eth0
ip link set eth0 up
echo 1 >/proc/sys/net/ipv4/ip_forward
nft -f - <<RULES
create table inet pathloom_host
create chain inet pathloom_host input { type filter hook input priority filter; policy drop; }
create chain inet pathloom_host forward { type filter hook forward priority filter; policy drop; }
add rule inet pathloom_host input tcp dport { 22, 80, 443, 8443 } accept
add rule inet pathloom_host forward ct state established,related accept
RULES
nft -n list table inet pathloom_host > initial.nft
wg genkey > gateway.key
wg pubkey < gateway.key > gateway.pub
wg genkey | wg pubkey > client.pub
cat > gateway.json <<JSON
{"schema":1,"environment":"example","publicKey":"$(cat gateway.pub)",
"endpoint":"192.0.2.10:51820","subnet":"10.71.0.0/24","capacity":2,
"wan":"eth0","hostTable":"pathloom_host","reservedTCP":[22,80,443,8443],
"sharedIPv4":"192.0.2.10"}
JSON
manage() {
  local cmd=$1
  shift
  "$tool" "$cmd" -state state "$@" > status.json
}
controller() {
  python3 -IBS "$work/gateway-linux.py" --lab --base "$work" --tool "$tool" "$@"
}
manage init -config gateway.json
manage issue -id laptop -public client.pub -mode shared
manage gateway -out current
controller check
if ip link show plwg0 &>/dev/null; then exit 1; fi
controller start
controller start
[[ $(wg show plwg0 peers | wc -l) -eq 1 ]]
[[ $(wg show plwg0 public-key) == "$(cat gateway.pub)" ]]
controller stop
nft -n list table inet pathloom_host > after.nft
cmp initial.nft after.nft
if ip link show plwg0 &>/dev/null; then exit 1; fi
if nft list table ip pathloom_ipv4 &>/dev/null; then exit 1; fi

controller start
manage approve -id laptop -name web -proto tcp -listen 18443 -port 443 -source 198.51.100.7/32
manage publish -name web -ttl 1h
manage gateway -out published
if controller start --bundle published >/dev/null 2>&1; then echo 'Unsafe implicit publication'; exit 1; fi
controller apply-published --bundle published
nft -n list chain ip pathloom_ipv4 pl4_dnat | grep -q 18443
manage revoke -id laptop
if controller apply-published --bundle published >/dev/null 2>&1; then echo 'Stale revision accepted'; exit 1; fi
manage gateway -out final
controller start --bundle final
[[ $(wg show plwg0 peers | wc -l) -eq 0 ]]
controller stop
controller stop
nft -n list table inet pathloom_host > final.nft
cmp initial.nft final.nft
echo 'Controller check, restart, explicit publication, stale-state rejection and rollback OK'
