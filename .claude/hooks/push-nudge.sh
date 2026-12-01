#!/usr/bin/env bash
# PostToolUse hook (Bash): after a `git push` that updated a remote ref, reminds Claude to read the
# SonarQube Cloud result once CI has finished. Advisory, always exits 0.
set -uo pipefail

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
hook_input

cmd=$(json_get .tool_input.command) || exit 0
# git, global options (-C <dir>, -c <k=v>, --no-pager, ...), then push and its arguments.
push=$(grep -oE '(^|[[:space:];&|(])git([[:space:]]+(-[Cc][[:space:]]+[^[:space:]]+|--?[[:alnum:]_-]+(=[^[:space:]]+)?))*[[:space:]]+push([[:space:]][^;&|]*|$)' <<<"$cmd" | head -n 1)
[[ -n $push ]] || exit 0
# A dry run pushes nothing.
grep -qE '[[:space:]](--dry-run|-n)([[:space:]]|$)' <<<"$push" && exit 0

# A ref was updated: "abc..def  x -> x", "+ abc...def x -> x (forced update)" or "* [new branch] x -> x".
output="$(json_get .tool_response.stdout)
$(json_get .tool_response.stderr)"
grep -qE '^[[:space:]]*[*+]?[[:space:]]*(\[new [a-z]+\]|[0-9a-f]+\.\.\.?[0-9a-f]+)[[:space:]]+[^[:space:]]+[[:space:]]+->[[:space:]]+[^[:space:]]+' <<<"$output" || exit 0

emit_context PostToolUse "CI and SonarQube Cloud now run. When CI has finished, check the SonarQube Cloud quality gate and issues of this branch or pull request with the sonarqube MCP tools (project key in sonar-project.properties; not configured: sonarcloud.io) and fix new issues; a fixed finding that can recur gets a guard (lint rule, test) in the same change."
exit 0
