# Build the dashboard and copy it to where the binary embeds it.
DASH_DIR        ?= ../sphere-admin
DASH_BUILD      ?= $(DASH_DIR)/apps/dash/dist
DASH_DIST       ?= assets/dash/dashboard/dist

.PHONY: build/assets

build/assets: ## Build assets
ifneq ($(wildcard $(DASH_DIR)),)
	mkdir -p $(DASH_DIST)
	cd $(DASH_DIR) && pnpm build
	rm -rf $(DASH_DIST)/*
	cp -r $(DASH_BUILD)/* $(DASH_DIST)
else
	@echo "Skipping dash build - DASH_DIR does not exist"
endif
