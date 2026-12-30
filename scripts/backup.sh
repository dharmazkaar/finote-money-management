#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

BACKUP_DIR="${BACKUP_DIR:-${PROJECT_DIR}/backups}"
DB_PATH="${DB_PATH:-${PROJECT_DIR}/data/finote.db}"
CONTAINER_DB_PATH="${CONTAINER_DB_PATH:-/app/data/finote.db}"
SERVICE_NAME="${SERVICE_NAME:-finote}"
RETENTION_DAYS="${RETENTION_DAYS:-14}"

TIMESTAMP="$(date +%Y%m%d_%H%M%S)"
BACKUP_FILE="${BACKUP_DIR}/finote_${TIMESTAMP}.db.gz"
TMP_HOST_DB=""

cleanup() {
    if [[ -n "${TMP_HOST_DB}" && -f "${TMP_HOST_DB}" ]]; then
        rm -f "${TMP_HOST_DB}"
    fi
}
trap cleanup EXIT

mkdir -p "${BACKUP_DIR}"

is_container_running() {
    command -v docker >/dev/null 2>&1 && \
    docker compose -f "${PROJECT_DIR}/compose.yaml" ps --status running --services 2>/dev/null | grep -qx "${SERVICE_NAME}"
}

if is_container_running; then
    echo "Melakukan online backup SQLite dari container '${SERVICE_NAME}'..."
    CONTAINER_TMP="/tmp/finote_backup_${TIMESTAMP}.db"
    docker compose -f "${PROJECT_DIR}/compose.yaml" exec -T "${SERVICE_NAME}" \
        sh -c "sqlite3 '${CONTAINER_DB_PATH}' \".timeout 5000\" \".backup '${CONTAINER_TMP}'\" && cat '${CONTAINER_TMP}' && rm -f '${CONTAINER_TMP}'" \
        | gzip -c > "${BACKUP_FILE}"
elif command -v sqlite3 >/dev/null 2>&1; then
    if [[ ! -f "${DB_PATH}" ]]; then
        echo "Error: File database tidak ditemukan di ${DB_PATH}" >&2
        exit 1
    fi
    echo "Melakukan online backup SQLite lokal dari '${DB_PATH}'..."
    TMP_HOST_DB="$(mktemp "${BACKUP_DIR}/.finote_tmp_${TIMESTAMP}.XXXXXX.db")"
    sqlite3 "${DB_PATH}" ".timeout 5000" ".backup '${TMP_HOST_DB}'"
    gzip -c "${TMP_HOST_DB}" > "${BACKUP_FILE}"
else
    echo "Error: Container '${SERVICE_NAME}' tidak berjalan dan 'sqlite3' tidak ditemukan di host." >&2
    exit 1
fi

if [[ ! -s "${BACKUP_FILE}" ]]; then
    echo "Error: File backup kosong atau gagal dibuat: ${BACKUP_FILE}" >&2
    rm -f "${BACKUP_FILE}"
    exit 1
fi

if ! gzip -t "${BACKUP_FILE}"; then
    echo "Error: File backup corrupt (gagal verifikasi gzip): ${BACKUP_FILE}" >&2
    rm -f "${BACKUP_FILE}"
    exit 1
fi

# Hapus backup yang lebih lama dari RETENTION_DAYS hari
find "${BACKUP_DIR}" -maxdepth 1 -type f -name 'finote_*.db.gz' -mtime +"${RETENTION_DAYS}" -delete

BACKUP_SIZE="$(du -h "${BACKUP_FILE}" | cut -f1)"
echo "Backup berhasil: ${BACKUP_FILE} (${BACKUP_SIZE})"
