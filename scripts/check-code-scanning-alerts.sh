#!/usr/bin/env bash
# Copyright the docker-net-dhcp contributors.
# SPDX-License-Identifier: GPL-3.0-only

# Refuse a release while a HIGH or CRITICAL code-scanning alert is open on
# the default branch analysis (#1479). v2.8.0 published about four hours
# after Trivy opened a HIGH alert on its busybox (#1475); nothing on the
# release path read the alerts.
#
# Every tool counts and no `ref`, `tool_name` or `severity` filter is sent:
# the API's default ref is the default branch, and severity is judged here
# on `rule.security_severity_level`. A failed, empty or non-array read is a
# cannot-judge, never a pass.
#
# Expires-when: GitHub refuses a tag or release itself while such an alert
#   is open, or the release path stops publishing images (#1479).
#
# Usage: check-code-scanning-alerts.sh [<owner/repo>]   (default $GITHUB_REPOSITORY)
# Exit:  0 no open HIGH or CRITICAL alert, 1 at least one, 2 cannot judge.
set -uo pipefail
# shellcheck source=scripts/gatelib.sh
. "$(dirname "${BASH_SOURCE[0]}")/gatelib.sh" || exit 2

REPO="${1:-${GITHUB_REPOSITORY:-}}"
[ -n "$REPO" ] || gate_refuse "no repository named: pass <owner/repo> or set GITHUB_REPOSITORY."
command -v gh >/dev/null 2>&1 || gate_refuse "gh is required to read the code-scanning alerts."
command -v jq >/dev/null 2>&1 || gate_refuse "jq is required to read the code-scanning alerts."

BODY="$(mktemp)" || gate_refuse "mktemp failed."
ERR="$(mktemp)" || { rm -f "$BODY"; gate_refuse "mktemp failed."; }
trap 'rm -f "$BODY" "$ERR"' EXIT

gh api --paginate "repos/${REPO}/code-scanning/alerts?state=open&per_page=100" >"$BODY" 2>"$ERR"
rc=$?
if [ "$rc" -ne 0 ]; then
    gate_refuse "reading the open code-scanning alerts of ${REPO} failed (gh exit ${rc}): $(head -c 400 "$ERR" | tr '\n' ' ')"
fi
[ -s "$BODY" ] || gate_refuse "the code-scanning alert read for ${REPO} returned nothing at all; an empty answer is not zero alerts."
jq -e -s 'length > 0 and all(.[]; type == "array") and all(.[][]; type == "object" and (.state | type) == "string")' \
    "$BODY" >/dev/null 2>&1 \
    || gate_refuse "the code-scanning alert read for ${REPO} is not a list of alerts: $(head -c 400 "$BODY" | tr '\n' ' ')"

open="$(jq -s '[add[] | select(.state == "open")] | length' "$BODY")" \
    || gate_refuse "counting the open alerts failed."
hits="$(jq -r -s '
    add[]
    | select(.state == "open")
    | ((.rule.security_severity_level // "") | ascii_downcase) as $s
    | select($s == "high" or $s == "critical")
    | [($s | ascii_upcase), (.rule.id // "?"), (.tool.name // "?"), (.html_url // "?")]
    | @tsv' "$BODY")" || gate_refuse "filtering the open alerts failed."

if [ -z "$hits" ]; then
    echo "PASS  ${REPO}: ${open} open code-scanning alert(s) on the default branch, none HIGH or CRITICAL."
    exit 0
fi

n=0
while IFS=$'\t' read -r sev rule tool url; do
    n=$((n + 1))
    echo "::error title=Open ${sev} code-scanning alert::${rule} (${tool}, ${sev}) ${url}" >&2
done <<< "$hits"
echo "FAIL  ${REPO}: ${n} open HIGH or CRITICAL code-scanning alert(s) on the default branch; nothing was published." >&2
echo "      Fix each one, or dismiss it with a reason in the code-scanning UI, then re-run this workflow." >&2
exit 1
