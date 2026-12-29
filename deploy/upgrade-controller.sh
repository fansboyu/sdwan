#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
old=$(realpath "${1:?current release directory}")
new=$(realpath "${2:?new release directory}")
project=${3:?existing compose project name}
override=${4:-compose.production.yml}
[[ $EUID == 0 && "$old" != "$new" && "$override" != */* ]] || { echo "Root, distinct directories and override basename required"; exit 1; }
[[ -f "$old/.env" && -f "$old/$override" && -f "$new/docker-compose.yml" ]] || exit 1
compose() { local dir=$1; shift; (cd "$dir"; docker compose -p "$project" -f docker-compose.yml -f "$override" "$@"); }
stamp=$(date -u +%Y%m%d%H%M%S)
backup="$old/backups/$stamp"
mkdir -p "$backup"
cp "$old/.env" "$old/$override" "$backup/"
compose "$old" exec -T postgres pg_dump -U sdwan -d sdwan -Fc >"$backup/database.dump"
test -s "$backup/database.dump"
compose "$old" exec -T postgres pg_restore --list <"$backup/database.dump" >/dev/null
compose "$old" exec -T postgres psql -U sdwan -d sdwan -Atc 'SELECT version FROM schema_migrations' >"$backup/schema-version"
for svc in controller web; do
 cid=$(compose "$old" ps -q "$svc")
 test -n "$cid"
 image=$(docker inspect -f '{{.Image}}' "$cid")
 docker tag "$image" "sdwan-rollback-$svc:$stamp"
done
printf 'services:\n  controller:\n    image: sdwan-rollback-controller:%s\n  web:\n    image: sdwan-rollback-web:%s\n' "$stamp" "$stamp" >"$backup/images.yml"
cp "$old/.env" "$new/.env"
cp "$old/$override" "$new/$override"
compose "$new" build controller web
rollback() {
 (cd "$old"; docker compose -p "$project" -f docker-compose.yml -f "$override" -f "$backup/images.yml" up -d --no-build --no-deps controller web)
}
recover() {
 local before after
 before=$(cat "$backup/schema-version")
 after=$(compose "$new" exec -T postgres psql -U sdwan -d sdwan -Atc 'SELECT version FROM schema_migrations') || return 1
 if [[ "$before" == "$after" ]]; then
   echo "Upgrade failed; restoring old application images."
   rollback
 else
   echo "Schema changed; automatic image-only rollback is unsafe. Preserve new writes and use deploy/rollback-controller.sh with explicit database restore approval. Backup: $backup" >&2
 fi
}
trap recover ERR
compose "$new" up -d --no-build --no-deps controller web
endpoint=$(compose "$new" port controller 8080)
for _ in $(seq 1 30); do
 if curl -fsS --max-time 2 "http://$endpoint/readyz" >/dev/null; then
  trap - ERR
  printf 'Upgrade ready. Backup and rollback images: %s\n' "$backup"
  exit 0
 fi
 sleep 2
done
echo "Controller not ready" >&2
false
