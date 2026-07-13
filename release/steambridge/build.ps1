param(
  [Parameter(Mandatory=$true)][string]$SteamworksSdk,
  [string]$OutputDirectory = "dist/windows-client"
)
$ErrorActionPreference = "Stop"
$repo = (Resolve-Path "$PSScriptRoot/../..").Path
$out = [IO.Path]::GetFullPath((Join-Path $repo $OutputDirectory))
New-Item -ItemType Directory -Force $out | Out-Null
$include = Join-Path $SteamworksSdk "public"
$lib = Join-Path $SteamworksSdk "redistributable_bin/win64/steam_api64.lib"
$dll = Join-Path $SteamworksSdk "redistributable_bin/win64/steam_api64.dll"
if (!(Test-Path $lib) -or !(Test-Path $dll)) { throw "Steamworks win64 redistributables are missing" }
& cl.exe /nologo /LD /EHsc "/I$include" "$PSScriptRoot/spaceminer_steam_bridge.cpp" $lib "/link" "/OUT:$out/spaceminer_steam_bridge.dll"
if ($LASTEXITCODE -ne 0) { throw "Steam bridge compilation failed" }
Copy-Item $dll "$out/steam_api64.dll" -Force
Write-Host "Built reviewed Steam bridge in $out"
