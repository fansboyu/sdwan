$ErrorActionPreference = 'Stop'
$base = 'http://127.0.0.1:18181/admin'
$headers = @{Authorization='Bearer sdwan_admin_docker_lab_only'}
$branch = 'sdwan-lab-branch-east-1'
$hub = 'sdwan-lab-main-hub-1'
function Get-TargetRoute {
    (Invoke-RestMethod "$base/account" -Headers $headers).subnet_routes |
        Where-Object cidr -eq '198.51.100.10/32'
}
function Set-Approval([bool]$approved) {
    $body = @{approved=$approved} | ConvertTo-Json
    Invoke-RestMethod "$base/subnet-routes/$routeID/approval" -Headers $headers -Method Post -ContentType application/json -Body $body | Out-Null
}
function Test-Paths($phase, $expected) {
    for ($i=0; $i -lt 15; $i++) {
        $result = @(docker exec $branch curl -fsS --max-time 3 http://198.51.100.10:8080/source http://198.51.100.20:8080/source http://192.168.250.10:8080/)
        if ($LASTEXITCODE -eq 0 -and $result[0] -eq $expected -and $result[1] -eq '198.51.100.3' -and $result[2] -match 'HQ LAN service is reachable') {
            if ((docker exec $branch ip route show default) -ne $original) { throw 'Default route changed' }
            Write-Output "$phase business=$expected ordinary=$($result[1]) LAN=ok default=unchanged"
            return
        }
        Start-Sleep 2
    }
    throw "$phase failed: $result"
}
$original = docker exec $branch ip route show default
$prior = Get-TargetRoute
if (!$original -or $prior.approved -or $prior.advertised) { throw 'Need a clean lab with no active test target' }
docker exec $hub sdwan-agent business-egress enable --target 198.51.100.10
if ($LASTEXITCODE) { throw 'Hub enable failed' }
$routeID = $null
try {
    for ($i=0; $i -lt 20; $i++) {
        $route = Get-TargetRoute
        if ($route.advertised) { break }
        Start-Sleep 2
    }
    if (!$route.advertised -or $route.approved) { throw 'Expected pending route' }
    $routeID = $route.id
    Test-Paths pending 198.51.100.3
    Set-Approval $true
    Test-Paths approved 198.51.100.2
    docker exec $branch ip route get 198.51.100.10
    docker exec $branch wg show sdwan0 endpoints
    Set-Approval $false
    $routeID = $null
    Test-Paths revoked 198.51.100.3
} finally {
    if ($routeID) { Set-Approval $false }
    docker exec $hub sdwan-agent business-egress disable --target 198.51.100.10
    if ($LASTEXITCODE) { throw 'Hub cleanup failed' }
}
