.DEFAULT_GOAL := help
.PHONY: build build-cx-chain test vet check-cgo check lint vulncheck help

EXE :=
ifeq ($(OS),Windows_NT)
EXE := .exe
endif

# netgo and osusergo keep cgo out of net and os/user, so cx-fiber builds the
# same with CGO_ENABLED=0 and without it.
TAGS := netgo osusergo

GOLANGCI_LINT_VERSION := v2.15.0
GOVULNCHECK_VERSION := v1.10.0

build: ## Build cx-fiber into ./bin
	go build -tags="$(TAGS)" -o ./bin/cx-fiber$(EXE) ./cmd/cx-fiber

build-cx-chain: ## Build cx-chain of the version go.mod pins into ./bin, for cx-chain spec, key and publish
	go build -tags="$(TAGS)" -o ./bin/cx-chain$(EXE) github.com/skycoin/cx-chain

test: ## Run the tests, which start node processes on Linux
	go test -tags="$(TAGS)" -count=1 ./...

vet: ## go vet
	go vet -tags="$(TAGS)" ./...

check-cgo: ## Check that cx-fiber links no package with cgo files
	@cgo=$$(CGO_ENABLED=1 go list -tags="$(TAGS)" -deps -f '{{if .CgoFiles}}{{.ImportPath}}{{end}}' ./cmd/cx-fiber); \
	if test -n "$$cgo"; then echo "cx-fiber links packages with cgo files: $$cgo"; exit 1; fi; echo "no cgo"

check: vet check-cgo test ## vet, the cgo check and the tests

lint: ## golangci-lint with .golangci.yml
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run -c .golangci.yml ./...

vulncheck: ## govulncheck of the module and the Go standard library
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

help:
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "%-12s %s\n", $$1, $$2}'
