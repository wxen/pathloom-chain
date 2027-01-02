#!/bin/sh
# Self-contained, disposable Linux syntax and idempotence check. Never fall
# back to the current network namespace or a production ruleset.
set -eu
umask 077
tool=$(realpath "${1:?Pass the path to the pathloom-ipv4 executable}")
sync="$(dirname "$(realpath "$0")")/sync-peers.sh"
if [ ! -f "$sync" ]; then sync="$(dirname "$(realpath "$0")")/../sync-peers.sh"; fi
# Ubuntu can confine wg to /etc/wireguard. Never weaken that profile.
work=$(mktemp -d "${TMPDIR:-/etc/wireguard}/pathloom-lab.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
"$tool" demo -out "$work/bundle" > "$work/status.json"
before=$(readlink /proc/self/ns/net)
unshare --net -- sh -eu -c '
    test "$(readlink /proc/self/ns/net)" != "$1"
    cd "$2"
    nft -f - <<RULES
create table inet pathloom_host
create chain inet pathloom_host input { type filter hook input priority filter; policy drop; }
create chain inet pathloom_host forward { type filter hook forward priority filter; policy drop; }
add rule inet pathloom_host input tcp dport { 22, 80, 443, 8443 } accept
RULES
    nft -c -f attach.nft
    nft -f attach.nft
    if nft -f attach.nft 2>/dev/null; then echo "unexpected duplicate install"; exit 1; fi
    nft -c -f rules.nft
    nft -f rules.nft
    nft -f rules.nft
    nft -n list chain inet pathloom_host input | grep -q "policy drop"
    nft -n list chain inet pathloom_host input | grep -q "8443"
    nft -n list chain inet pathloom_host forward | grep -q "policy drop"
    nft -n list chain ip pathloom_ipv4 pl4_dnat | grep -q "18443"
    nft -c -f disable.nft
    nft -f disable.nft
    if nft -n list chain ip pathloom_ipv4 pl4_forward | grep -q "ct direction"; then exit 1; fi
    if command -v wg >/dev/null && command -v ip >/dev/null; then
        ip link add plwg0 type wireguard
        wg genkey > gateway.key
        wg pubkey < gateway.key > gateway.pub
        wg genkey | wg pubkey > test.pub
        cat > config.json <<JSON
{"schema":1,"environment":"example","publicKey":"$(cat gateway.pub)",
"endpoint":"192.0.2.10:51820","subnet":"10.71.0.0/24","capacity":2,
"wan":"eth0","hostTable":"pathloom_host","sharedIPv4":"192.0.2.10"}
JSON
        "$3" init -state state -config config.json >/dev/null
        "$3" issue -state state -id test -public test.pub -mode shared >/dev/null
        "$3" gateway -state state -out trial
        bash "$4" "$3" state trial gateway.key
        test "$(wg show plwg0 public-key)" = "$(cat gateway.pub)"
        test "$(wg show plwg0 peers | wc -l)" -eq 1
        echo "WireGuard peer import OK"
    else
        echo "WireGuard peer import SKIPPED (missing wg or ip)"
    fi
    echo "Isolated nftables transaction checks OK"
' sh "$before" "$work/bundle" "$tool" "$sync"
