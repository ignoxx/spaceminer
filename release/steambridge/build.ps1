param(
  [Parameter(Mandatory=$true)][string]$SteamworksSdk,
  [string]$OutputDirectory = "dist/windows-client"
)
$ErrorActionPreference = "Stop"
$repo = (Resolve-Path "$PSScriptRoot/../..").Path
$out = [IO.Path]::GetFullPath((Join-Path $repo $OutputDirectory))
$lockPath = Join-Path $PSScriptRoot "steamworks-sdk.lock.json"
$lock = Get-Content $lockPath -Raw | ConvertFrom-Json

function Assert-PinnedHash([string]$Name, [string]$Path, [string]$Expected) {
  if ($Expected -notmatch '^[0-9a-f]{64}$') {
    throw "$Name has no approved SHA-256 in $lockPath; a release owner must review the proprietary SDK and commit its real hash"
  }
  if (!(Test-Path $Path -PathType Leaf)) { throw "$Name is missing: $Path" }
  $actual = (Get-FileHash $Path -Algorithm SHA256).Hash.ToLowerInvariant()
  if ($actual -ne $Expected) { throw "$Name SHA-256 $actual does not match approved $Expected" }
  return $actual
}

$header = Join-Path $SteamworksSdk "public/steam/steam_api.h"
$userHeader = Join-Path $SteamworksSdk "public/steam/isteamuser.h"
$lib = Join-Path $SteamworksSdk "redistributable_bin/win64/steam_api64.lib"
$dll = Join-Path $SteamworksSdk "redistributable_bin/win64/steam_api64.dll"
$headerHash = Assert-PinnedHash "steam_api.h" $header $lock.steam_api_h_sha256
$userHeaderHash = Assert-PinnedHash "isteamuser.h" $userHeader $lock.isteamuser_h_sha256
$libHash = Assert-PinnedHash "steam_api64.lib" $lib $lock.steam_api64_lib_sha256
$dllHash = Assert-PinnedHash "steam_api64.dll" $dll $lock.steam_api64_dll_sha256

$compilerBanner = (& cl.exe 2>&1 | Out-String)
if ([string]::IsNullOrWhiteSpace($lock.msvc_version) -or !$compilerBanner.Contains($lock.msvc_version)) {
  throw "MSVC does not match approved version '$($lock.msvc_version)'"
}
New-Item -ItemType Directory -Force $out | Out-Null
$include = Join-Path $SteamworksSdk "public"
$object = Join-Path $out "spaceminer_steam_bridge.obj"
$bridge = Join-Path $out "spaceminer_steam_bridge.dll"
$importLibrary = Join-Path $out "spaceminer_steam_bridge.lib"
& cl.exe /nologo /LD /O2 /GL- /EHsc /Brepro "/pathmap:$repo=." "/I$include" "/Fo$object" "$PSScriptRoot/spaceminer_steam_bridge.cpp" $lib /link /Brepro /INCREMENTAL:NO /OPT:REF /OPT:ICF "/IMPLIB:$importLibrary" "/OUT:$bridge"
if ($LASTEXITCODE -ne 0) { throw "Steam bridge compilation failed" }
Copy-Item $dll "$out/steam_api64.dll" -Force
Remove-Item $object,$importLibrary,(Join-Path $out "spaceminer_steam_bridge.exp") -Force -ErrorAction SilentlyContinue

$evidence = [ordered]@{
  sdk_version = $lock.sdk_version
  msvc_version = $lock.msvc_version
  steam_api_h_sha256 = $headerHash
  isteamuser_h_sha256 = $userHeaderHash
  steam_api64_lib_sha256 = $libHash
  steam_api64_dll_sha256 = $dllHash
  bridge_source_sha256 = (Get-FileHash "$PSScriptRoot/spaceminer_steam_bridge.cpp" -Algorithm SHA256).Hash.ToLowerInvariant()
  bridge_dll_sha256 = (Get-FileHash $bridge -Algorithm SHA256).Hash.ToLowerInvariant()
}
$evidence | ConvertTo-Json | Set-Content (Join-Path $out "steamworks-sdk-inputs.json") -Encoding utf8NoBOM
Write-Host "Built deterministic reviewed Steam bridge in $out"
