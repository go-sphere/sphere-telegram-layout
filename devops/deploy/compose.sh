# Shared by compose-binary and compose-image, which source it after common.sh.
# The login user of the server must be allowed to run docker.

# Remote function: set a variable in .env and keep the other lines.
readonly SET_ENV='set_env() {
    touch .env
    (umask 077; { grep -v "^$1=" .env || true; echo "$1=$2"; } > .env.tmp)
    cat .env.tmp > .env
    rm .env.tmp
}'

# Remote commands: show the state and fail if the application does not stay up.
# A container in a restart loop is running now and then, so count the restarts.
readonly CHECK_APP='
    sleep 2
    docker compose ps --all
    docker compose logs --tail 20
    test "$(docker inspect -f "{{.State.Running}} {{.RestartCount}}" "$(docker compose ps --all --quiet app)")" = "true 0"
'

install_service() {
    log_info "Installing ${COMPOSE_FILE} on ${REMOTE_HOST}..."
    scp "${COMPOSE_FILE}" "${REMOTE_HOST}:/tmp/${PROJECT_NAME}-docker-compose.yaml"
    run_remote "
        docker compose version
        mkdir -p \"${REMOTE_DIR}\"
        mv '/tmp/${PROJECT_NAME}-docker-compose.yaml' \"${REMOTE_DIR}/docker-compose.yaml\"
        cd \"${REMOTE_DIR}\"
        ${SET_ENV}
        set_env APP_UID \"\$(id -u)\"
        set_env APP_GID \"\$(id -g)\"
    "
}

service_command() {
    local action="$1"
    case "$1" in
        start) action="up -d" ;;
        status) action="ps --all" ;;
    esac
    echo "cd \"${REMOTE_DIR}\" && docker compose ${action}"
}
