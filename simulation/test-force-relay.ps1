$ErrorActionPreference='Stop'
$base='http://127.0.0.1:18181/admin'
$h=@{Authorization='Bearer sdwan_admin_docker_lab_only'}
$branch='sdwan-lab-branch-east-1'
$relay='sdwan-lab-lab-relay-1'
function Mode($mode){Invoke-RestMethod "$base/path-mode" -Headers $h -Method Post -ContentType application/json -Body (@{mode=$mode}|ConvertTo-Json)|Out-Null}
function Wait-HTTP {
 for($i=0;$i -lt 45;$i++){
  docker exec $branch curl -fs --max-time 2 http://192.168.250.10:8080 | Out-Null
  if($LASTEXITCODE -eq 0){return}
  Start-Sleep 2
 }
 throw 'HTTP did not recover'
}
$a=Invoke-RestMethod "$base/account" -Headers $h
if(!$a.relay_healthy -or $a.active_relay.endpoint -ne '10.254.10.250:51873'){throw 'Expected healthy dedicated Docker relay'}
try{
 Mode relay
 Wait-HTTP
 for($i=0;$i -lt 30;$i++){
  $key=docker exec $relay wg show sdwan-relay public-key
  $peers=docker exec $branch wg show sdwan0 allowed-ips
  if(($peers | Where-Object { $_.StartsWith($key) -and $_ -match '192.168.250.0/24' })){break}
  Start-Sleep 2
 }
 if($i -eq 30){throw 'Relay not applied'}
 docker stop -t 1 $relay | Out-Null
 Start-Sleep 18
 docker exec $branch curl -fs --max-time 3 http://192.168.250.10:8080 | Out-Null
 if($LASTEXITCODE -eq 0){throw 'Forced relay silently used direct'}
 Write-Output 'PASS forced relay outage did not bypass to direct'
}finally{
 docker start $relay | Out-Null
 Mode direct
 Wait-HTTP
}
