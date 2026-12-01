#!/usr/bin/env bash
# PreToolUse hook (Bash): blocks (exit 2) commands that could touch real BelegManager data:
#   a) any command mentioning the real data directory "BelegManager-Daten";
#   b) running the CLI (go run . / go run main.go / an Sse-BelMngr-Hermine binary) without an
#      explicit --beleg-manager-data-directory, because the default is the real data directory.
#      --help/-h/--version/-v/help are allowed.
# Quoted strings and heredoc bodies are ignored, so grep patterns, commit messages and the like
# that merely mention the binary do not count as running it.
set -uo pipefail

# shellcheck source=lib.sh
. "$(dirname "$0")/lib.sh"
hook_input

cmd=$(json_get .tool_input.command) || exit 0
[ -n "$cmd" ] || exit 0

block() {
	echo "Blocked by .claude/hooks/guard-bash.sh: $1" >&2
	exit 2
}

if grep -qi 'BelegManager-Daten' <<<"$cmd"; then
	block "the command mentions the real BelegManager data directory (BelegManager-Daten). Never read or write it; work on a copy of internal/belegmanager/testdata/BelegManager_empty.db4 in a temporary directory. To search the code for the name, use the Grep tool."
fi

# Turn the command into one simple command per line: quoted strings become Q, heredoc bodies
# are dropped, and ; & | ( ) ` and unescaped newlines separate commands.
segments=$(awk '
BEGIN { q = ""; heredoc = ""; sq = sprintf("%c", 39); dq = "\""
	hd_re = "^-?[ \t]*[" sq dq "]?[A-Za-z_][A-Za-z0-9_]*[" sq dq "]?"; quote_re = "[" sq dq "]" }
{
	line = $0
	if (heredoc != "") {
		t = line; sub(/^\t+/, "", t)
		if (t == heredoc) heredoc = ""
		next
	}
	out = ""; pending = ""; cont = 0; n = length(line)
	for (i = 1; i <= n; i++) {
		c = substr(line, i, 1)
		if (q == sq) { if (c == sq) q = ""; continue }
		if (q == "\"") { if (c == "\\") { i++; continue }; if (c == "\"") q = ""; continue }
		if (c == "\\") { if (i == n) cont = 1; else out = out substr(line, i + 1, 1); i++; continue }
		if (c == sq || c == dq) { q = c; out = out "Q"; continue }
		if (substr(line, i, 2) == "<<" && substr(line, i, 3) != "<<<") {
			rest = substr(line, i + 2)
			if (match(rest, hd_re)) {
				w = substr(rest, 1, RLENGTH); sub(/^-?[ \t]*/, "", w); gsub(quote_re, "", w); pending = w
				i += 1 + RLENGTH; out = out " "; continue
			}
		}
		if (index(";&|()`", c)) { out = out "\n"; continue }
		out = out c
	}
	printf "%s", out
	if (!cont && q == "") printf "\n"; else if (!cont) printf " "
	if (pending != "") heredoc = pending
}' <<<"$cmd")

module=github.com/SchulteDev/Sse-BelMngr-Hermine
# go run flags that take a separate value (go help build).
go_value_flags=' -C -p -ldflags -gcflags -asmflags -gccgoflags -tags -mod -modfile -overlay -pgo -pkgdir -toolexec -exec -buildmode -compiler -installsuffix -covermode -coverpkg -o '

while IFS= read -r segment; do
	read -ra tokens <<<"$segment" || true
	[ ${#tokens[@]} -gt 0 ] || continue

	# Skip variable assignments and wrappers such as env, time, nohup, timeout 30.
	i=0
	while [ $i -lt ${#tokens[@]} ]; do
		t=${tokens[$i]}
		case "$t" in
		[A-Za-z_]*=*) i=$((i + 1)) ;;
		env | time | nohup | exec | command | nice | sudo | stdbuf) i=$((i + 1)) ;;
		timeout)
			i=$((i + 1))
			while [ $i -lt ${#tokens[@]} ] && [[ ${tokens[$i]} == -* || ${tokens[$i]} =~ ^[0-9.]+[smhd]?$ ]]; do
				i=$((i + 1))
			done
			;;
		*) break ;;
		esac
	done
	[ $i -lt ${#tokens[@]} ] || continue

	cli=0
	first=${tokens[$i]}
	if [ "$first" = go ] && [ "${tokens[$((i + 1))]:-}" = run ]; then
		# The first non-flag argument after "go run" is the package; the rest are program args.
		j=$((i + 2))
		while [ $j -lt ${#tokens[@]} ] && [[ ${tokens[$j]} == -* ]]; do
			if [[ ${tokens[$j]} != *=* && $go_value_flags == *" ${tokens[$j]} "* ]]; then
				j=$((j + 1))
			fi
			j=$((j + 1))
		done
		pkg=${tokens[$j]:-}
		case "$pkg" in
		. | ./ | main.go | ./main.go | "$module" | "$module"@* | */Sse-BelMngr-Hermine | */Sse-BelMngr-Hermine/ | */Sse-BelMngr-Hermine/main.go)
			cli=1
			args=("${tokens[@]:$((j + 1))}")
			;;
		esac
	else
		case "${first##*/}" in
		Sse-BelMngr-Hermine | Sse-BelMngr-Hermine.exe | Sse-BelMngr-Hermine_*)
			cli=1
			args=("${tokens[@]:$((i + 1))}")
			;;
		esac
	fi
	[ $cli -eq 1 ] || continue

	safe=0
	for a in "${args[@]}"; do
		case "$a" in
		--help | -h | --version | -v | help | --beleg-manager-data-directory | --beleg-manager-data-directory=*)
			safe=1
			;;
		esac
	done
	if [ $safe -eq 0 ]; then
		block "this runs the CLI without --beleg-manager-data-directory, so it would use the real BelegManager data directory. Pass --beleg-manager-data-directory=<temporary directory> holding a copy of internal/belegmanager/testdata/BelegManager_empty.db4."
	fi
done <<<"$segments"

exit 0
