# Run the application, and build binaries and images.
BUILD_PLATFORMS ?= linux/amd64 linux/arm64

DOCKER_VER      ?= $(BUILD_TAG)_$(BUILD_TIME)
# To push the image, set it to a name with a registry or an account.
DOCKER_IMAGE    ?= $(MODULE_NAME):$(DOCKER_VER)
DOCKER_FILE     ?= cmd/app/Dockerfile
# Architecture of build/docker and build/docker-prebuilt.
DOCKER_ARCH     ?= $(CURRENT_ARCH)

.PHONY: run run/race build build/all build/docker build/docker-prebuilt build/multi-docker

run: ## Run the application
	$(GO_RUN) $(MODULE)/cmd/app

run/race: ## Run the application with the race detector
	$(GO_RUN_RACE) $(MODULE)/cmd/app

build: ## Build binary for current architecture
	$(GO_BUILD) -o ./build/$(CURRENT_OS)_$(CURRENT_ARCH)/ ./...

build/%: 
	$(eval PLATFORM = $(subst /, ,$*))
	$(eval GOOS = $(word 1, $(PLATFORM)))
	$(eval GOARCH = $(word 2, $(PLATFORM)))
	GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO_BUILD) -o ./build/$(subst /,_,$*)/ ./...

build/all: $(addprefix build/,$(BUILD_PLATFORMS)) ## Build for all supported platforms

# ---------- Build Docker ----------
build/docker: ## Build docker image; everything happens in the container
	docker build \
		--platform=linux/$(DOCKER_ARCH) \
		-t $(DOCKER_IMAGE) \
		. \
		-f $(DOCKER_FILE) \
		--provenance=false \
		$(if $(GO_TAGS),--build-arg GO_TAGS=$(GO_TAGS)) \
		--build-arg BUILD_VERSION=$(BUILD_VER)

build/docker-prebuilt: build/linux/$(DOCKER_ARCH) ## Build docker image from a binary cross-compiled on the host
	docker build \
		--platform=linux/$(DOCKER_ARCH) \
		-t $(DOCKER_IMAGE) \
		-f cmd/app/Dockerfile.prebuilt \
		--provenance=false \
		./build

build/multi-docker: ## Build multi-arch docker image and push it to DOCKER_IMAGE
	$(if $(findstring /,$(DOCKER_IMAGE)),,$(error Set DOCKER_IMAGE to where the image is pushed, such as ghcr.io/ACCOUNT/$(MODULE_NAME):$(BUILD_TAG)))
	docker buildx build \
		--platform=linux/amd64,linux/arm64 \
		-t $(DOCKER_IMAGE) \
		. \
		-f $(DOCKER_FILE) \
		--push \
		--provenance=false \
		$(if $(GO_TAGS),--build-arg GO_TAGS=$(GO_TAGS)) \
		--build-arg BUILD_VERSION=$(BUILD_VER)
