GOLANGCI_LINT_VERSION ?= v2.15.0
BUF_VERSION ?= v1.67.0

.PHONY: test
test:
	go test -race ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: lint
lint:
	golangci-lint run ./...

# e2e generates a service with jimu new without capabilities and one with
# every capability and builds, vets and lints them with go tool jimu lint, and
# adds a local-contract and a --contract context to a service with every
# capability before the same checks; it needs the network and buf, so verify
# leaves it out. CI runs it within a minute.
.PHONY: e2e
e2e:
	JIMU_E2E=1 go test -count=1 -timeout 10m -parallel 4 -run 'TestNewServicePassesItsOwnGates|TestAddedContextsPassTheServiceGates' ./internal/cli/

# verify is the definition of done for a change.
.PHONY: verify
verify: test vet lint

.PHONY: tools
tools: buf
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

# buf runs in the contract/breaking tests and jimu add; CI sets it up with
# bufbuild/buf-action at the same version (BUF_VERSION in ci.yml).
.PHONY: buf
buf:
	go install github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)
