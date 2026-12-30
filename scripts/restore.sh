#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

DB_PATH="${DB_PATH:-${PROJECT_DIR}/data/finote.db}"
BACKUP_DIR="${BACKUP_DIR:-${PROJECT_DIR}/backups}"

if [[ $# -lt 1 ]]; then
    echo "Penggunaan: $0 <path-ke-backup.db.gz>" >&2
    exit 1
fi

BACKUP_FILE="$1"

if [[ ! -f "${BACKUP_FILE}" ]]; then
    echo "Error: File backup tidak ditemukan: ${BACKUP_FILE}" >&2
    exit 1
fi

if [[ ! -s "${BACKUP_FILE}" ]]; then
    echo "Error: File backup kosong: ${BACKUP_FILE}" >&2
    exit 1
fi

if ! gzip -t "${BACKUP_FILE}" 2>/dev/null; then
    echo "Error: File backup bukan arsip .gz yang valid atau rusak: ${BACKUP_FILE}" >&2
    exit 1
fi

echo "Target database : ${DB_PATH}"
echo "Sumber backup   : ${BACKUP_FILE}"
echo ""
read -r -p "PERINGATAN: Database saat ini akan ditimpa. Lanjutkan restore? [y/N]: " CONFIRM
case "${CONFIRM}" in
    y|Y|yes|YES)
        ;;
    *)
        echo "Restore dibatalkan."
        exit 0
        ;;
esac

mkdir -p "$(dirname "${DB_PATH}")" "${BACKUP_DIR}"

TIMESTAMP="$(date +%Y%m%d_%H%M%S)"
TMP_RESTORE="$(mktemp "$(dirname "${DB_PATH}")/.restore_${TIMESTAMP}.XXXXXX.db")"

cleanup() {
    if [[ -f "${TMP_RESTORE}" ]]; then
        rm -f "${TMP_RESTORE}"
    fi
}
trap cleanup EXIT

echo "Mengekstrak backup..."
gzip -dc "${BACKUP_FILE}" > "${TMP_RESTORE}"

if [[ ! -s "${TMP_RESTORE}" ]]; then
    echo "Error: Hasil ekstraksi backup kosong." >&2
    exit 1
fi

if command -v sqlite3 >/dev/null 2>&1; then
    INTEGRITY="$(sqlite3 "${TMP_RESTORE}" "PRAGMA integrity_check;" | head -n 1)"
    if [[ "${INTEGRITY}" != "ok" ]]; then
        echo "Error: Pemeriksaan integritas SQLite gagal: ${INTEGRITY}" >&2
        exit 1
    fi
fi

if [[ -f "${DB_PATH}" ]]; then
    PRE_RESTORE_COPY="${BACKUP_DIR}/pre-restore_${TIMESTAMP}.db"
    cp "${DB_PATH}" "${PRE_RESTORE_COPY}"
    echo "Salinan database sebelum restore disimpan ke: ${PRE_RESTORE_COPY}"
fi

# Hapus file WAL/SHM lama agar tidak bentrok dengan database hasil restore
rm -f "${DB_PATH}-wal" "${DB_PATH}-shm"
mv "${TMP_RESTORE}" "${DB_PATH}"

echo ""
echo "Restore selesai ke: ${DB_PATH}"
echo "PENTING: Jika aplikasi sedang berjalan via Docker Compose, restart container sekarang:"
echo "  docker compose restart finote"
