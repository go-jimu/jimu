GOLANGCI_LINT_VERSION ?= v2.15.0
BUF_VERSION ?= v1.67.0
# The go-jimu/template commit the skeleton follows; bump it with the change
# that carries the template's infrastructure into the skeleton.
TEMPLATE_REF ?= f25c597ab3d4f4d9aa3581d131114312472478d1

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
# capability before the same checks, and adds each capability to a service
# without any; CI runs these within a minute. It then
# applies every rule mutation to that service and requires that the mutated
# rule alone reports it. It needs the network and buf, so verify leaves it
# out.
.PHONY: e2e
e2e:
	JIMU_E2E=1 go test -count=1 -timeout 10m -parallel 4 -run 'TestNewServicePassesItsOwnGates|TestAddedContextsPassTheServiceGates|TestAddedCapabilitiesPassTheServiceGates|TestMutationsBreakOnlyTheirRule' ./internal/cli/

# follow checks that the skeleton with every capability is the template's
# infrastructure at TEMPLATE_REF; it needs the network, so verify leaves it
# out. TEMPLATE_DIR=<checkout> checks a local template instead.
.PHONY: follow
follow:
ifdef TEMPLATE_DIR
	JIMU_TEMPLATE="$(abspath $(TEMPLATE_DIR))" go test -count=1 -run TestSkeletonFollowsTemplate ./internal/create/
else
	@dir=$$(mktemp -d) && trap 'rm -rf "$$dir"' EXIT && \
		git -C "$$dir" init -q && \
		git -C "$$dir" fetch -q --depth 1 https://github.com/go-jimu/template $(TEMPLATE_REF) && \
		git -C "$$dir" checkout -q FETCH_HEAD && \
		JIMU_TEMPLATE="$$dir" go test -count=1 -run TestSkeletonFollowsTemplate ./internal/create/
endif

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
