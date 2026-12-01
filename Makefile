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

# Tool versions (Renovate updates them via the "# renovate:" comments).
# renovate: datasource=github-releases depName=golangci/golangci-lint
GOLANGCI_LINT_VERSION ?= v2.15.0
# renovate: datasource=go depName=golang.org/x/vuln
GOVULNCHECK_VERSION ?= v1.10.0
# renovate: datasource=go depName=github.com/go-gremlins/gremlins
GREMLINS_VERSION ?= v0.7.0
# renovate: datasource=go depName=github.com/vladopajic/go-test-coverage/v2
GO_TEST_COVERAGE_VERSION ?= v2.23.0
# renovate: datasource=go depName=golang.org/x/tools
X_TOOLS_VERSION ?= v0.53.0
# renovate: datasource=go depName=golang.org/x/tools/gopls
GOPLS_VERSION ?= v0.24.0

# -race needs cgo; run `make test RACE=` where no C toolchain is available.
RACE ?= -race
TESTFLAGS ?=
# Extra flags, e.g. COVERFLAGS=--threshold-total=80 or GREMLINSFLAGS=--threshold-efficacy=50.
COVERFLAGS ?=
GREMLINSFLAGS ?=
COVERPROFILE ?= coverage.out
FUZZTIME ?= 10s

.PHONY: help check quick fmt fmt-check lint vet test cover mutation vuln tidy-check fix-check \
	deadcode cross fuzz policy-check test-hooks sonar hooks tools clean

help: ## List the targets
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  %-11s %s\n", $$1, $$2}'

check: fmt-check lint vet test cover tidy-check fix-check deadcode cross policy-check test-hooks vuln ## Everything except mutation testing (definition of done)

quick: ## Fast gate: build, vet, lint, tests without race/coverage (used by the Claude Code Stop hook)
	$(GO) build ./...
	$(GO) vet ./...
	$(GOLANGCI_LINT) run --allow-parallel-runners ./...
	$(GO) test -count=1 ./...

fmt: ## Format all Go files (gofumpt, goimports)
	$(GOLANGCI_LINT) fmt

fmt-check: ## Fail if formatting would change a file
	$(GOLANGCI_LINT) fmt --diff

lint: ## golangci-lint for the host and for GOOS=windows
	$(GOLANGCI_LINT) run --allow-parallel-runners ./...
	GOOS=windows $(GOLANGCI_LINT) run --allow-parallel-runners ./...

vet: ## go vet
	$(GO) vet ./...

test: ## Tests with race detector, shuffled order and coverage profile
	$(GO) test $(RACE) -shuffle=on -coverprofile=$(COVERPROFILE) -covermode=atomic $(TESTFLAGS) ./...

cover: ## Coverage gate on the profile from `make test` (thresholds in .testcoverage.yml)
	@test -f $(COVERPROFILE) || { echo "$(COVERPROFILE) missing, run 'make test' first" >&2; exit 1; }
	$(GO) run github.com/vladopajic/go-test-coverage/v2@$(GO_TEST_COVERAGE_VERSION) --config=.testcoverage.yml $(COVERFLAGS)

mutation: ## Mutation testing gate (thresholds in .gremlins.yaml; slow)
	$(GREMLINS) unleash --config=.gremlins.yaml $(GREMLINSFLAGS)

vuln: ## Known vulnerabilities (govulncheck)
	$(GOVULNCHECK) ./...

tidy-check: ## Fail if go.mod/go.sum are not tidy
	$(GO) mod tidy -diff

fix-check: ## Fail if `go fix` would modernize something
	$(GO) fix -diff ./...
	GOOS=windows $(GO) fix -diff ./...

deadcode: ## Fail on unreachable functions (tests count as callers)
	@bin=$$(mktemp -d); trap 'rm -rf "$$bin"' EXIT; \
	GOBIN="$$bin" $(GO) install golang.org/x/tools/cmd/deadcode@$(X_TOOLS_VERSION); \
	for goos in $$($(GO) env GOOS) windows; do \
		echo "GOOS=$$goos deadcode -test ./..."; \
		out=$$(GOOS=$$goos "$$bin/deadcode" -test ./...); \
		if [ -n "$$out" ]; then echo "$$out" >&2; exit 1; fi; \
	done

cross: ## Build for windows and darwin, compile the tests for windows
	GOOS=windows $(GO) build -o /dev/null ./...
	GOOS=darwin $(GO) build -o /dev/null ./...
	@out=$$(mktemp -d); trap 'rm -rf "$$out"' EXIT; \
		echo "GOOS=windows $(GO) test -c ./..."; \
		GOOS=windows $(GO) test -c -o "$$out/" ./...

fuzz: ## Run every fuzz target for FUZZTIME (default 10s) as a smoke test
	@grep -rlE '^func Fuzz[A-Za-z0-9_]*\(' --include='*_test.go' . | sort | while read -r file; do \
		for fn in $$(sed -nE 's/^func (Fuzz[A-Za-z0-9_]*)\(.*/\1/p' "$$file"); do \
			echo "go test -run='^$$' -fuzz='^$$fn\$$' -fuzztime=$(FUZZTIME) ./$$(dirname "$$file")"; \
			$(GO) test -run='^$$' -fuzz="^$$fn\$$" -fuzztime=$(FUZZTIME) "./$$(dirname "$$file")"; \
		done; \
	done

policy-check: ## Repository rules: no personal paths, required CI jobs present
	scripts/check-personal-paths.sh
	scripts/check-workflow-contract.sh

test-hooks: ## Pipe tests for the Claude Code hooks in .claude/hooks
	scripts/test-hooks.sh

sonar: ## SonarQube Cloud findings for the current branch (BRANCH=main, PR=<number>); needs CI to have run
	scripts/sonar-status.sh

hooks: ## Use the repository's git hooks (.githooks)
	git config core.hooksPath .githooks
	@echo "git hooks enabled: $$(git config core.hooksPath)"

tools: ## Install golangci-lint, govulncheck, gremlins and gopls in the pinned versions (built with the go.mod Go)
	GOTOOLCHAIN=$$($(GO) env GOVERSION) $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	GOTOOLCHAIN=$$($(GO) env GOVERSION) $(GO) install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	GOTOOLCHAIN=$$($(GO) env GOVERSION) $(GO) install github.com/go-gremlins/gremlins/cmd/gremlins@$(GREMLINS_VERSION)
	GOTOOLCHAIN=$$($(GO) env GOVERSION) $(GO) install golang.org/x/tools/gopls@$(GOPLS_VERSION)

clean: ## Remove generated reports and binaries
	rm -rf $(COVERPROFILE) report.xml bin/ dist/
