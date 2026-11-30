#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
if [ -e .env ] || [ -L .env ]; then
    echo 'Existing .env found; leaving it intact. Use a fresh acceptance directory.' >&2
    exit 1
fi
command -v openssl >/dev/null || { echo 'openssl is required.' >&2; exit 1; }
if [ ! -f docker-compose.yml ] || [ ! -f release.env ] || [ ! -f config/config.yaml ]; then
    echo 'Extract the matching release artifact into this directory first.' >&2
    exit 1
fi

umask 077
# Generate before opening the output so a failed random source leaves no file.
db_password=$(openssl rand -hex 24)
redis_password=$(openssl rand -hex 24)
jwt_secret=$(openssl rand -hex 32)
system_aes_key=$(openssl rand -hex 16)

# noclobber also rejects a file created by another process after the check.
set -o noclobber
cat > .env <<EOF
FRONTEND_PORT=${FRONTEND_PORT:-8088}
APP_PORT=${APP_PORT:-127.0.0.1:18080}
APP_BACKEND_PORT=8080
DB_DRIVER=postgres
DB_HOST=postgres
DB_PORT=5432
DB_USER=domus
DB_NAME=domus
DB_PASSWORD=${db_password}
REDIS_ADDR=redis:6379
REDIS_PASSWORD=${redis_password}
RETRIEVE_DRIVER=postgres
STORAGE_TYPE=local
LOCAL_STORAGE_BASE_DIR=/data/files
DOCREADER_ADDR=docreader:50051
JWT_SECRET=${jwt_secret}
SYSTEM_AES_KEY=${system_aes_key}
NEO4J_ENABLE=false
DOMUS_SANDBOX_DOCKER_ENABLED=false
LOG_LEVEL=info
LLM_DEBUG_LOG=false
EOF
echo 'Created private .env for a fresh installation. Credentials were not printed.'
echo 'Keep .env unchanged on upgrades. Continue with the image/config validation commands.'
