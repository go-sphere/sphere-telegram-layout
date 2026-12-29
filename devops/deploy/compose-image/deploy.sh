#!/bin/bash
# Builds an image on this machine, sends it to the server over SSH, without a
# registry, and runs it with Docker Compose.

source "$(dirname "${BASH_SOURCE[0]}")/../common.sh"
source ./devops/deploy/compose.sh

readonly COMPOSE_FILE="./devops/deploy/compose-image/docker-compose.yaml"

build_app() {
    build_assets
    image="${PROJECT_NAME}:$(new_version)"
    log_info "Building image ${image} for linux/${REMOTE_ARCH}..."
    make build/docker-prebuilt DOCKER_ARCH="${REMOTE_ARCH}" DOCKER_IMAGE="${image}"
}

deploy_app() {
    local image
    build_app
    log_info "Uploading ${image} to ${REMOTE_HOST}..."
    docker save "${image}" | gzip | ssh "${REMOTE_HOST}" docker load
    log_info "Starting ${image}..."
    run_remote "
        cd \"${REMOTE_DIR}\"
        ${SET_ENV}
        set_env APP_IMAGE '${image}'
        docker compose up -d
        ${CHECK_APP}
    "
}

main "$@"
