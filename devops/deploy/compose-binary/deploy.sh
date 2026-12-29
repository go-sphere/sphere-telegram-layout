#!/bin/bash
# Runs the binary with Docker Compose, mounted into a base image. No image is
# built.

source "$(dirname "${BASH_SOURCE[0]}")/../common.sh"
source ./devops/deploy/compose.sh

readonly COMPOSE_FILE="./devops/deploy/compose-binary/docker-compose.yaml"

deploy_app() {
    build_app
    upload_binary
    log_info "Recreating the container..."
    # Compose does not see that the link "app" has a new target.
    run_remote "
        cd \"${REMOTE_DIR}\"
        docker compose up -d --force-recreate
        ${CHECK_APP}
    "
}

main "$@"
