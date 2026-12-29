# Dependencies, checks and tools.
DIRECT_DEPS_TEMPLATE := {{if and (not .Main) (not .Indirect) (not .Replace)}}{{.Path}}{{end}}

# Resolve go-sphere modules straight from GitHub, bypassing the module proxy
# and its cached "@latest", which lags behind freshly pushed tags.
DIRECT_ORIGIN := GOPRIVATE=github.com/go-sphere/*

.PHONY: deps-update tidy fmt test lint check install init

deps-update: ## Update direct Go dependencies
	@deps="$$(GOWORK=off $(DIRECT_ORIGIN) $(GO) list -m -f '$(DIRECT_DEPS_TEMPLATE)' all)"; \
	if [ -n "$$deps" ]; then GOWORK=off $(DIRECT_ORIGIN) $(GO) get -u $$deps; fi
	GOWORK=off $(DIRECT_ORIGIN) $(GO) mod tidy

tidy: ## Tidy Go module dependencies
	GOWORK=off $(GO) mod tidy

fmt: ## Format source files
	$(GO) fmt ./...
	$(BUF_CLI) format -w
	$(GOLANGCI_LINT) fmt --no-config --enable gofmt --enable goimports

test: ## Run tests
	$(GO) test ./...

lint: ## Run non-mutating linters
	$(GOLANGCI_LINT) fmt --no-config --enable gofmt --enable goimports --diff
	$(GO) vet ./...
	$(GOLANGCI_LINT) run --no-config
	$(BUF_CLI) lint

check: ## Run dependency, lint, and test checks
	GOWORK=off $(GO) mod tidy -diff
	$(MAKE) lint
	$(MAKE) test

install: ## Install pinned development tools (versions in codegen.versions)
	$(GO_INSTALL) github.com/wireinject/silk/cmd/silk@$(SILK_VERSION)
	$(GO_INSTALL) github.com/swaggo/swag/cmd/swag@$(SWAG_VERSION)
	$(GO_INSTALL) github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)
	$(GO_INSTALL) github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	$(GO_INSTALL) google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)
	$(GO_INSTALL) github.com/go-sphere/sphere-cli@$(SPHERE_CLI_VERSION)
	$(GO_INSTALL) github.com/go-sphere/protoc-gen-route@$(PROTOC_GEN_ROUTE_VERSION)
	$(GO_INSTALL) github.com/go-sphere/protoc-gen-sphere@$(PROTOC_GEN_SPHERE_VERSION)
	$(GO_INSTALL) github.com/go-sphere/protoc-gen-sphere-errors@$(PROTOC_GEN_SPHERE_ERRORS_VERSION)
	$(GO_INSTALL) github.com/go-sphere/protoc-gen-sphere-binding@$(PROTOC_GEN_SPHERE_BINDING_VERSION)

# The baseline is recorded last: generated code embeds the module path, which
# differs in a project scaffolded from this layout.
init: ## Init all dependencies
	$(GO) mod download
	$(MAKE) install
	$(MAKE) gen/all
	$(MAKE) gen/conf
	$(MAKE) codegen-baseline
