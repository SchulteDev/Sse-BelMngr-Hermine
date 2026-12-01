#!/usr/bin/env bash
# PostToolUse hook (Bash): after a `git push` that updated a remote ref, reminds Claude to read the
# SonarQube Cloud result once CI has finished. Advisory, always exits 0.
set -uo pipefail

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
hook_input
command -v python3 >/dev/null 2>&1 || exit 0

python3 -c '
import json, re, sys
payload = json.loads(sys.argv[1] or "{}")
command = (payload.get("tool_input") or {}).get("command", "")
response = payload.get("tool_response") or {}
if not isinstance(response, dict):
    response = {}
output = str(response.get("stdout", "")) + "\n" + str(response.get("stderr", ""))

# git, global options (-C <dir>, -c <k=v>, --no-pager, ...), then push; --dry-run/-n pushes nothing.
push = re.search(r"(^|[\s;&|(])git(\s+(-[Cc]\s+\S+|--git-dir[= ]\S+|--work-tree[= ]\S+|--?[\w-]+(=\S+)?))*\s+push(?=\s|$)(?P<args>[^;&|]*)", command)
if not push or re.search(r"(^|\s)(--dry-run|-n)(\s|$)", push.group("args")):
    sys.exit(0)
# A ref was updated: "abc..def  x -> x", "+ abc...def x -> x (forced update)" or "* [new branch] x -> x".
if not re.search(r"^\s*[*+ ]?\s*(\[new [a-z]+\]|[0-9a-f]+\.\.\.?[0-9a-f]+)\s+\S+\s+->\s+\S+", output, re.M):
    sys.exit(0)
print(json.dumps({"hookSpecificOutput": {"hookEventName": "PostToolUse", "additionalContext":
    "CI and SonarQube Cloud now run. When CI has finished, run `make sonar` (`make sonar PR=<number>` for a "
    "pull request) and fix new issues; a fixed finding that can recur gets a guard (lint rule, test) in the "
    "same change."}}))
' "$HOOK_INPUT"
exit 0
