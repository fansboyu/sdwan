$ErrorActionPreference='Stop'
$base='http://127.0.0.1:18181/admin'
$headers=@{Authorization='Bearer sdwan_admin_docker_lab_only'}
$hub='sdwan-lab-main-hub-1'
$branch='sdwan-lab-branch-east-1'
$controller='sdwan-lab-controller-1'
function Wait-For($label,[scriptblock]$test) {
  for($i=0;$i -lt 30;$i++){
    if (& $test) { Write-Output "PASS $label"; return }
    Start-Sleep 2
  }
  throw "Timeout: $label"
}
function LAN-OK {
  docker exec $branch curl -fs --max-time 2 http://192.168.250.10:8080/ | Out-Null
  return $LASTEXITCODE -eq 0
}
$device=((Invoke-RestMethod "$base/devices" -Headers $headers).devices | Where-Object hostname -eq 'branch-east').id
if(!$device){throw 'Expected lab branch-east'}
$paused=$false
$stopped=$false
$created=$null
try {
  docker exec $hub sdwan-agent subnet-gateway enable --lan-cidr 192.168.250.0/24 --overlay-cidr 100.64.240.0/24 | Out-Null
  if($LASTEXITCODE){throw 'Hub gateway preflight failed'}
  Wait-For baseline { LAN-OK }
  $resource=Invoke-RestMethod "$base/resources" -Headers $headers -Method Post -ContentType application/json -Body '{"name":"Reliability HTTP","target":"192.168.250.10:8080"}'
  $created=($resource.resources | Where-Object target -eq '192.168.250.10:8080').id
  $visible=docker exec $branch sdwan-agent resources | ConvertFrom-Json
  if(@($visible | Where-Object target -eq '192.168.250.10:8080').Count -ne 1){throw 'Resource not visible'}
  Write-Output 'PASS device resource directory'
  docker exec $branch sdwan-agent diagnose --target 192.168.250.10:8080 --out /tmp/support.json
  if($LASTEXITCODE){throw 'Diagnostic export failed'}
  $diag=docker exec $branch cat /tmp/support.json
  $report=$diag | ConvertFrom-Json
  if($report.service -ne 'reachable' -or ($diag -match 'device_token|private_key|SENTINEL|sdwan_admin_')){throw 'Diagnostic incomplete or not redacted'}
  Write-Output 'PASS redacted layered diagnostic'
  $stopped=$true
  docker stop -t 1 $controller | Out-Null
  Wait-For controller-outage { (LAN-OK) -and ((docker exec $branch jq -r .sync_state /etc/sdwan/agent.json) -eq 'controller_unreachable') }
  docker restart -t 2 $hub | Out-Null
  Wait-For cached-hub-restart { LAN-OK }
  docker start $controller | Out-Null
  $stopped=$false
  Wait-For controller-recovered { (docker exec $branch jq -r .sync_state /etc/sdwan/agent.json) -eq 'synced' }
  $gateway=docker exec $hub sdwan-agent subnet-gateway status --lan-cidr 192.168.250.0/24 --overlay-cidr 100.64.240.0/24 | ConvertFrom-Json
  if(!$gateway.enabled){throw 'Gateway not restored'}
  Write-Output 'PASS gateway rules restored after restart'
  Invoke-RestMethod "$base/devices/$device/status" -Headers $headers -Method Post -ContentType application/json -Body '{"paused":true}' | Out-Null
  $paused=$true
  Wait-For device-revoked { (docker exec $branch jq -r .sync_state /etc/sdwan/agent.json) -eq 'revoked' }
  docker exec $branch sh -c 'ip link show sdwan0 >/dev/null 2>&1' | Out-Null
  if($LASTEXITCODE -eq 0){throw 'Revoked tunnel still exists'}
  Write-Output 'PASS revoked tunnel removed'
  Invoke-RestMethod "$base/devices/$device/status" -Headers $headers -Method Post -ContentType application/json -Body '{"paused":false}' | Out-Null
  $paused=$false
  Wait-For device-reenabled { LAN-OK }
  Wait-For path-generation-converged {
    $path=(Invoke-RestMethod "$base/account" -Headers $headers).peer_paths | Where-Object client_device_id -eq $device
    return $path -and $path.verification_state -eq 'verified' -and $path.generation -eq $path.client_applied_generation -and $path.generation -eq $path.hub_applied_generation
  }
} finally {
  if($stopped){docker start $controller | Out-Null; Start-Sleep 3}
  if($paused){Invoke-RestMethod "$base/devices/$device/status" -Headers $headers -Method Post -ContentType application/json -Body '{"paused":false}' | Out-Null}
  if($created){Invoke-RestMethod "$base/resources/$created" -Headers $headers -Method Delete | Out-Null}
}
