# ---------- Makefile for Sphere Project ----------
# The targets in scripts/make are the same in every Sphere layout. Targets and
# settings of this project belong here; set a variable above the include lines to
# replace its default.
GO_TAGS         ?= #embed_dash

include scripts/make/common.mk
include scripts/make/build.mk
include scripts/make/codegen.mk
include scripts/make/dev.mk
include scripts/make/dashboard.mk
include scripts/make/deploy.mk

.PHONY: clean gen/db gen/proto gen/docs gen/all

# ---------- Generate Tools ----------
clean: ## Clean gen code and build files
	rm -rf ./api/*
	rm -rf ./build/*
	rm -rf ./swagger/*
	rm -rf ./internal/pkg/database/ent/*
	rm -rf ./internal/pkg/render/entbind/*
	rm -rf ./internal/pkg/render/entmap/*

gen/db: ## Generate ent code
	$(INTERNAL_TOOLS) ./cmd/tools/gen/ent

gen/proto: gen/db ## Generate proto files and run protoc plugins
	$(BUF_CLI) generate
	$(BUF_CLI) generate --template buf.binding.yaml
	$(INTERNAL_TOOLS) ./cmd/tools/gen/entmap
	$(INTERNAL_TOOLS) ./cmd/tools/gen/entcrud

gen/docs: gen/proto ## Generate swagger docs
	$(SWAG_CLI) init \
		--output ./swagger/dash \
		--tags dash.v1,shared.v1 \
		--instanceName Dash \
		-g docs/docs.dash.go \
		--parseDependency

gen/all: clean gen/docs gen/wire fmt ## Generate all code (ent, docs, silk)
	$(MAKE) tidy
