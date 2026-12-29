# Shared by the deploy scripts, which source it. Each of them defines
# install_service, deploy_app and service_command, and ends with a call of main.
#
# The application runs on the server as the user that logs in over SSH, in
# ~/PROJECT_NAME. That directory also holds config.json and var.

set -euo pipefail

# Paths in the scripts start at the root of the project.
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

readonly REMOTE_HOST="${REMOTE_HOST:-orb}"
readonly REMOTE_ARCH="${REMOTE_ARCH:-arm64}"
readonly PROJECT_NAME="${PROJECT_NAME:-sphere}"
# $HOME is expanded on the remote host.
readonly REMOTE_DIR="\$HOME/${PROJECT_NAME}"
readonly LOCAL_BINARY="./build/linux_${REMOTE_ARCH}/app"

log_info() {
    printf '\033[0;36m%s\033[0m\n' "$1"
}

log_error() {
    printf '\033[0;31mError: %s\033[0m\n' "$1" >&2
    exit 1
}

# Run shell commands on the remote host.
run_remote() {
    ssh -t "${REMOTE_HOST}" "set -eu; $1"
}

# Name a build after the commit and the current time.
new_version() {
    echo "$(git rev-parse --short HEAD)-$(date +%Y%m%d%H%M%S)"
}

build_assets() {
    log_info "Building assets..."
    make build/assets

    # make build/assets skips the dashboard when its repository is not there.
    if [[ -f ./assets/dash/dashboard/dist/index.html ]]; then
        export GO_TAGS="${GO_TAGS:-embed_dash}"
    fi
}

# compose-image replaces this function.
build_app() {
    build_assets
    log_info "Building binary for linux/${REMOTE_ARCH}..."
    make "build/linux/${REMOTE_ARCH}"
}

# Install the binary under a new name and point the link "app" at it. The link
# is relative, so that it resolves in a container too.
upload_binary() {
    local name
    name="app-$(new_version)-${REMOTE_ARCH}"
    log_info "Uploading ${name} to ${REMOTE_HOST}..."
    scp "${LOCAL_BINARY}" "${REMOTE_HOST}:/tmp/${name}"
    run_remote "
        install -m 0755 '/tmp/${name}' \"${REMOTE_DIR}/${name}\"
        rm -f '/tmp/${name}'
        ln -sfn '${name}' \"${REMOTE_DIR}/app\"
    "
}

usage() {
    cat <<EOF
Usage: $0 {build|install|deploy|start|stop|restart|status}
  build    Build for the server, without deploying.
  install  Prepare the server. Needed once, and after a change of the service file.
  deploy   Build, upload and start a new version.
  start, stop, restart, status
           Control the service on the server.
Environment:
  REMOTE_HOST   SSH host (now ${REMOTE_HOST})
  REMOTE_ARCH   amd64 or arm64 (now ${REMOTE_ARCH})
  PROJECT_NAME  name of the service and its directory (now ${PROJECT_NAME})
EOF
}

main() {
    case "${1:-}" in
        build) build_app ;;
        install) install_service ;;
        deploy) deploy_app ;;
        stop | status) run_remote "$(service_command "$1")" ;;
        start | restart)
            run_remote "$(service_command "$1")"
            run_remote "$(service_command status)"
            ;;
        *)
            usage
            exit 1
            ;;
    esac
}
