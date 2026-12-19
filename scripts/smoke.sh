#!/bin/sh
# All application requests stay on loopback. Does not use an installed state.
set -eu
umask 077
cd "$(dirname "$0")/.."
work=$(mktemp -d /tmp/pathloom-demo.XXXXXXXX)
pid=''
finish() {
    if test -n "$pid"; then
        kill -TERM "$pid" 2>/dev/null || true
        wait "$pid" 2>/dev/null || true
    fi
    rm -rf -- "$work"
}
trap finish EXIT
trap 'exit 1' INT TERM
for config in examples/local.json examples/local-web.json examples/site.json examples/hub.json
do
    bin/pathloom validate -config "$config"
done
bin/pathloom init -config examples/local.json -state "$work/state" -bundle "$work/owner"
bin/pathloom serve -config examples/local.json -state "$work/state" &
pid=$!
tries=0
until test -S "$work/state/fetch.sock"; do
    kill -0 "$pid" || exit 1
    tries=$((tries+1))
    if test "$tries" -ge 100; then exit 1; fi
    sleep 0.1
done
request() {
    curl --silent --show-error --noproxy '*' --max-time 8 --cacert "$work/owner/local.pem" "$@"
}
request -f https://127.0.0.1:19443/healthz | grep -q '"ok":true'
status=$(request -o /dev/null -w '%{http_code}' https://127.0.0.1:19443/api/state)
test "$status" = 401
bin/pathloom fetch -state "$work/state" -site studio -port 3 -domain local.example.test | grep -q '"role":"site"'
if bin/pathloom fetch -state "$work/state" -site studio -port 1 -domain local.example.test >"$work/blocked" 2>/dev/null; then exit 1; fi
test ! -s "$work/blocked"
if bin/pathloom fetch -state "$work/state" -site studio -port 3 -domain unregistered.example.test >"$work/blocked" 2>/dev/null; then exit 1; fi
test ! -s "$work/blocked"
kill -TERM "$pid"
wait "$pid"
pid=''
echo 'Local TLS, anonymous rejection, scoped read, blocked port and unknown service passed.'
