# Verana test harness
ARCH ?= $(shell go env GOARCH)
REPORT ?= journey_results/report

.PHONY: build build-linux list all local check

build: ## harness binary for this machine
	go build -o bin/harness ./cmd

build-linux: ## harness binary for a linux container of ARCH
	CGO_ENABLED=0 GOOS=linux GOARCH=$(ARCH) go build -o bin/harness-linux-$(ARCH) ./cmd

list: build ## list the journeys
	./bin/harness list

all: build ## every journey against the chain of the environment (NETWORK, NODE_RPC, ...)
	./bin/harness all --json $(REPORT)/report.json --markdown $(REPORT)/summary.md --logs $(REPORT)/logs

local: ## every journey on a fresh local Docker chain (VERANA_IMAGE, NODE_REPO)
	scripts/local-chain.sh test

check: ## build, vet, gofmt, unit tests and shellcheck
	go build ./...
	go vet ./...
	test -z "$$(gofmt -l .)"
	go test ./cmd/ ./lib/
	shellcheck scripts/local-chain.sh scripts/setup_accounts.sh scripts/run_all.sh
