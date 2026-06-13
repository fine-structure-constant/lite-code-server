param(
  [Parameter(Mandatory=$true)][string]$HostName,
  [string]$User,
  [int]$RemotePort = 1216,
  [int]$LocalPort = 1216,
  [string]$IdentityFile,
  [switch]$Open,
  [switch]$WindowsTerminal
)

$target = if ($User) { "$User@$HostName" } else { $HostName }
$argsList = @("-N", "-L", "127.0.0.1:${LocalPort}:127.0.0.1:${RemotePort}")
if ($IdentityFile) { $argsList += @("-i", $IdentityFile) }
$argsList += $target

if ($Open) {
  Start-Job -ScriptBlock { param($port) Start-Sleep -Seconds 1; Start-Process "http://127.0.0.1:$port" } -ArgumentList $LocalPort | Out-Null
}
if ($WindowsTerminal) {
  wt.exe ssh @argsList
} else {
  ssh @argsList
}
