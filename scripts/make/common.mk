# Variables of all make files. The Makefile includes this file first. To change a
# value for one project, set it in the Makefile above the include lines.
MODULE          := $(shell GOWORK=off go list -m)
MODULE_NAME     ?= $(lastword $(subst /, ,$(MODULE)))

# ---------- Build Config ----------
GIT_TAG         ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BUILD_TAG       ?= $(if $(BUILD_VERSION),$(BUILD_VERSION),$(GIT_TAG))
BUILD_TIME      := $(shell date +"%Y%m%d-%H%M%S")
BUILD_VER       ?= $(BUILD_TAG)@$(BUILD_TIME)

# ---------- Arch Config ----------
CURRENT_OS      := $(shell uname | tr '[:upper:]' '[:lower:]')
CURRENT_ARCH    := $(shell uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')

# ---------- Go Build Config ----------
LD_FLAGS        ?= -X $(MODULE)/internal/config.BuildVersion=$(BUILD_VER)
GO              ?= go
GO_RUN          ?= CGO_ENABLED=0 $(GO) run -ldflags "$(LD_FLAGS)" $(if $(GO_TAGS),-tags="$(GO_TAGS)")
GO_RUN_RACE     ?= CGO_ENABLED=1 $(GO) run -race -ldflags "$(LD_FLAGS)" $(if $(GO_TAGS),-tags="$(GO_TAGS)")
GO_BUILD        ?= CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LD_FLAGS)" $(if $(GO_TAGS),-tags="$(GO_TAGS)")
GO_INSTALL      ?= $(GO) install

# ---------- Tool Versions ----------
# Pinned generator and tool versions, shared with scripts/verify-codegen.sh.
include codegen.versions

# ---------- Go Tools ----------
BUF_CLI         ?= buf
SWAG_CLI        ?= swag
SILK_CLI        ?= silk
SPHERE_CLI      ?= sphere-cli
GOLANGCI_LINT   ?= golangci-lint
INTERNAL_TOOLS  ?= $(GO) run -tags spheretools

.PHONY: help
help: ## Show this help message
	@echo "\n\033[1mSphere build tool.\033[0m Usage: make [target]\n"
	@grep -h "##" $(MAKEFILE_LIST) | grep -v grep | sed -e 's/\(.*\):.*##\(.*\)/\1:\2/' | column -t -s ':' |  sed -e 's/^/  /'

.DEFAULT_GOAL := help
