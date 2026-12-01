//go:build mage

// Tasks for `go tool mage`; CI runs the same targets. `go tool mage` (= check) is the definition of
// done, `go tool mage -l` lists the targets.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

const (
	all     = "./..."
	host    = ""
	windows = "windows"
)

var Default = Check

// Check runs everything except mutation testing, in parallel.
func Check() {
	mg.Deps(Lint, Cover, TidyCheck, FixCheck, Deadcode, Cross, Secrets, PolicyCheck, Shellcheck, Vuln)
}

// Quick is the fast gate (lint, tests without race and coverage) of the Claude Code Stop hook.
func Quick() error {
	if err := lint(host); err != nil {
		return err
	}
	return sh.RunV("go", "test", all)
}

// Fmt formats all Go files (gofumpt, goimports).
func Fmt() error {
	return tool(host, "golangci-lint", "fmt")
}

// Lint runs golangci-lint (with go vet and the formatting check) for the host and for Windows.
func Lint() {
	mg.Deps(mg.F(lint, host), mg.F(lint, windows))
}

func lint(goos string) error {
	return tool(goos, "golangci-lint", "run", "--allow-parallel-runners", all)
}

// Test runs the tests with race detector, shuffled order and coverage profile; RACE=false disables
// the race detector, which needs cgo and a C toolchain.
func Test() error {
	args := []string{"test", "-shuffle=on", "-coverprofile=coverage.out", "-covermode=atomic", all}
	if os.Getenv("RACE") != "false" {
		args = slices.Insert(args, 1, "-race")
	}
	return sh.RunV("go", args...)
}

// Cover gates the coverage profile of Test (thresholds in .testcoverage.yml).
func Cover() error {
	mg.Deps(Test)
	return tool(host, "go-test-coverage", "--config=.testcoverage.yml")
}

// Mutation runs the mutation testing gate (thresholds in .gremlins.yaml; slow).
func Mutation() error {
	return tool(host, "gremlins", "unleash", "--config=.gremlins.yaml")
}

// Vuln reports known vulnerabilities (govulncheck).
func Vuln() error {
	return tool(host, "govulncheck", all)
}

// TidyCheck fails if go.mod or go.sum are not tidy.
func TidyCheck() error {
	return sh.RunV("go", "mod", "tidy", "-diff")
}

// FixCheck fails if `go fix` would modernize something, for the host and for Windows.
func FixCheck() {
	mg.Deps(mg.F(fixCheck, host), mg.F(fixCheck, windows))
}

func fixCheck(goos string) error {
	return sh.RunWithV(goosEnv(goos), "go", "fix", "-diff", all)
}

// Deadcode fails on unreachable functions for Linux and Windows (tests count as callers).
func Deadcode() {
	mg.Deps(mg.F(deadcode, "linux"), mg.F(deadcode, windows))
}

func deadcode(goos string) error {
	bin, env, err := toolCmd(goos, "deadcode")
	if err != nil {
		return err
	}
	out, err := sh.OutputWith(env, bin, "-test", all)
	if err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("GOOS=%s deadcode found unreachable functions:\n%s", goos, out)
	}
	return nil
}

// Cross builds for Windows and macOS and compiles the tests for Windows.
func Cross() (err error) {
	for _, goos := range []string{windows, "darwin"} {
		if err := sh.RunWithV(goosEnv(goos), "go", "build", "-o", os.DevNull, all); err != nil {
			return err
		}
	}
	out, err := os.MkdirTemp("", "cross")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(out)) }()
	return sh.RunWithV(goosEnv(windows), "go", "test", "-c", "-o", out+string(filepath.Separator), all)
}

// Fuzz fuzzes the VAT rate parser for FUZZTIME (default 10s) as a smoke test.
func Fuzz() error {
	fuzztime := os.Getenv("FUZZTIME")
	if fuzztime == "" {
		fuzztime = "10s"
	}
	return sh.RunV("go", "test", "-run=^$", "-fuzz=FuzzParseVATRate", "-fuzztime="+fuzztime, "./internal/docintel")
}

// Secrets scans all commits and the staged and unstaged changes for secrets and personal paths
// (gitleaks; untracked files are scanned once staged).
func Secrets() error {
	for _, mode := range [][]string{nil, {"--staged"}, {"--pre-commit"}} {
		args := append(append([]string{"git", "--no-banner", "--redact", "-v"}, mode...), ".")
		if err := tool(host, "gitleaks", args...); err != nil {
			return err
		}
	}
	return nil
}

// PolicyCheck fails if ci.yml lacks a CI job that branch protection requires.
func PolicyCheck() error {
	ci, err := os.ReadFile(".github/workflows/ci.yml")
	if err != nil {
		return err
	}
	for _, job := range []string{"lint", "test", "build"} {
		if !regexp.MustCompile(`(?m)^  ` + job + `:`).Match(ci) {
			return fmt.Errorf("ci.yml lacks the required job %s", job)
		}
	}
	return nil
}

// Shellcheck checks the bash scripts and hooks (.shellcheckrc); skipped with a hint if shellcheck is
// missing, except in CI (GitHub Actions sets CI).
func Shellcheck() error {
	if _, err := exec.LookPath("shellcheck"); err != nil {
		if os.Getenv("CI") != "" {
			return errors.New("shellcheck not installed, required in CI")
		}
		fmt.Fprintln(os.Stderr, "shellcheck not installed (e.g. apt install shellcheck): skipped")
		return nil
	}
	hooks, _ := filepath.Glob(".claude/hooks/*.sh")
	githooks, _ := filepath.Glob(".githooks/*")
	return sh.RunV("shellcheck", slices.Concat([]string{"-x"}, hooks, githooks)...)
}

// Hooks enables the repository's git hooks (.githooks).
func Hooks() error {
	return sh.RunV("git", "config", "core.hooksPath", ".githooks")
}

// tool runs a tool of tools/go.mod that analyses for goos (host: the host).
func tool(goos, name string, args ...string) error {
	bin, env, err := toolCmd(goos, name)
	if err != nil {
		return err
	}
	return sh.RunWithV(env, bin, args...)
}

// toolCmd builds a tool of tools/go.mod for the host and returns it with the environment that
// `go tool` would give it, plus GOOS: `GOOS=windows go tool …` would build the tool for Windows.
func toolCmd(goos, name string) (string, map[string]string, error) {
	bin, err := sh.Output("go", "tool", "-n", "-modfile=tools/go.mod", name)
	if err != nil {
		return "", nil, err
	}
	goroot, err := sh.Output("go", "env", "GOROOT")
	if err != nil {
		return "", nil, err
	}
	env := goosEnv(goos)
	// The tools run `go`; an older Go first on PATH reports its own version to them (govulncheck).
	env["PATH"] = filepath.Join(goroot, "bin") + string(os.PathListSeparator) + os.Getenv("PATH")
	return bin, env, nil
}

func goosEnv(goos string) map[string]string {
	if goos == host {
		return map[string]string{}
	}
	return map[string]string{"GOOS": goos}
}
