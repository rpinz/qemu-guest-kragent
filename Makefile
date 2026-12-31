SHELL := /usr/bin/env bash

# Pinned tool versions. CI runs these same targets, so local runs match CI.
GOLANGCI_LINT_VERSION ?= v2.16.0
GOVULNCHECK_VERSION   ?= v1.11.0
ACTIONLINT_VERSION    ?= v1.7.12
GORELEASER_VERSION    ?= v2.20.7
GOK_VERSION           ?= v0.0.0-20261219091646-56a452ada30f

COVERAGE_MIN ?= 90
LINT_GOARCHES ?= amd64 arm64 arm 386

TOOLS_DIR ?= .tools
# Installed for the host: `make lint` sets GOARCH for the code under lint, which
# would cross-compile `go run` tools as well.
GOLANGCI_LINT = $(TOOLS_DIR)/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint

.PHONY: help test race coverage-check test-386 lint tidy-check vulncheck actionlint shellcheck e2e install-gok snapshot ci

help: ## List targets
	@grep -hE '^[a-z0-9-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

test: ## Run unit tests
	go test -count=1 ./...

race: ## Run unit tests with the race detector and write coverage.out
	go test -race -shuffle=on -count=1 -covermode=atomic -coverprofile=coverage.out ./...

coverage-check: ## Fail if coverage.out total is below COVERAGE_MIN
	@test -f coverage.out || $(MAKE) race
	@total="$$(go tool cover -func=coverage.out | awk '/^total:/ {sub("%","",$$NF); print $$NF}')"; \
	echo "coverage: $${total}% (minimum $(COVERAGE_MIN)%)"; \
	awk -v t="$${total}" -v m="$(COVERAGE_MIN)" 'BEGIN { exit !(t >= m) }'

test-386: ## Run unit tests as linux/386 (32-bit int)
	GOARCH=386 go test -count=1 ./...

$(GOLANGCI_LINT):
	GOOS= GOARCH= GOBIN="$(abspath $(dir $@))" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

lint: $(GOLANGCI_LINT) ## Run golangci-lint for every GOARCH in LINT_GOARCHES
	@set -e; for arch in $(LINT_GOARCHES); do \
		echo "golangci-lint GOARCH=$${arch}"; \
		GOOS=linux GOARCH="$${arch}" "$(GOLANGCI_LINT)" run ./...; \
	done

tidy-check: ## Fail if go.mod/go.sum are not tidy
	go mod tidy -diff

vulncheck: ## Scan for reachable known vulnerabilities, including test code
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) -test ./...

actionlint: ## Lint GitHub Actions workflows (uses shellcheck if installed)
	go run github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)

shellcheck: ## Lint shell scripts
	shellcheck scripts/*.sh

install-gok: ## Install the pinned gok CLI
	go install github.com/gokrazy/tools/cmd/gok@$(GOK_VERSION)

e2e: ## Build a gokrazy image from this checkout, boot it in QEMU, and exercise QGA
	go test -tags e2e -count=1 -v -timeout 15m ./e2e/

snapshot: ## Build release artifacts locally without publishing
	go run github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION) release --snapshot --clean --skip=publish

ci: tidy-check lint race coverage-check test-386 vulncheck actionlint shellcheck ## Run the CI gates (except e2e)
