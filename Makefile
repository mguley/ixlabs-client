# Convenience targets for building, checking and running ixlabs-client. Each target
# runs commands you can also run by hand; `make help` lists them.
#
# The Labs MCP targets run bin/ixlabs-client, which reads the access token from the
# IXLABS_TOKEN environment variable. Export it in your shell; don't pass it on
# the make command line, where it would be kept in your shell history.

.DEFAULT_GOAL := help

# The versions tool/install-go.sh and tool/install-golangci-lint.sh install,
# read from the scripts. Their directories in .tools come first on PATH, so
# once the scripts have run, every target uses those tools, and so does
# golangci-lint when it runs go, even in the make run that installed them.
# Until then the directories don't exist, and the tools come from the rest
# of PATH.
GO_VERSION := $(shell sed -n 's/^version=//p' tool/install-go.sh)
GOLANGCI_LINT_VERSION := $(shell sed -n 's/^version=//p' tool/install-golangci-lint.sh)
export PATH := $(CURDIR)/.tools/go$(GO_VERSION)/go/bin:$(CURDIR)/.tools/golangci-lint$(GOLANGCI_LINT_VERSION)/bin:$(PATH)

GO ?= go
GOFMT ?= gofmt
GOLANGCI_LINT ?= golangci-lint
FUZZTIME ?= 30s

BIN := bin/ixlabs-client
GO_FILES := $(shell find . -path ./.tools -prune -o -type f -name '*.go' -print)

# quote puts a value in single quotes for the shell, so that spaces and quotes
# in it reach ixlabs-client unchanged.
quote = '$(subst ','\'',$(1))'
# require stops make, with an example, when the variable named $(1) is empty.
require = $(if $($(1)),,$(error $(1) is not set; for example: $(2)))

.PHONY: help build install test fuzz fmt vet fix lint check clean \
	install-go install-golangci-lint \
	list create get delete playgrounds tools call version

help: ## Show this help.
	@awk 'BEGIN { FS = ":.*## " } /^##@ / { printf "\n%s\n", substr($$0, 5) } /^[a-zA-Z0-9_.-]+:.*## / { printf "  %-22s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

##@ Development

build: $(BIN) ## Build bin/ixlabs-client.

$(BIN): $(GO_FILES) go.mod go.sum
	$(GO) build -o $@ .

install: ## Install ixlabs-client with go install.
	$(GO) install .

test: ## Run the tests with the race detector.
	CGO_ENABLED=1 CC=clang $(GO) test -race -count=1 ./...

fuzz: ## Fuzz the event-stream reader for FUZZTIME (default 30s).
	$(GO) test -run='^$$' -fuzz=FuzzReadEventStream -fuzztime=$(FUZZTIME) ./internal/mcp

fmt: ## Format the code.
	$(GO) fmt ./...

vet: ## Run go vet.
	$(GO) vet ./...

fix: ## Apply the go fix modernizers.
	$(GO) fix ./...

lint: ## Run golangci-lint, which reads .golangci.yml.
	$(GOLANGCI_LINT) run ./...

check: ## Check formatting, vet and modernizers, then run the tests.
	@unformatted="$$($(GOFMT) -l $(GO_FILES))" || exit 1; \
	if [ -n "$$unformatted" ]; then \
		printf '%s\n' "$$unformatted"; \
		echo "gofmt: the files above need formatting; run make fmt"; \
		exit 1; \
	fi
	$(GO) vet ./...
	$(GO) fix -diff ./...
	@$(MAKE) --no-print-directory test

clean: ## Remove bin/.
	rm -rf bin

install-go: ## Install the pinned Go into .tools.
	bash tool/install-go.sh

install-golangci-lint: ## Install the pinned golangci-lint into .tools.
	bash tool/install-golangci-lint.sh

##@ Labs MCP (they run bin/ixlabs-client; add FLAGS=-json or FLAGS='-timeout 10m' to any)

list: $(BIN) ## List your plays, running and stopped.
	$(BIN) list $(FLAGS)

create: $(BIN) ## Start a play: make create PLAYGROUND=docker
	@$(call require,PLAYGROUND,make create PLAYGROUND=docker)
	$(BIN) create $(call quote,$(PLAYGROUND)) $(FLAGS)

get: $(BIN) ## Show a play's status, machines and expiry: make get PLAY=<play-id>
	@$(call require,PLAY,make get PLAY=<play-id>)
	$(BIN) get $(call quote,$(PLAY)) $(FLAGS)

delete: $(BIN) ## Destroy a play and all its state, irreversibly: make delete PLAY=<play-id> CONFIRM=true
	@$(call require,PLAY,make delete PLAY=<play-id> CONFIRM=true)
	$(BIN) delete $(call quote,$(PLAY)) $(if $(CONFIRM),$(call quote,$(CONFIRM))) $(FLAGS)

playgrounds: $(BIN) ## Search the playgrounds you can start: make playgrounds [QUERY=k3s]
	$(BIN) playgrounds $(if $(QUERY),$(call quote,$(QUERY))) $(FLAGS)

tools: $(BIN) ## List the Labs MCP tools, or show one: make tools [TOOL=get_play]
	$(BIN) tools $(if $(TOOL),$(call quote,$(TOOL))) $(FLAGS)

call: $(BIN) ## Call any tool: make call TOOL=get_play ARGS='{"playId":"<play-id>"}'
	@$(call require,TOOL,make call TOOL=get_play ARGS='{"playId":"<play-id>"}')
	$(BIN) call $(call quote,$(TOOL)) $(if $(ARGS),-args $(call quote,$(ARGS))) $(FLAGS)

version: $(BIN) ## Print the ixlabs-client version.
	$(BIN) version
