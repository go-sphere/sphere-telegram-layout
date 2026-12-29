#!/bin/bash
# Runs the binary as a systemd user service.
#
# "install" uses sudo once per user, to enable lingering: without it the service
# stops at logout and does not start at boot.

source "$(dirname "${BASH_SOURCE[0]}")/../common.sh"

readonly SERVICE_NAME="${PROJECT_NAME}.service"

install_service() {
    log_info "Installing ${SERVICE_NAME} on ${REMOTE_HOST}..."
    scp "./devops/deploy/systemd/${SERVICE_NAME}" "${REMOTE_HOST}:/tmp/${SERVICE_NAME}"
    run_remote "
        mkdir -p \"\$HOME/.config/systemd/user\" \"${REMOTE_DIR}\"
        mv '/tmp/${SERVICE_NAME}' \"\$HOME/.config/systemd/user/\"

        user=\$(id -un)
        if [ \"\$(loginctl show-user \"\$user\" -p Linger --value)\" != yes ]; then
            sudo loginctl enable-linger \"\$user\"
        fi

        systemctl --user daemon-reload
        systemctl --user enable '${SERVICE_NAME}'
    "
}

deploy_app() {
    build_app
    upload_binary
    log_info "Restarting ${SERVICE_NAME}..."
    run_remote "
        systemctl --user restart '${SERVICE_NAME}'
        systemctl --user --no-pager status '${SERVICE_NAME}'
    "
}

service_command() {
    echo "systemctl --user --no-pager $1 '${SERVICE_NAME}'"
}

main "$@"
