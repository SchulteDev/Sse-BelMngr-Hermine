# Sourced by the git and Claude Code hooks: puts the Go toolchains downloaded for go.mod
# (GOTOOLCHAIN=auto) before an older system Go, and the tools from `make tools` on the PATH.
export PATH="$PATH:$HOME/go/bin"
for toolchain in "$HOME"/go/pkg/mod/golang.org/toolchain@*/bin; do
	[ -d "$toolchain" ] && PATH="$toolchain:$PATH"
done
unset toolchain
