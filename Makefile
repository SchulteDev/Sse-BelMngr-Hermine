# Single entry point for all checks; CI runs the same targets.
# `make check` is the definition of done, `make help` lists the targets.

SHELL := bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := check
MAKEFLAGS += --no-print-directory

GO ?= go
GOLANGCI_LINT ?= golangci-lint
GOVULNCHECK ?= govulncheck
GREMLINS ?= gremlins
GITLEAKS ?= gitleaks

# Tool versions (Renovate updates them via the "# renovate:" comments).
# renovate: datasource=github-releases depName=golangci/golangci-lint
GOLANGCI_LINT_VERSION ?= v2.15.0
# renovate: datasource=go depName=golang.org/x/vuln
GOVULNCHECK_VERSION ?= v1.10.0
# renovate: datasource=go depName=github.com/go-gremlins/gremlins
GREMLINS_VERSION ?= v0.7.0
# renovate: datasource=go depName=github.com/vladopajic/go-test-coverage/v2
GO_TEST_COVERAGE_VERSION ?= v2.23.1
# renovate: datasource=go depName=golang.org/x/tools
X_TOOLS_VERSION ?= v0.53.0
# renovate: datasource=go depName=golang.org/x/tools/gopls
GOPLS_VERSION ?= v0.24.0
# renovate: datasource=go depName=github.com/zricethezav/gitleaks/v8
GITLEAKS_VERSION ?= v8.30.1

# Every go command uses the Go from go.mod: `go install/run pkg@version` would otherwise build a
# tool with the Go its own go.mod asks for, and a tool built with an older Go refuses this module.
export GOTOOLCHAIN := $(shell $(GO) env GOVERSION)

# -race needs cgo; run `make test RACE=` where no C toolchain is available.
RACE ?= -race
TESTFLAGS ?=
# Extra flags, e.g. COVERFLAGS=--threshold-total=80 or GREMLINSFLAGS=--threshold-efficacy=50.
COVERFLAGS ?=
GREMLINSFLAGS ?=
COVERPROFILE ?= coverage.out
FUZZTIME ?= 10s

.PHONY: help check quick fmt lint test cover mutation vuln tidy-check fix-check deadcode cross fuzz \
	secrets policy-check shellcheck hooks tools tool-golangci-lint tool-govulncheck tool-gremlins \
	tool-gopls tool-gitleaks

help: ## List the targets
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

check: lint cover tidy-check fix-check deadcode cross secrets policy-check shellcheck vuln ## Everything except mutation testing (definition of done; `make -j check` runs it in parallel)

quick: ## Fast gate: lint and tests without race/coverage (used by the Claude Code Stop hook)
	$(GOLANGCI_LINT) run --allow-parallel-runners ./...
	$(GO) test ./...

fmt: ## Format all Go files (gofumpt, goimports)
	$(GOLANGCI_LINT) fmt

lint: ## golangci-lint (includes go vet and the formatting check) for the host and for GOOS=windows
	$(GOLANGCI_LINT) run --allow-parallel-runners ./...
	GOOS=windows $(GOLANGCI_LINT) run --allow-parallel-runners ./...

test: ## Tests with race detector, shuffled order and coverage profile
	$(GO) test $(RACE) -shuffle=on -coverprofile=$(COVERPROFILE) -covermode=atomic $(TESTFLAGS) ./...

cover: test ## Coverage gate on the profile of `make test` (thresholds in .testcoverage.yml)
	$(GO) run github.com/vladopajic/go-test-coverage/v2@$(GO_TEST_COVERAGE_VERSION) --config=.testcoverage.yml $(COVERFLAGS)

mutation: ## Mutation testing gate (thresholds in .gremlins.yaml; slow)
	$(GREMLINS) unleash --config=.gremlins.yaml $(GREMLINSFLAGS)

# govulncheck asks `go list` for the Go version with GO111MODULE=off, where an older system Go does
# not switch toolchains: put the go.mod Go first.
vuln: ## Known vulnerabilities (govulncheck)
	PATH="$$($(GO) env GOROOT)/bin:$$PATH" $(GOVULNCHECK) ./...

tidy-check: ## Fail if go.mod/go.sum are not tidy
	$(GO) mod tidy -diff

fix-check: ## Fail if `go fix` would modernize something
	$(GO) fix -diff ./...
	GOOS=windows $(GO) fix -diff ./...

deadcode: deadcode-linux deadcode-windows ## Fail on unreachable functions (tests count as callers)

# -exec sets GOOS for the analysis only; deadcode itself is built for the host.
deadcode-%:
	@echo "GOOS=$* deadcode -test ./..."
	@out=$$($(GO) run -exec 'env GOOS=$*' golang.org/x/tools/cmd/deadcode@$(X_TOOLS_VERSION) -test ./...); \
	if [ -n "$$out" ]; then echo "$$out" >&2; exit 1; fi

cross: ## Build for windows and darwin, compile the tests for windows
	GOOS=windows $(GO) build -o /dev/null ./...
	GOOS=darwin $(GO) build -o /dev/null ./...
	@out=$$(mktemp -d); trap 'rm -rf "$$out"' EXIT; \
		echo "GOOS=windows $(GO) test -c ./..."; \
		GOOS=windows $(GO) test -c -o "$$out/" ./...

fuzz: ## Fuzz the VAT rate parser for FUZZTIME (default 10s) as a smoke test
	$(GO) test -run='^$$' -fuzz=FuzzParseVATRate -fuzztime=$(FUZZTIME) ./internal/docintel

# gitleaks reads .gitleaks.toml and .gitleaksignore. Untracked files are scanned once staged.
secrets: ## Secrets and personal paths (gitleaks) in all commits and in staged and unstaged changes
	$(GITLEAKS) git --no-banner --redact -v .
	$(GITLEAKS) git --no-banner --redact -v --staged .
	$(GITLEAKS) git --no-banner --redact -v --pre-commit .

policy-check: ## ci.yml has the CI jobs that branch protection requires
	@for job in lint test build; do \
		grep -qE "^  $$job:" .github/workflows/ci.yml || { echo "ci.yml lacks the required job $$job" >&2; exit 1; }; \
	done

# Missing shellcheck fails where CI is set (GitHub Actions sets CI=true), else it is skipped.
shellcheck: ## shellcheck the bash scripts and hooks (.shellcheckrc); skipped with a hint if not installed, except in CI
	@if ! command -v shellcheck >/dev/null 2>&1; then \
		if [ -n "$${CI:-}" ]; then echo "shellcheck not installed, required in CI" >&2; exit 1; fi; \
		echo "shellcheck not installed (e.g. apt install shellcheck): skipped" >&2; exit 0; \
	fi; \
	shellcheck -x .claude/hooks/*.sh .githooks/*

hooks: ## Use the repository's git hooks (.githooks)
	git config core.hooksPath .githooks
	@echo "git hooks enabled: $$(git config core.hooksPath)"

tools: tool-golangci-lint tool-govulncheck tool-gremlins tool-gopls tool-gitleaks ## Install golangci-lint, govulncheck, gremlins, gopls and gitleaks in the pinned versions (built with the go.mod Go)

tool-golangci-lint:
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
tool-govulncheck:
	$(GO) install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
tool-gremlins:
	$(GO) install github.com/go-gremlins/gremlins/cmd/gremlins@$(GREMLINS_VERSION)
tool-gopls:
	$(GO) install golang.org/x/tools/gopls@$(GOPLS_VERSION)
tool-gitleaks:
	$(GO) install github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)
