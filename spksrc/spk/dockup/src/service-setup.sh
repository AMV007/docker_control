SERVICE_COMMAND="${SYNOPKG_PKGDEST}/bin/dockup --port ${SERVICE_PORT} --data ${SYNOPKG_PKGVAR}/dockup.db --log ${SYNOPKG_PKGVAR}/dockup.log"
SVC_BACKGROUND=yes
SVC_WRITE_PID=yes
SVC_WAIT_TIMEOUT=30

service_prestart()
{
    case "${DOCKER_HOST:-}" in
        unix://*) socket="${DOCKER_HOST#unix://}" ;;
        tcp://*|http://*|https://*) return 0 ;;
        "") socket="/var/run/docker.sock" ;;
        *) return 0 ;;
    esac
    if [ ! -S "${socket}" ]; then
        echo "Docker socket is unavailable: ${socket}; Docker calls will fail until it appears"
    elif [ ! -r "${socket}" ] || [ ! -w "${socket}" ]; then
        echo "Docker socket is not readable/writable by the service user: ${socket}"
    fi
    return 0
}
