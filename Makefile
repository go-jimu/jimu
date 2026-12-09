GOLANGCI_LINT_VERSION ?= v2.15.0

.PHONY: test
test:
	go test -race ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: lint
lint:
	golangci-lint run ./...

# e2e generates a service with jimu new, adds contexts with jimu add, and runs
# the service's make verify and make integration; it needs the network, buf
# and Docker, so verify leaves it out.
.PHONY: e2e
e2e:
	JIMU_E2E=1 go test -count=1 -timeout 30m -run 'TestNewServicePassesItsOwnGates|TestAddedContextsPassTheServiceGates' ./internal/cli/

# verify is the definition of done for a change.
.PHONY: verify
verify: test vet lint

.PHONY: tools
tools:
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
