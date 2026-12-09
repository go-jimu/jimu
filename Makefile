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

# e2e generates a service with jimu new for every capability combination and
# runs its make verify and make integration (and make vulncheck with every
# capability), and adds contexts with jimu add to one service before its make
# verify and make integration; it needs the network, buf and Docker, so
# verify leaves it out. The combinations run four at a time.
.PHONY: e2e
e2e:
	JIMU_E2E=1 go test -count=1 -timeout 30m -parallel 4 -run 'TestNewServicePassesItsOwnGates|TestAddedContextsPassTheServiceGates' ./internal/cli/

# verify is the definition of done for a change.
.PHONY: verify
verify: test vet lint

.PHONY: tools
tools: buf
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

# buf runs in the contract/breaking tests; CI installs it before make test.
.PHONY: buf
buf:
	go install github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)
