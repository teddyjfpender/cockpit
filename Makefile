# make help lists everything here.
.DEFAULT_GOAL := help
GOLANGCI := $(shell command -v golangci-lint 2>/dev/null || echo $(shell go env GOPATH)/bin/golangci-lint)

.PHONY: help run build install test race fuzz bench lint fmt check hooks shots film atlas

help: ## List the commands
	@awk -F ':.*## ' '/^[a-z]+:.*## / {printf "  %-9s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

run: ## Start the cockpit
	go run ./cmd/cockpit

build: ## Build bin/cockpit
	go build -trimpath -o bin/cockpit ./cmd/cockpit

install: ## Install cockpit into GOPATH/bin
	go install -trimpath ./cmd/cockpit

test: ## Run every test, also in a real pseudo-terminal
	go test ./cmd/... ./internal/... ./tools/... ./test/arch
	@# Go can't see that this one depends on the whole program, so it may not use the cache.
	go test -count=1 ./test/e2e

race: ## Run the tests with the race detector
	go test -race ./internal/... ./test/arch

fuzz: ## Fuzz the parsers for half a minute each
	go test ./internal/domain/diff -run '^$$' -fuzz FuzzParse -fuzztime 30s
	go test ./internal/engine/canvas -run '^$$' -fuzz FuzzTruncAndWrap -fuzztime 30s

bench: ## Time one frame of every screen
	go test ./internal/app -run '^$$' -bench Frame

lint: ## Run the linters
	$(GOLANGCI) run ./...

fmt: ## Format the code
	$(GOLANGCI) fmt ./...

check: ## Everything CI runs
	$(MAKE) -j2 lint race
	$(MAKE) test
	go mod tidy -diff

hooks: ## Use the git hooks in .githooks
	git config core.hooksPath .githooks

shots: ## Draw the pictures in docs/images again
	./tools/shots.sh

atlas: ## Build the map data again from docs of the stack
	go run ./tools/atlas
