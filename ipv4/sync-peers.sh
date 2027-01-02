#!/usr/bin/env bash
# Explicit Linux operator action. Only use on the dedicated plwg0 interface.
# This does not touch nftables, routes, sysctls, public ports or other tunnels.
set -euo pipefail
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
if [[ $# != 4 ]]; then
  echo 'Usage: sync-peers.sh /path/to/pathloom-ipv4 STATE_DIR BUNDLE_DIR GATEWAY_KEY_FILE' >&2
  exit 2
fi
tool=$1 state=$2 bundle=$3 key=$4
scratch=$(mktemp -d /etc/wireguard/pathloom-sync.XXXXXXXX)
cleanup() {
  rm -f -- "$scratch/plwg0.conf" "$scratch/expected" "$scratch/observed"
  rmdir -- "$scratch"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
"$tool" gateway-profile -state "$state" -bundle "$bundle" -key "$key" -out "$scratch/plwg0.conf"
expected=$(wg pubkey < "$key")
current=$(wg show plwg0 public-key)
if [[ -z $expected || ( -n $current && $current != "(none)" && $current != "$expected" ) ]]; then
  echo 'Refusing to replace a different gateway identity.' >&2
  exit 1
fi
# A full local configuration is essential. Never feed the public inventory to wg.
if ! wg syncconf plwg0 "$scratch/plwg0.conf" 2>/dev/null; then
  echo 'Gateway sync failed. Check WireGuard and private file access.' >&2
  exit 1
fi
[[ $(wg show plwg0 public-key) == "$expected" ]] || { echo 'Gateway public key mismatch.' >&2; exit 1; }
awk '/^PublicKey = / {k=$3} /^AllowedIPs = / {print k,$3}' "$scratch/plwg0.conf" | sort > "$scratch/expected"
wg show plwg0 allowed-ips | awk '{if (NF != 2) exit 1; print $1,$2}' | sort > "$scratch/observed"
cmp -s "$scratch/expected" "$scratch/observed" || { echo 'Gateway peer set mismatch.' >&2; exit 1; }
echo 'Verified the gateway public key and active peer routes.'
