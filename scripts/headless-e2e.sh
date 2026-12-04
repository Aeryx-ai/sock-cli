#!/usr/bin/env bash
# Headless agents end to end against the local Sock dev hub (its files in
# ~/.config/sock-dev, started by the server repo's `make dev-up`), the way a
# person runs it: a fresh HOME, no login on the box, then
#   enrollment key  ->  sock token pairs the box, approved as the phone would
#   ->  sock notify  ->  sock ask answered by the owner
#   ->  sock ask with sock listen --project --exec alongside: a message in
#       another conversation still reaches --exec during the ask, and the
#       answer goes to the ask, not --exec  ->  cleanup leaves the hub as found.
#
# The phone's part (a passkey approving the pairing) is the server repo's
# test-build `sockd dev approve-pairing`, which registers a software passkey
# for the seeded owner, approves through the hub's API and removes the passkey
# once the box has its machine key. Minting the enrollment key needs a sign-in
# from the last 10 minutes, so the run first reseeds the dev hub's sessions
# (`deploy/dev-stack.sh seed`). Without the server checkout (SOCK_SERVER_DIR)
# and its bin/sockd-dev the walk cannot approve and does not start.
#
# Tokens stay in variables and files under the throwaway directory; nothing
# here prints one.
#
#   SOCK=bin/sock scripts/headless-e2e.sh
set -euo pipefail

SOCK=${SOCK:-sock}
DEV=${SOCK_DEV_DIR:-$HOME/.config/sock-dev}
SERVER=${SOCK_SERVER_DIR:-$(cd "$(dirname "$0")/../.." && pwd)/server}
SOCKD_DEV=${SOCKD_DEV:-$SERVER/bin/sockd-dev}

skip() { echo "headless-e2e: $*" >&2; exit 2; }
for f in url owner.device1.token; do
	[ -r "$DEV/$f" ] || skip "$DEV/$f missing: start the local dev hub first (make -C $SERVER dev-up)"
done
[ -x "$SOCKD_DEV" ] && [ -x "$SERVER/deploy/dev-stack.sh" ] ||
	skip "no $SOCKD_DEV: the approval needs the server checkout's test build (make -C $SERVER dev-up); without it, approve on the phone by hand"
command -v python3 >/dev/null || skip "python3 is required"

# fresh owner sessions: enrollment keys and passkey registration need a sign-in from the last 10 minutes
(cd "$SERVER" && DEV_DIR=$DEV deploy/dev-stack.sh seed >/dev/null) || skip "reseeding the dev hub failed: is it up? (make -C $SERVER dev-up)"

URL=$(cat "$DEV/url")
OWNER_TOKEN_FILE=$DEV/owner.device1.token
OWNER_TOKEN=$(cat "$OWNER_TOKEN_FILE")
W=$(mktemp -d "${TMPDIR:-/tmp}/sock-headless.XXXXXX")
W=$(cd "$W" && pwd -P)
chmod 700 "$W"
export HOME=$W/home XDG_CONFIG_HOME=$W/home/.config XDG_STATE_HOME=$W/home/.local/state
mkdir -p "$HOME"
unset SOCK_TOKEN SOCK_ENROLL SOCK_NAME SOCK_ACCESS_GATE CLAUDE_PROJECT_DIR PLUGIN_ROOT
export SOCK_URL=$URL

fail() { echo "FAIL: $*" >&2; exit 1; }
ok() { echo "ok: $*"; }
owner() { SOCK_TOKEN=$OWNER_TOKEN "$SOCK" "$@"; }

pids=()
EK_DEVICE='' MK_DEVICE='' PUPPET_ID='' GROUP=''
cleanup() {
	for p in "${pids[@]:-}"; do [ -n "$p" ] && kill "$p" 2>/dev/null || true; done
	pids=()
	# leave the hub as found: the group, the puppet, the machine key and the enrollment key this run made
	if [ -n "$GROUP" ]; then owner conversations leave "$GROUP" >/dev/null 2>&1 || true; fi
	if [ -n "$PUPPET_ID" ]; then owner puppets erase "$PUPPET_ID" --yes >/dev/null 2>&1 || true; fi
	if [ -n "$MK_DEVICE" ]; then owner devices revoke "$MK_DEVICE" >/dev/null 2>&1 || true; fi
	if [ -n "$EK_DEVICE" ]; then owner devices revoke "$EK_DEVICE" >/dev/null 2>&1 || true; fi
	GROUP='' PUPPET_ID='' MK_DEVICE='' EK_DEVICE=''
}
trap 'cleanup; rm -rf "$W"' EXIT

# the owner's devices but enrollment keys: minting one revokes the one before
# it, so an enrollment key the owner had cannot come back
devices() { owner devices --json | python3 -c '
import json,sys
ds=[json.loads(l) for l in sys.stdin if l.strip()]
print(" ".join(sorted(d["id"] for d in ds if d.get("kind")!="DEVICE_KIND_ENROLLMENT_KEY")))'; }
DEVICES_BEFORE=$(devices) || fail "list the owner's devices"

# fetch_until <file> <text>: the owner's pending messages, acknowledged, into
# file as JSON lines, until one has text
fetch_until() {
	for _ in $(seq 60); do
		owner fetch --json >>"$1" 2>/dev/null || true
		grep -qF "\"$2\"" "$1" && return 0
		sleep 0.5
	done
	return 1
}
# msg <file> <text> <field>: field of the fetched message with text
msg() { python3 - "$@" <<'PY'
import json, sys
path, text, field = sys.argv[1:]
for l in open(path):
    l = l.strip()
    if not l: continue
    m = json.loads(l)
    if m.get("text") == text:
        print(m.get(field, "")); break
PY
}

# 1. the owner, freshly signed in, mints the enrollment key
EK=$(owner enrollment-key create --label "headless-e2e-$$" 2>"$W/ek.err") || fail "enrollment-key create: $(cat "$W/ek.err")"
EK_DEVICE=$(sed -n 's/^device \([0-9a-f-]\{36\}\)$/\1/p' "$W/ek.err" | head -1)
[ -n "$EK_DEVICE" ] || fail "no device id on enrollment-key create's stderr"
case $EK in sock_ek_*) ;; *) fail "enrollment-key create printed something other than a sock_ek_ key" ;; esac
[ "$(printf '%s\n' "$EK" | wc -l | tr -d ' ')" = 1 ] || fail "enrollment-key create printed more than the key"
ok "enrollment key minted (device $EK_DEVICE)"

# 2. a box with no login pairs through the key; the phone approves
BOX=$W/headless-box-$$
mkdir -p "$BOX"
! git -C "$BOX" rev-parse --git-dir >/dev/null 2>&1 || fail "$BOX is inside a git repository"
(cd "$BOX" && SOCK_ENROLL=$EK "$SOCK" token >"$W/token.out" 2>"$W/token.err") &
TOKEN_PID=$!
pids+=("$TOKEN_PID")
for _ in $(seq 60); do grep -q 'waiting for approval' "$W/token.err" 2>/dev/null && break; sleep 0.25; done
grep -q 'waiting for approval' "$W/token.err" || fail "sock token never said it was waiting: $(cat "$W/token.err")"
ok "sock token is waiting: $(grep 'waiting for approval' "$W/token.err")"
"$SOCKD_DEV" dev approve-pairing --url "$URL" --token-file "$OWNER_TOKEN_FILE" --wait 60s >"$W/approve.out" 2>&1 ||
	fail "approve-pairing: $(cat "$W/approve.out")"
MK_DEVICE=$(sed -n 's/^machine key \([0-9a-f-]\{36\}\) collected$/\1/p' "$W/approve.out")
wait "$TOKEN_PID" || fail "sock token exited $?: $(cat "$W/token.err")"
ok "approved as the phone: $(head -1 "$W/approve.out")"
[ "$(wc -l <"$W/token.out" | tr -d ' ')" = 1 ] || fail "sock token's stdout is not one line"
grep -q '^sock_pt_' "$W/token.out" || fail "sock token's stdout is not a sock_pt_ token"
grep -q '^machine_key = ' "$XDG_CONFIG_HOME/sock/config.toml" || fail "no machine_key in the config file"
[ -n "$MK_DEVICE" ] || fail "no machine key device from approve-pairing"
WANT="$(basename "$BOX") $(id -un)@$(hostname | cut -d. -f1)"
PUPPET_ID=$(owner puppets --json | python3 -c '
import json,sys
for l in sys.stdin:
    if not l.strip(): continue
    p=json.loads(l).get("puppet",{})
    if p.get("displayName")==sys.argv[1]: print(p["id"]); break' "$WANT")
[ -n "$PUPPET_ID" ] || fail "the owner has no puppet named '$WANT'"
ok "stdout is one sock_pt_ token, machine_key saved, puppet '$WANT' ($PUPPET_ID)"
(cd "$BOX" && "$SOCK" token >"$W/token2.out" 2>"$W/token2.err") || fail "second sock token: $(cat "$W/token2.err")"
cmp -s "$W/token.out" "$W/token2.out" || fail "a second sock token printed another token"
! grep -q 'pairing' "$W/token2.err" || fail "a second sock token paired again"
ok "a second sock token reuses the machine key: same token, no pairing"

# 3. notify reaches the owner
(cd "$BOX" && "$SOCK" notify "hi-$$" 2>"$W/notify.err") || fail "notify: $(cat "$W/notify.err")"
SENT=$(sed -n 's/^sent \(.*\)$/\1/p' "$W/notify.err")
[ -n "$SENT" ] || fail "notify's stderr has no 'sent <id>': $(cat "$W/notify.err")"
fetch_until "$W/owner.jsonl" "hi-$$" || fail "the owner never received hi-$$"
[ "$(msg "$W/owner.jsonl" "hi-$$" id)" = "$SENT" ] || fail "the owner's hi-$$ is not message $SENT"
[ "$(msg "$W/owner.jsonl" "hi-$$" senderId)" = "$PUPPET_ID" ] || fail "hi-$$ is not from the puppet"
DIRECT=$(msg "$W/owner.jsonl" "hi-$$" conversationId)
ok "notify: stderr 'sent $SENT', the owner received it from the puppet in $DIRECT"

# answer <question> <reply>: the owner waits for the question, then replies in the direct
answer() {
	fetch_until "$W/owner.jsonl" "$1" || fail "the owner never received '$1'"
	[ "$(msg "$W/owner.jsonl" "$1" conversationId)" = "$DIRECT" ] || fail "'$1' is not in the direct"
	owner send --conversation "$DIRECT" "$2" >/dev/null || fail "owner send '$2'"
}

# 4. ask, answered by the owner
(cd "$BOX" && "$SOCK" ask --timeout 60s "ok-$$?" >"$W/ask.out" 2>"$W/ask.err") &
ASK_PID=$!
pids+=("$ASK_PID")
answer "ok-$$?" "yes-$$"
wait "$ASK_PID" || fail "ask exited $?: $(cat "$W/ask.err")"
[ "$(cat "$W/ask.out")" = "yes-$$" ] || fail "ask printed '$(cat "$W/ask.out")', want yes-$$"
ok "ask printed the owner's reply and exited 0"

# 5. listen --project --exec alongside an ask: the reply goes to the ask
(cd "$BOX" && "$SOCK" listen --project "$BOX" --exec "cat >>'$W/exec.out'; echo >>'$W/exec.out'" >/dev/null 2>"$W/listen.err") &
pids+=("$!")
sleep 2
GROUP=$(owner --json conversations group "$PUPPET_ID" | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])') ||
	fail "the owner could not make a group with the puppet"
(cd "$BOX" && "$SOCK" ask --timeout 60s "again-$$?" >"$W/ask2.out" 2>"$W/ask2.err") &
ASK_PID=$!
pids+=("$ASK_PID")
fetch_until "$W/owner.jsonl" "again-$$?" || fail "the owner never received 'again-$$?'"
# the open ask must leave the listener its other deliveries
owner send --conversation "$GROUP" "side-$$" >/dev/null || fail "owner send side-$$"
for _ in $(seq 40); do grep -q "side-$$" "$W/exec.out" 2>/dev/null && break; sleep 0.25; done
grep -q "side-$$" "$W/exec.out" 2>/dev/null || fail "listen --exec never got side-$$ while the ask was open: $(cat "$W/listen.err")"
ok "while the ask was open, a message in another conversation reached listen --exec"
answer "again-$$?" "yes2-$$"
wait "$ASK_PID" || fail "ask beside listen exited $?: $(cat "$W/ask2.err")"
[ "$(cat "$W/ask2.out")" = "yes2-$$" ] || fail "ask beside listen printed '$(cat "$W/ask2.out")', want yes2-$$"
# a message with no ask open goes to --exec, so listen was live all along
owner send --conversation "$DIRECT" "plain-$$" >/dev/null || fail "owner send plain-$$"
for _ in $(seq 40); do grep -q "plain-$$" "$W/exec.out" 2>/dev/null && break; sleep 0.25; done
grep -q "plain-$$" "$W/exec.out" 2>/dev/null || fail "listen --exec never got plain-$$: $(cat "$W/listen.err")"
! grep -q "yes2-$$" "$W/exec.out" || fail "listen --exec also got the ask's reply"
ok "with listen --exec running, the reply reached the ask and not --exec; a later message reached --exec"

# 6. cleanup leaves the hub as found
cleanup
[ "$(devices)" = "$DEVICES_BEFORE" ] || fail "the owner's devices differ from before the run"
! owner puppets --json | grep -qF "$WANT" || fail "puppet '$WANT' is still there"
ok "cleanup: puppet erased, machine key and enrollment key revoked, devices as found (an earlier enrollment key stays revoked)"

echo "PASS: enrollment key, pairing, token, notify, ask, ask beside listen"
