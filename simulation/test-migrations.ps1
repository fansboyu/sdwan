$ErrorActionPreference='Stop'
$name='sdwan-v129-migration-check'
$db='sdwan_v129_release_test'
$postgres='sdwan-lab-postgres-1'
$created=$false
function Assert-State($version) {
  $actual=docker exec $postgres psql -U sdwan -d $db -Atc "SELECT version FROM schema_migrations; SELECT count(*) FROM users WHERE id='release-test';"
  if($LASTEXITCODE -or $actual[0] -ne "$version" -or $actual[1] -ne '1'){throw "Unexpected database state: $actual"}
}
function Wait-Ready {
  for($i=0;$i -lt 20;$i++){
    try { $r=Invoke-RestMethod http://127.0.0.1:18192/readyz -TimeoutSec 2; if($r.status -eq 'ready'){return} } catch {}
    Start-Sleep 1
  }
  throw 'Test controller not ready'
}
try{
  docker cp db/migrations "${postgres}:/tmp/sdwan-v129-migrations"
  docker cp simulation/prepare-migration-test.sh "${postgres}:/tmp/prepare-release.sh"
  docker exec $postgres sh /tmp/prepare-release.sh
  if($LASTEXITCODE){throw 'Could not prepare test database; will not overwrite an existing test DB'}
  $created=$true
  Assert-State 17
  docker run -d --name $name --network sdwan-simulation -e "DATABASE_URL=postgres://sdwan:sdwan@postgres:5432/${db}?sslmode=disable" -e LISTEN_ADDR=:8080 -p 127.0.0.1:18192:8080 sdwan-lab-controller | Out-Null
  if($LASTEXITCODE){throw 'Could not create migration controller'}
  Wait-Ready
  Assert-State 18
  Write-Output 'PASS migrate 17 -> 18 with account retained'
  docker stop -t 2 $name | Out-Null
  docker exec $postgres pg_restore -U sdwan --clean --if-exists --create -d postgres /tmp/sdwan-v129-release-before.dump
  if($LASTEXITCODE){throw 'Test restore failed'}
  Assert-State 17
  Write-Output 'PASS restore schema 17 with account retained'
  docker start $name | Out-Null
  Wait-Ready
  Assert-State 18
  Write-Output 'PASS re-upgrade to schema 18'
} finally {
  if($created){
    docker rm -f $name | Out-Null
    docker exec $postgres dropdb -U sdwan $db
  }
}
