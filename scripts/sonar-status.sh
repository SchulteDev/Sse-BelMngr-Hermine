#!/usr/bin/env bash
# Shows what SonarQube Cloud found for a branch or pull request: quality gate (with failing
# conditions), coverage on new code, open issues and security hotspots to review.
# Exits 1 if the quality gate is not OK or the analysis cannot be read.
#
#   scripts/sonar-status.sh              # current git branch
#   BRANCH=main scripts/sonar-status.sh
#   PR=12 scripts/sonar-status.sh        # pull request 12
#
# The project is public, so no token is needed; SONAR_TOKEN is sent if set.
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

if ! command -v python3 >/dev/null 2>&1; then
	echo "sonar-status: python3 not found" >&2
	exit 1
fi

property() {
	local key=$1
	sed -n "s/^$key=//p" sonar-project.properties
}
export SONAR_PROJECT=${SONAR_PROJECT:-$(property sonar.projectKey)}
export SONAR_HOST=${SONAR_HOST:-https://sonarcloud.io}
export PR=${PR:-}
export BRANCH=${BRANCH:-$(git rev-parse --abbrev-ref HEAD)}
LOCAL_HEAD=$(git rev-parse HEAD)
export LOCAL_HEAD

exec python3 -I - <<'PY'
import base64, json, os, sys, urllib.error, urllib.parse, urllib.request

host, project = os.environ["SONAR_HOST"], os.environ["SONAR_PROJECT"]
pr, branch, token = os.environ["PR"], os.environ["BRANCH"], os.environ.get("SONAR_TOKEN", "")
scope = {"pullRequest": pr} if pr else {"branch": branch}
label = f"pull request {pr}" if pr else f"branch {branch}"


def get(path, **params):
    url = f"{host}/api/{path}?{urllib.parse.urlencode({**params, **scope})}"
    request = urllib.request.Request(url)
    if token:
        request.add_header("Authorization", "Basic " + base64.b64encode(f"{token}:".encode()).decode())
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return json.load(response)
    except urllib.error.HTTPError as err:
        detail = err.read().decode(errors="replace")[:300]
        hint = {403: "The plan analyses only main and pull requests: use BRANCH=main or PR=<number>.",
                404: "Not analysed yet? CI runs SonarQube Cloud after the tests; wait for the sonar job."}
        sys.exit(f"sonar-status: {label} not readable ({err.code} {path}): {detail}\n{hint.get(err.code, '')}")
    except urllib.error.URLError as err:
        sys.exit(f"sonar-status: {host} not reachable: {err.reason}")


def where(item):
    path = item.get("component", "").split(":", 1)[-1]
    return f"{path}:{item['line']}" if item.get("line") else path


gate = get("qualitygates/project_status", projectKey=project)["projectStatus"]
status = gate["status"]
print(f"SonarQube Cloud, {project}, {label}")

if not pr:
    analyses = get("project_analyses/search", project=project, ps=1)["analyses"]
    if analyses:
        revision = analyses[0].get("revision", "")
        stale = "" if revision == os.environ["LOCAL_HEAD"] else " (not your local HEAD: push and wait for CI)"
        print(f"Analysis {analyses[0]['date']} of {revision[:12]}{stale}")

print(f"Quality gate: {status}")
for condition in gate.get("conditions", []):
    if condition["status"] != "OK":
        print(f"  FAILED {condition['metricKey']}: {condition.get('actualValue', '?')} "
              f"(fails if {condition['comparator']} {condition['errorThreshold']})")

metrics = {"new_coverage": "Coverage on new code", "coverage": "Coverage overall",
           "new_duplicated_lines_density": "Duplication on new code"}
measures = get("measures/component", component=project, metricKeys=",".join(metrics))["component"]["measures"]
for measure in measures:
    value = measure.get("value") or (measure.get("periods") or [{}])[0].get("value")
    if value is not None:
        print(f"{metrics[measure['metric']]}: {float(value):.1f} %")

issues = get("issues/search", componentKeys=project, issueStatuses="OPEN,CONFIRMED", ps=500)
print(f"Open issues: {issues['total']}")
for issue in issues["issues"]:
    print(f"  {where(issue)}  {issue['rule']}  {issue.get('severity', '')}  {issue['message']}")

hotspots = get("hotspots/search", projectKey=project, status="TO_REVIEW", ps=500)
print(f"Security hotspots to review: {hotspots['paging']['total']}")
for hotspot in hotspots["hotspots"]:
    print(f"  {where(hotspot)}  {hotspot.get('ruleKey', '')}  {hotspot['message']}")

if status != "OK":
    sys.stdout.flush()
    print("Fix the findings above; a finding that can recur gets a guard (lint rule, test) in the same change.",
          file=sys.stderr)
    sys.exit(1)
PY
