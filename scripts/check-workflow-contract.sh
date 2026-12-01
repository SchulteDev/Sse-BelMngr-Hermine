#!/usr/bin/env bash
# Fails if .github/workflows/ci.yml lost a job that branch protection requires as a status check
# (lint, test, build). Renaming one of them would silently block every pull request.
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

workflow=.github/workflows/ci.yml
missing=()
for job in lint test build; do
	# Jobs are top-level keys under "jobs:", indented by two spaces.
	if ! sed -n '/^jobs:/,$p' "$workflow" | grep -qE "^  ${job}:[[:space:]]*(#.*)?$"; then
		missing+=("$job")
	fi
done

if [ ${#missing[@]} -gt 0 ]; then
	echo "$workflow is missing the required job(s): ${missing[*]}" >&2
	echo "Branch protection requires the status checks lint, test and build." >&2
	exit 1
fi
echo "$workflow has the required jobs lint, test and build."
