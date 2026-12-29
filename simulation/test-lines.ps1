$ErrorActionPreference = 'Stop'
$base = 'http://127.0.0.1:18181/admin'
$headers = @{Authorization='Bearer sdwan_admin_docker_lab_only'}
$hub = 'sdwan-lab-main-hub-1'
$east = 'sdwan-lab-branch-east-1'
$west = 'sdwan-lab-branch-west-1'
function Read-Plan { Invoke-RestMethod "$base/egress" -Headers $headers }
function Set-PathMode($mode) {
  Invoke-RestMethod "$base/path-mode" -Method Post -Headers $headers -ContentType application/json -Body (@{mode=$mode}|ConvertTo-Json) | Out-Null
}
function Set-Fault($iface,$op) {
  docker exec $hub iptables $op OUTPUT -o $iface -p tcp -d 198.51.100.10 --dport 8080 -m comment --comment sdwan-lines-test -j REJECT
  if ($LASTEXITCODE) { throw "Failed to change $iface fault" }
}
function Check-Paths($line,$expected) {
  for($i=0;$i -lt 32;$i++) {
    $r = (Read-Plan).report.results | Select-Object -First 1
    if ($r -and $r.line -eq $line -and $r.ips -contains '198.51.100.10') {
      $source = docker exec $east curl -fs --max-time 2 http://198.51.100.10:8080/source
      $status = $LASTEXITCODE
      $local = docker exec $east curl -fs --max-time 2 http://198.51.100.20:8080/source
      $lan = docker exec $east curl -fs --max-time 2 http://192.168.250.10:8080/
      $route = docker exec $east ip route get 198.51.100.10
      if ($local -eq '198.51.100.3' -and $lan -match 'HQ LAN service' -and ($route -match 'dev sdwan0') -and
        (($expected -eq 'blocked' -and $status -eq 28) -or ($status -eq 0 -and $expected -eq $source))) {
        Write-Output "target=$expected ordinary=$local LAN=ok"
        return
      }
    }
    Start-Sleep 2
  }
  throw "Path failed: expected $expected"
}
$account = Invoke-RestMethod "$base/account" -Headers $headers
$plan = Read-Plan
$devices = (Invoke-RestMethod "$base/devices" -Headers $headers).devices
$member = ($devices | Where-Object hostname -eq 'branch-east').id
if ($account.user.path_mode -ne 'direct' -or !$account.relay_healthy -or $account.active_relay.endpoint -ne '10.254.10.250:51873') { throw 'Expected direct mode and healthy Docker relay' }
if ($plan.policies.Count -ne 1 -or $plan.policies[0].target -ne 'office.demo.test' -or $plan.policies[0].members.Count -ne 1 -or $plan.policies[0].members[0] -ne $member) { throw 'Expected the demo policy for branch-east only' }
$lines = docker exec $hub cat /etc/sdwan/egress-lines.json | ConvertFrom-Json
Check-Paths wan 198.51.100.2
if (docker exec $west wg show sdwan0 allowed-ips | Select-String '198.51.100.10/32') { throw 'Unauthorized west route' }
Set-Fault $lines.wan.interface '-I'
try {
  Check-Paths dedicated 198.51.100.4
  Set-Fault $lines.dedicated.interface '-I'
  try { Check-Paths '' blocked } finally { Set-Fault $lines.dedicated.interface '-D' }
} finally { Set-Fault $lines.wan.interface '-D' }
Check-Paths wan 198.51.100.2
try {
  Set-PathMode relay
  docker exec $east iptables -I OUTPUT -d 10.254.10.10 -p udp --dport 41641 -m comment --comment lines-direct -j DROP
  if ($LASTEXITCODE) { throw 'Direct block failed' }
  try {
    Start-Sleep 10
    Check-Paths wan 198.51.100.2
    $relayKey = docker exec sdwan-lab-lab-relay-1 wg show sdwan-relay public-key
    $peer = docker exec $east wg show sdwan0 allowed-ips | Where-Object { $_.StartsWith($relayKey) }
    if ($peer -notmatch '198.51.100.10/32') { throw 'Relay not selected' }
    Write-Output 'Relay verified'
  } finally {
    docker exec $east iptables -D OUTPUT -d 10.254.10.10 -p udp --dport 41641 -m comment --comment lines-direct -j DROP
  }
} finally { Set-PathMode direct }
