#!/usr/bin/env bash
# Copyright the docker-net-dhcp contributors.
# SPDX-License-Identifier: GPL-3.0-only

# Table-driven tests for check-code-scanning-alerts.sh (#1479). `gh` is a
# stub earlier on PATH that logs its argv and prints the case's body, so
# every case asserts the verdict, and the last ones assert the API call.
set -u

HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=scripts/tmpdir-guard.sh
. "$HERE/tmpdir-guard.sh"
CHECK="$HERE/check-code-scanning-alerts.sh"
guarded_tmpdir TMP

pass=0
fail=0
ok() { printf 'PASS  %s\n' "$1"; pass=$((pass + 1)); }
no() { printf 'FAIL  %s\n' "$1" >&2; fail=$((fail + 1)); }

STUB="$TMP/bin"
mkdir -p "$STUB"
cat > "$STUB/gh" <<'STUBEOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$GH_STUB_LOG"
[ -n "${GH_STUB_ERR:-}" ] && printf '%s\n' "$GH_STUB_ERR" >&2
cat "$GH_STUB_BODY"
exit "${GH_STUB_RC:-0}"
STUBEOF
chmod +x "$STUB/gh"

alert() { # <number> <state> <security_severity_level|null> <tool> [<rule id>]
    local ssl="$3"
    [ "$ssl" = null ] || ssl="\"$ssl\""
    printf '{"number":%s,"state":"%s","rule":{"id":"%s","severity":"error","security_severity_level":%s},"tool":{"name":"%s"},"html_url":"https://github.com/o/r/security/code-scanning/%s"}' \
        "$1" "$2" "${5:-CVE-2026-$1}" "$ssl" "$4" "$1"
}

# <name> <want-exit> <body> [<expect> [<gh rc> [<gh stderr>]]]
gate_case() {
    local name="$1" want="$2" body="$3" expect="${4:-}" out rc
    printf '%s' "$body" > "$TMP/body"
    : > "$TMP/gh.log"
    out="$(PATH="$STUB:$PATH" GH_STUB_LOG="$TMP/gh.log" GH_STUB_BODY="$TMP/body" \
        GH_STUB_RC="${5:-0}" GH_STUB_ERR="${6:-}" GITHUB_REPOSITORY=o/r bash "$CHECK" 2>&1)"
    rc=$?
    if [ "$rc" -ne "$want" ]; then
        no "$name (exit $rc, want $want)"
        printf '%s\n' "$out" | sed 's/^/      /' >&2
        return
    fi
    if [ -n "$expect" ] && ! printf '%s' "$out" | grep -F -- "$expect" >/dev/null; then
        no "$name (exit $rc as wanted, but the output does not name '$expect')"
        printf '%s\n' "$out" | sed 's/^/      /' >&2
        return
    fi
    ok "$name"
}

H="$(alert 209 open high Trivy)"
C="$(alert 300 open critical CodeQL go/sql-injection)"
M="$(alert 7 open medium Trivy)"
L="$(alert 8 open low Scorecard PinnedDependenciesID)"

gate_case "no open alert passes" 0 '[]' "0 open code-scanning alert(s)"
gate_case "medium and low only pass" 0 "[$M,$L]" "2 open code-scanning alert(s) on the default branch, none HIGH or CRITICAL"
gate_case "one open HIGH is refused and named" 1 "[$M,$H]" \
    "CVE-2026-209 (Trivy, HIGH) https://github.com/o/r/security/code-scanning/209"
gate_case "one open CRITICAL is refused and named" 1 "[$C]" \
    "go/sql-injection (CodeQL, CRITICAL) https://github.com/o/r/security/code-scanning/300"
gate_case "HIGH and CRITICAL together are both counted" 1 "[$H,$M,$C]" "2 open HIGH or CRITICAL"
gate_case "a HIGH from a tool other than Trivy is refused" 1 "[$(alert 12 open high Scorecard TokenPermissionsID)]" \
    "TokenPermissionsID (Scorecard, HIGH)"
gate_case "an upper-case severity is refused" 1 "[$(alert 13 open HIGH Trivy)]" "CVE-2026-13 (Trivy, HIGH)"
gate_case "a HIGH on the second page is refused" 1 "[$M][$H]" "CVE-2026-209 (Trivy, HIGH)"
gate_case "dismissed and fixed HIGH alerts pass" 0 \
    "[$(alert 20 dismissed high Trivy),$(alert 21 fixed critical CodeQL)]" "0 open code-scanning alert(s)"
gate_case "an open alert with no security severity passes, as scoped" 0 "[$(alert 22 open null Trivy)]" \
    "1 open code-scanning alert(s)"

gate_case "a failed read is a cannot-judge" 2 '{"message":"Resource not accessible by integration"}' \
    "gh exit 1" 1 "gh: Resource not accessible by integration (HTTP 403)"
gate_case "a failed second page is a cannot-judge" 2 "[$M]" "gh exit 1" 1 "gh: Server Error (HTTP 502)"
gate_case "an empty body is a cannot-judge" 2 '' "returned nothing at all"
gate_case "an error object read with exit 0 is a cannot-judge" 2 '{"message":"no analysis found"}' "not a list of alerts"
gate_case "a page that is not JSON is a cannot-judge" 2 "[$M]<html>" "not a list of alerts"
gate_case "an alert without a state is a cannot-judge" 2 '[{"rule":{"security_severity_level":"high"}}]' "not a list of alerts"

: > "$TMP/gh.log"
printf '[]' > "$TMP/body"
out="$(PATH="$STUB:$PATH" GH_STUB_LOG="$TMP/gh.log" GH_STUB_BODY="$TMP/body" GITHUB_REPOSITORY='' \
    bash "$CHECK" 2>&1)"
rc=$?
if [ "$rc" -eq 2 ] && [ ! -s "$TMP/gh.log" ]; then
    ok "no repository named is a cannot-judge before any read"
else
    no "no repository named (exit $rc, gh calls: $(wc -l < "$TMP/gh.log"))"
fi

gate_case "the API call is recorded" 0 '[]'
argv="$(cat "$TMP/gh.log")"
if [ "$(wc -l < "$TMP/gh.log")" -eq 1 ]; then ok "exactly one gh call"; else no "gh was called $(wc -l < "$TMP/gh.log") times"; fi
for want in 'api ' '--paginate' 'repos/o/r/code-scanning/alerts?' 'state=open'; do
    case "$argv" in
        *"$want"*) ok "the call carries '$want'" ;;
        *) no "the call does not carry '$want': $argv" ;;
    esac
done
for refuse in 'ref=' 'tool_name=' 'tool_guid=' 'severity=' '--jq' '-q '; do
    case "$argv" in
        *"$refuse"*) no "the call carries '$refuse', which narrows or reshapes the read: $argv" ;;
        *) ok "the call carries no '$refuse'" ;;
    esac
done

echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
