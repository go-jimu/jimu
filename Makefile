GOLANGCI_LINT_VERSION ?= v2.15.0
BUF_VERSION ?= v1.67.0
# The go-jimu/template commits the skeleton follows: TEMPLATE_REF on master,
# the MySQL variant, and TEMPLATE_REF_POSTGRESQL on the postgresql branch, the
# PostgreSQL variant. Bump them with the change that carries the template's
# infrastructure into the skeleton.
TEMPLATE_REF ?= 706981c24e538a6607f9c43322a0b7e9a119b6f4
TEMPLATE_REF_POSTGRESQL ?= 68d5c975306bb4c8818a2108f65d974eb5de47c0

.PHONY: test
test:
	go test -race ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: lint
lint:
	golangci-lint run ./...

# e2e generates, on each database, a service with jimu new without
# capabilities and one with every capability and builds, vets and lints them
# with go tool jimu lint, and adds a local-contract and a --contract context to
# a service with every capability before the same checks, and adds each
# capability to a service without any; CI runs these within a minute. It then
# applies every rule mutation to that service and requires that the mutated
# rule alone reports it. It needs the network and buf, so verify leaves it
# out.
.PHONY: e2e
e2e:
	JIMU_E2E=1 go test -count=1 -timeout 10m -parallel 4 -run 'TestNewServicePassesItsOwnGates|TestAddedContextsPassTheServiceGates|TestAddedCapabilitiesPassTheServiceGates|TestMutationsBreakOnlyTheirRule' ./internal/cli/

# follow checks that the skeleton with every capability is the template's
# infrastructure, once per database: on MySQL against TEMPLATE_REF and on
# PostgreSQL against TEMPLATE_REF_POSTGRESQL. It needs the network, so verify
# leaves it out. TEMPLATE_DIR="<checkout> ..." checks local checkouts instead,
# each on the database its go.mod and migrations/ name, so a checkout of one
# branch checks that branch's database alone.
.PHONY: follow
follow:
ifdef TEMPLATE_DIR
	JIMU_TEMPLATE="$(subst $(eval) ,:,$(strip $(abspath $(TEMPLATE_DIR))))" go test -count=1 -run TestSkeletonFollowsTemplate ./internal/create/
else
	@dir=$$(mktemp -d) && trap 'rm -rf "$$dir"' EXIT && \
		for variant in mysql:$(TEMPLATE_REF) postgresql:$(TEMPLATE_REF_POSTGRESQL); do \
			git init -q "$$dir/$${variant%%:*}" && \
			git -C "$$dir/$${variant%%:*}" fetch -q --depth 1 https://github.com/go-jimu/template "$${variant#*:}" && \
			git -C "$$dir/$${variant%%:*}" checkout -q FETCH_HEAD || exit 1; \
		done && \
		JIMU_TEMPLATE="$$dir/mysql:$$dir/postgresql" go test -count=1 -run TestSkeletonFollowsTemplate ./internal/create/
endif

# census runs the released jimu BASE and the working tree over each service
# checkout in SERVICES and prints, per service, the findings that appeared and
# went and its exemptions. It runs before a release; it needs the network for
# BASE, so verify leaves it out.
.PHONY: census
census:
	@go run ./internal/census -base "$(BASE)" $(abspath $(SERVICES))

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
