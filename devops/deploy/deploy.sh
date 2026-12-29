#!/bin/bash

# deploy.sh - A script to build and deploy the Sphere application.
#
# This script provides functions to build the binary, install the systemd user
# service, and deploy new versions of the application to a remote server.
#
# The application runs as the user that logs in over SSH, from that user's home
# directory. sudo is needed only once per user, by "install", to enable lingering:
# without it the service stops at logout and does not start at boot.

# --- Configuration ---
# Exit immediately if a command exits with a non-zero status.
set -euo pipefail

# --- Constants ---
readonly REMOTE_HOST="${REMOTE_HOST:-orb}"
readonly REMOTE_ARCH="${REMOTE_ARCH:-arm64}"
readonly PROJECT_NAME="${PROJECT_NAME:-sphere}"

readonly SERVICE_NAME="${PROJECT_NAME}.service"
# $HOME is expanded on the remote host.
readonly REMOTE_DIR="\$HOME/${PROJECT_NAME}"
readonly REMOTE_UNIT_DIR="\$HOME/.config/systemd/user"
readonly LOCAL_BINARY_PATH="./build/linux_${REMOTE_ARCH}/app"
readonly LOCAL_SERVICE_FILE="./devops/deploy/${SERVICE_NAME}"

# --- Colors ---
readonly COLOR_RESET='\033[0m'
readonly COLOR_RED='\033[0;31m'
readonly COLOR_GREEN='\033[0;32m'
readonly COLOR_YELLOW='\033[0;33m'
readonly COLOR_CYAN='\033[0;36m'

# --- Helper Functions ---

# Print an informational message.
#
# Arguments:
#   $1: The message to print.
log_info() {
    printf "${COLOR_CYAN}%s${COLOR_RESET}\n" "$1"
}

# Print a success message.
#
# Arguments:
#   $1: The message to print.
log_success() {
    printf "${COLOR_GREEN}%s${COLOR_RESET}\n" "$1"
}

# Print an error message and exit.
#
# Arguments:
#   $1: The message to print.
#   $2: The exit code (optional, defaults to 1).
log_error() {
    printf "${COLOR_RED}Error: %s${COLOR_RESET}\n" "$1" >&2
    exit "${2:-1}"
}

# Print a warning message.
#
# Arguments:
#   $1: The message to print.
log_warn() {
    printf "${COLOR_YELLOW}Warning: %s${COLOR_RESET}\n" "$1"
}

# Show usage information.
usage() {
    printf "Usage: %s {build|install|deploy|stop|start|restart}\n" "$0"
    printf "Commands:\n"
    printf "  build    - Build the application binary and assets.\n"
    printf "  install  - Install the systemd user service on the remote host.\n"
    printf "  deploy   - Build and deploy a new version of the application.\n"
    printf "  stop     - Stop the application service on the remote host.\n"
    printf "  start    - Start the application service on the remote host.\n"
    printf "  restart  - Restart the application service on the remote host.\n"
}

# Check for required command-line tools.
check_dependencies() {
    log_info "Checking for required tools..."
    local missing=0
    for cmd in ssh scp git make; do
        if ! command -v "${cmd}" &> /dev/null; then
            log_error "Required command '${cmd}' is not installed."
            # shellcheck disable=SC2317
            missing=1
        fi
    done
    if [[ ${missing} -eq 1 ]]; then
        log_error "Please install the missing dependencies and try again."
    fi
    log_success "All dependencies are present."
}

# Execute a command on the remote host via SSH.
#
# Arguments:
#   $@: The command and its arguments to execute.
run_remote() {
    # shellcheck disable=SC2145
    log_info "Executing on ${REMOTE_HOST}: $@"
    ssh -t "${REMOTE_HOST}" "$@"
}

# --- Core Functions ---

# Build the application binary and assets.
build_app() {
    log_info "Building assets..."
    if ! make build/assets; then
        log_error "Failed to build assets."
    fi

    # make build/assets skips the dashboard when its repository is not there.
    if [[ -f ./assets/dash/dashboard/dist/index.html ]]; then
        export GO_TAGS="${GO_TAGS:-embed_dash}"
    fi

    log_info "Building binary for linux/${REMOTE_ARCH}..."
    if ! make "build/linux/${REMOTE_ARCH}"; then
        log_error "Failed to build binary."
    fi

    if [[ ! -f "${LOCAL_BINARY_PATH}" ]]; then
        log_error "Build succeeded, but binary not found at '${LOCAL_BINARY_PATH}'."
    fi
    log_success "Build completed successfully."
}

# Install the systemd user service on the remote host.
install_service() {
    log_info "Installing systemd user service '${SERVICE_NAME}' on ${REMOTE_HOST}..."

    if [[ ! -f "${LOCAL_SERVICE_FILE}" ]]; then
        log_error "Service file not found at '${LOCAL_SERVICE_FILE}'."
    fi

    local remote_tmp_service_file="/tmp/${SERVICE_NAME}"

    log_info "Uploading service file to ${REMOTE_HOST}:${remote_tmp_service_file}..."
    if ! scp "${LOCAL_SERVICE_FILE}" "${REMOTE_HOST}:${remote_tmp_service_file}"; then
        log_error "Failed to upload service file."
    fi

    log_info "Setting up service on remote host..."
    local install_commands="
        set -euo pipefail;
        echo \"Moving service file to ${REMOTE_UNIT_DIR}...\";
        mkdir -p \"${REMOTE_UNIT_DIR}\";
        mv '${remote_tmp_service_file}' \"${REMOTE_UNIT_DIR}/\";

        echo \"Creating remote directory ${REMOTE_DIR}...\";
        mkdir -p \"${REMOTE_DIR}\";

        remote_user=\$(id -un);
        if [ \"\$(loginctl show-user \"\$remote_user\" -p Linger --value)\" != yes ]; then
            echo \"Enabling lingering for \$remote_user...\";
            sudo loginctl enable-linger \"\$remote_user\";
        fi;

        echo 'Reloading systemd user manager...';
        systemctl --user daemon-reload;

        echo 'Enabling service ${SERVICE_NAME}...';
        systemctl --user enable '${SERVICE_NAME}';
    "
    if ! run_remote "${install_commands}"; then
        log_error "Failed to install service on remote host."
    fi

    log_success "Service '${SERVICE_NAME}' installed and enabled successfully."
}

# Deploy a new version of the application.
deploy_app() {
    log_info "Starting new deployment..."

    # Step 1: Build the application
    build_app

    # Step 2: Generate versioned binary name
    local version
    version=$(git rev-parse --short HEAD)
    # shellcheck disable=SC2155
    local binary_name="app-${version}-$(date +%Y%m%d%H%M%S)-${REMOTE_ARCH}"
    local remote_tmp_binary="/tmp/${binary_name}"

    log_info "Deploying version '${version}' as '${binary_name}' to ${REMOTE_HOST}..."

    # Step 3: Upload the binary
    log_info "Uploading binary to ${REMOTE_HOST}:${remote_tmp_binary}..."
    if ! scp "${LOCAL_BINARY_PATH}" "${REMOTE_HOST}:${remote_tmp_binary}"; then
        log_error "Failed to upload binary."
    fi

    # Step 4: Execute deployment steps on the remote server
    log_info "Performing deployment on remote host..."
    local deploy_commands="
        set -euo pipefail;
        echo \"Installing binary to ${REMOTE_DIR}...\";
        install -m 0755 '${remote_tmp_binary}' \"${REMOTE_DIR}/${binary_name}\";
        rm -f '${remote_tmp_binary}';

        echo 'Stopping service ${SERVICE_NAME}...';
        systemctl --user stop '${SERVICE_NAME}';

        echo 'Updating symbolic link...';
        rm -f \"${REMOTE_DIR}/app\";
        ln -sf \"${REMOTE_DIR}/${binary_name}\" \"${REMOTE_DIR}/app\";

        echo 'Restarting service ${SERVICE_NAME}...';
        systemctl --user restart '${SERVICE_NAME}';

        echo 'Checking service status...';
        systemctl --user --no-pager status '${SERVICE_NAME}';
    "
    if ! run_remote "${deploy_commands}"; then
        log_error "Deployment script failed on remote host."
    fi

    log_success "Deployment completed successfully."
}

# Stop the application service on the remote host.
stop_service() {
    log_info "Stopping service '${SERVICE_NAME}' on ${REMOTE_HOST}..."
    if ! run_remote "systemctl --user stop '${SERVICE_NAME}'"; then
        log_error "Failed to stop the service."
    fi
    log_success "Service stopped."
}

# Start the application service on the remote host.
start_service() {
    log_info "Starting service '${SERVICE_NAME}' on ${REMOTE_HOST}..."
    if ! run_remote "systemctl --user start '${SERVICE_NAME}'"; then
        log_error "Failed to start the service."
    fi
    run_remote "systemctl --user --no-pager status '${SERVICE_NAME}'"
    log_success "Service started."
}

# Restart the application service on the remote host.
restart_service() {
    log_info "Restarting service '${SERVICE_NAME}' on ${REMOTE_HOST}..."
    if ! run_remote "systemctl --user restart '${SERVICE_NAME}'"; then
        log_error "Failed to restart the service."
    fi
    run_remote "systemctl --user --no-pager status '${SERVICE_NAME}'"
    log_success "Service restarted."
}

# --- Main Function ---
main() {
    check_dependencies

    local command
    if [[ $# -eq 0 ]]; then
        usage
        printf "\nPlease enter a command: "
        read -r command
    else
        command="$1"
    fi

    case "${command}" in
        build)
            build_app
            ;;
        install)
            install_service
            ;;
        deploy)
            deploy_app
            ;;
        stop)
            stop_service
            ;;
        start)
            start_service
            ;;
        restart)
            restart_service
            ;;
        *)
            usage
            log_error "Unknown command: ${command}" 1
            ;;
    esac
}

# --- Script Entrypoint ---
# Pass all script arguments to the main function.
main "$@"