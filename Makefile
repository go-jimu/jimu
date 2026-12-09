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

E2E_TESTS = 'TestNewServicePassesItsOwnGates|TestAddedContextsPassTheServiceGates'

# e2e generates a service with jimu new without capabilities and one with
# every capability and builds, vets and lints them with go tool jimu lint, and
# adds a local-contract and a --contract context to a service with every
# capability before the same checks; it needs the network and buf, so verify
# leaves it out. CI runs it within a minute.
.PHONY: e2e
e2e:
	JIMU_E2E=1 go test -count=1 -timeout 10m -parallel 4 -run $(E2E_TESTS) ./internal/cli/

# e2e-full is e2e over every capability combination plus each service's make
# verify (golangci-lint built once) and make integration (Docker), and make
# vulncheck with every capability; it runs locally only, since the template's CI runs these gates
# on the service jimu new generates with every capability.
.PHONY: e2e-full
e2e-full:
	JIMU_E2E=full go test -count=1 -timeout 40m -parallel 4 -run $(E2E_TESTS) ./internal/cli/

# budget counts the modules jimu adds to a service's go.mod (the template
# checkout named by JIMU_BUDGET_SERVICE, else a service jimu new generates
# with every capability) and fails over budget, or when jimu or a dependency
# needs a newer Go than services support; it needs the network.
.PHONY: budget
budget:
	JIMU_BUDGET=1 go test -count=1 -run TestDependencyBudget ./internal/cli/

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
