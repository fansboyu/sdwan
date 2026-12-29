#!/bin/sh
set -eu
db=sdwan_v129_release_test
if psql -U sdwan -d postgres -Atc "SELECT datname FROM pg_database WHERE datname='$db'" | grep -q .; then
 echo "Test database already exists; refusing overwrite" >&2
 exit 1
fi
createdb -U sdwan "$db"
for f in /tmp/sdwan-v129-migrations/*.up.sql; do
 case "$f" in */000018_*) break;; esac
 psql -U sdwan -d "$db" -v ON_ERROR_STOP=1 -f "$f" >/dev/null
done
psql -U sdwan -d "$db" -v ON_ERROR_STOP=1 <<'SQL'
CREATE TABLE schema_migrations(version bigint PRIMARY KEY, dirty boolean NOT NULL);
INSERT INTO schema_migrations VALUES(17,false);
INSERT INTO users(id,email,password_hash,overlay_cidr) VALUES('release-test','release-test@sdwan.test','not-a-login-hash','100.64.250.0/24');
SQL
pg_dump -U sdwan -d "$db" -Fc >/tmp/sdwan-v129-release-before.dump
test -s /tmp/sdwan-v129-release-before.dump
echo "PASS v1.2.8 schema and backup prepared"
