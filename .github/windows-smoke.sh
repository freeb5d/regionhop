#!/usr/bin/env bash
# Runs the packed Windows build for real (Git Bash on a Windows runner):
#   windows-smoke.sh <folder the zip was extracted to>
set -euo pipefail
cd "$1"
url=http://127.0.0.1:8443
fail() { echo "FAIL: $*"; tail -n 40 panel.log; for n in w1 o1 p1; do echo "== $n"; page "/tunnels/$n/logs" | tail -n 40; done; exit 1; }
page() { curl -sS -b cookies "$url$1" || true; }
post() { local p=$1; shift; curl -sS -o /dev/null -w '%{http_code}' -b cookies -c cookies "$@" "$url$p"; }
field() { page /tunnels-status | jq -r --arg n "$1" ".[]|select(.Name==\$n)|.$2" | tr -d '\r'; }
running() { tasklist | grep -ciE '^(xray|opera-proxy|hola-proxy|ConsoleClient|psi-panel)' || true; }
wait_for() { # wait_for SECONDS DESCRIPTION COMMAND...
  local end=$((SECONDS + $1)) what=$2; shift 2
  until "$@"; do ((SECONDS < end)) || fail "timed out waiting for: $what"; sleep 1; done; echo "ok: $what"; }
is() { [[ "$(field "$1" Status)" == "$2" ]]; }
start_panel() { ./psi-panel.exe >panel.log 2>&1 </dev/null & wait_for 20 "panel answers" curl -sf -o /dev/null "$url/login"; }
login() { rm -f cookies; [[ $(post /login --data-urlencode "password=$password") == 303 ]] || fail "login"; }
listening() { netstat -ano | grep -E "127\.0\.0\.1:$1 .*LISTENING" >/dev/null; }

start_panel
password=$(sed -n 's/^ *Password: *//p' panel.log | tr -d '\r'); [[ -n $password ]] || fail "no password on the first run"
echo "::add-mask::$password"
login

# A second copy must refuse to start.
if ./psi-panel.exe </dev/null >second.log 2>&1; then fail "a second copy started"; fi
grep -q 'running already' second.log || fail "second copy: $(cat second.log)"

# Psiphon has no real config here; its SOCKS port opening on 127.0.0.1 is the check.
post /settings --data-urlencode 'config_json={"PropagationChannelId":"FFFFFFFFFFFFFFFF","SponsorId":"FFFFFFFFFFFFFFFF"}' >/dev/null
post /tunnels/add -d name=p1 -d engine=psiphon -d region= >/dev/null
post /tunnels/add -d name=w1 -d engine=warp >/dev/null
post /tunnels/add -d name=o1 -d engine=opera -d region=EU >/dev/null
wait_for 30 "Psiphon listens on 127.0.0.1" eval 'listening "$(field p1 SocksPort)"'
if netstat -ano | grep LISTENING | grep -E "0\.0\.0\.0:190"; then fail "a location listens on every address"; fi
wait_for 120 "WARP active" is w1 active
wait_for 90 "Opera active" is o1 active
port=$(field w1 SocksPort)
curl -sS -m 20 --socks5-hostname "127.0.0.1:$port" https://www.cloudflare.com/cdn-cgi/trace | grep -E '^(loc|warp)='

[[ $(post /tunnels/o1/restart -X POST) == 303 ]] || fail "restart"
wait_for 90 "Opera active after a restart" is o1 active
post /tunnels/o1/stop -X POST >/dev/null
is o1 inactive || fail "stop"
tasklist | grep -i '^opera-proxy' && fail "opera-proxy still runs after stop"
post /tunnels/p1/remove -X POST >/dev/null
[[ ! -e data/p1 ]] || fail "remove left data/p1"

# Killing only the panel must take everything with it.
taskkill //F //IM psi-panel.exe //FI "MEMUSAGE gt 0" >/dev/null || true
wait_for 10 "no process left" eval '[[ $(running) == 0 ]]'
start_panel
login
wait_for 120 "WARP comes back by itself" is w1 active
is o1 inactive || fail "a stopped location came back"
taskkill //F //IM psi-panel.exe >/dev/null || true
echo "Windows build OK"
