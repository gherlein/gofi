.PHONY: all build test lint deps prereqs snapshot deb release clean coverage examples examples-clean examples-test utilities utilities-clean install mac-ping help

# All examples
EXAMPLES := basic crud errors concurrent websocket list fixedips addfixedip delfixedip switches

# All utilities
UTILITIES := gofi

# Install destination. Defaults to the user's ~/bin so no sudo is needed.
# Override with: make install INSTALL_DIR=/somewhere/else
INSTALL_DIR ?= $(HOME)/bin

# Developer tools are installed with `go install` so they are built by the same
# Go toolchain as this module; golangci-lint refuses to analyze code newer than
# the Go it was built with, which is why distro packages do not work.
GO_TOOLS_DIR := $(or $(shell go env GOBIN),$(shell go env GOPATH)/bin)
GOLANGCI_LINT_PACKAGE := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
# Prefer a golangci-lint already on PATH; otherwise use (and install into) the Go bin dir.
GOLANGCI_LINT := $(or $(shell command -v golangci-lint 2>/dev/null),$(GO_TOOLS_DIR)/golangci-lint)

GOCMD ?= go
# goreleaser is pinned so every release is built the same way.
GORELEASER_VERSION := v2.18.3
# version/VERSION is the single source of truth: embedded in the binary
# (--version) and checked against the release tag.
TOOL_VERSION = $(shell cat version/VERSION)

.DEFAULT_GOAL := help

all: lint test build

# Build the module (compile-checks the whole tree) and the runnable
# utilities into bin/. Nothing is ever written to the repo root.
build: utilities
	go build ./...

test:
	go test -v -race -cover ./...

# Install any missing developer tools. Tools already present are left alone.
deps: $(GOLANGCI_LINT)

$(GO_TOOLS_DIR)/golangci-lint:
	@echo "Installing golangci-lint into $(GO_TOOLS_DIR)..."
	GOBIN=$(GO_TOOLS_DIR) go install $(GOLANGCI_LINT_PACKAGE)

lint: deps
	$(GOLANGCI_LINT) run ./...

clean: examples-clean utilities-clean
	go clean ./...
	rm -rf coverage.out coverage.html dist

coverage:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

# === Release ===

# Installs goreleaser if it is missing. go is a base toolchain that needs a
# system-level choice (go.dev), so it is checked, not installed.
prereqs:
	@command -v $(GOCMD) >/dev/null || { echo "$(GOCMD) is required and not installed"; exit 1; }
	@command -v goreleaser >/dev/null || { \
		echo $(GOCMD) install github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION); \
		$(GOCMD) install github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION) || exit 1; \
		gobin=$$($(GOCMD) env GOBIN); gobin=$${gobin:-$$($(GOCMD) env GOPATH)/bin}; \
		command -v goreleaser >/dev/null || { echo "goreleaser installed to $$gobin, which is not on PATH"; exit 1; }; \
	}

# Everything a release would publish, built into dist/ from the working tree
# (.goreleaser.yaml). A snapshot takes no version from git, so version/VERSION
# is passed in.
snapshot: prereqs
	TOOL_VERSION=$(TOOL_VERSION) goreleaser release --snapshot --clean

deb: snapshot
	ls -l dist/*.deb

# Only from a clean checkout whose HEAD carries the vX.Y.Z tag matching
# version/VERSION, which is what --version reports. The token publishes the
# release and pushes the formula to gherlein/homebrew-tap. It comes from
# GITHUB_TOKEN if set, else from gh auth token, so a logged-in gh is all a
# release needs; HOMEBREW_TAP_TOKEN overrides it for the tap push only. The
# recipe is silent (@) so the token never reaches make's output.
release: prereqs
	@git tag --points-at HEAD | grep -qx "v$(TOOL_VERSION)" || { \
		echo "HEAD must be tagged v$(TOOL_VERSION) (version/VERSION)"; exit 1; \
	}
	@token="$${GITHUB_TOKEN:-$$(gh auth token)}"; \
	test -n "$$token" || { echo 'no GitHub token: run gh auth login, or set GITHUB_TOKEN'; exit 1; }; \
	echo goreleaser release --clean; \
	GITHUB_TOKEN="$$token" HOMEBREW_TAP_TOKEN="$${HOMEBREW_TAP_TOKEN:-$$token}" goreleaser release --clean

# === Examples ===

# Build all examples (always rebuilds)
examples:
	@mkdir -p bin
	@for ex in $(EXAMPLES); do \
		echo "Building $$ex..."; \
		go build -o bin/$$ex ./examples/$$ex; \
	done
	@echo "All examples built in bin/"

# Clean example binaries
examples-clean:
	rm -rf bin/

# Test that all examples compile
examples-test:
	@echo "Testing examples compile..."
	@for ex in $(EXAMPLES); do \
		echo "  Checking $$ex..."; \
		go build -o /dev/null ./examples/$$ex || exit 1; \
	done
	@echo "All examples compile successfully."

# === Utilities ===

# Build all utilities
utilities:
	@mkdir -p bin
	@for util in $(UTILITIES); do \
		echo "Building $$util..."; \
		go build -o bin/$$util ./utilities/$$util; \
	done
	@echo "All utilities built in bin/"

# Clean utility binaries
utilities-clean:
	rm -rf bin/

# Install utilities to $(INSTALL_DIR) (~/bin by default, no sudo needed)
install: utilities
	@mkdir -p $(INSTALL_DIR)
	@for util in $(UTILITIES); do \
		echo "Installing $$util to $(INSTALL_DIR)/$$util"; \
		install -m 755 bin/$$util $(INSTALL_DIR)/$$util; \
	done
	@echo "All utilities installed to $(INSTALL_DIR)."
	@case ":$$PATH:" in *":$(INSTALL_DIR):"*) ;; *) echo "Note: $(INSTALL_DIR) is not on your PATH.";; esac

# === Network probes ===

# ARP-ping a MAC on the local segment. Requires Habets 'arping' (apt install arping);
# only that variant can target a MAC address rather than an IP. Needs root, so it
# invokes sudo. The interface is auto-detected from the default route unless IFACE is set.
# Usage: make mac-ping MAC=aa:bb:cc:dd:ee:ff [IFACE=eth0]
mac-ping:
	@command -v arping >/dev/null 2>&1 || { echo "arping not found (try: sudo apt install arping)"; exit 1; }
	@test -n "$(MAC)" || { echo "Usage: make mac-ping MAC=<mac-address> [IFACE=<interface>]"; exit 1; }
	@iface="$(IFACE)"; \
	if [ -z "$$iface" ]; then iface=$$(ip route show default 2>/dev/null | awk '{print $$5; exit}'); fi; \
	if [ -z "$$iface" ]; then echo "Could not detect a default interface; pass IFACE=<interface>"; exit 1; fi; \
	echo "arping $(MAC) on $$iface..."; \
	sudo arping -c 3 -i "$$iface" "$(MAC)"

# Help target
help:
	@echo "Usage: make [target]"
	@echo ""
	@echo "Main targets:"
	@echo "  all           Run lint, test, and build"
	@echo "  build         Build the module and utilities into bin/"
	@echo "  test          Run all tests"
	@echo "  lint          Run linter (installs golangci-lint if missing)"
	@echo "  deps          Install missing developer tools (golangci-lint)"
	@echo "  clean         Clean all build artifacts"
	@echo "  coverage      Generate coverage report"
	@echo ""
	@echo "Release targets:"
	@echo "  prereqs       Install goreleaser if missing"
	@echo "  snapshot      Build every release artifact into dist/, publish nothing"
	@echo "  deb           Build the .deb packages into dist/ (via snapshot)"
	@echo "  release       Publish vX.Y.Z (HEAD must carry the tag matching version/VERSION)"
	@echo ""
	@echo "Example targets:"
	@echo "  examples        Build all examples to bin/"
	@echo "  examples-clean  Remove example binaries"
	@echo "  examples-test   Verify all examples compile"
	@echo ""
	@echo "Utility targets:"
	@echo "  utilities       Build all utilities to bin/"
	@echo "  utilities-clean Remove utility binaries"
	@echo "  install         Build and install utilities to ~/bin (override INSTALL_DIR)"
	@echo ""
	@echo "Network probes:"
	@echo "  mac-ping        ARP-ping a MAC on the local segment (MAC=<mac> [IFACE=<if>])"
