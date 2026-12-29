#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
old=$(realpath "${1:?old release directory}")
project=${2:?compose project}
backup=$(realpath "${3:?backup directory}")
approval=${4:-}
override=${5:-compose.production.yml}
[[ $EUID == 0 && "$backup" == "$old/backups/"* && "$override" != */* ]] || exit 1
[[ "$approval" == "--restore-database" ]] || { echo "Restores the backup database and loses newer changes. Explicit --restore-database required."; exit 1; }
test -s "$backup/database.dump"
test -f "$backup/images.yml"
cd "$old"
compose() { docker compose -p "$project" -f docker-compose.yml -f "$override" -f "$backup/images.yml" "$@"; }
compose stop controller web
compose exec -T postgres pg_dump -U sdwan -d sdwan -Fc >"$backup/before-rollback.dump"
compose exec -T postgres psql -U sdwan -d postgres -c "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname='sdwan' AND pid<>pg_backend_pid();" >/dev/null
compose exec -T postgres pg_restore -U sdwan --clean --if-exists --create -d postgres <"$backup/database.dump"
compose up -d --no-build --no-deps controller web
echo "Old application and database snapshot restored. Verify readiness and business traffic."
