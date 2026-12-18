$ErrorActionPreference = 'Stop'
$tag = $env:GITHUB_REF_NAME
if ($tag -notmatch '^v\d+\.\d+\.\d+$') { throw "Invalid version tag" }
if (!$env:WINGET_CREATE_GITHUB_TOKEN) {
    "skipped=true" >> $env:GITHUB_OUTPUT
    Write-Host '::warning::Set WINGET_TOKEN in the release environment and rerun the channels workflow to submit winget.zip.'
    exit 0
}
$version = $tag.Substring(1)
$base = 'https://github.com/TarsCloud/protoc/releases/download/' + $tag
Invoke-WebRequest "$base/SHA256SUMS" -OutFile sums.txt
Invoke-WebRequest "$base/winget.zip" -OutFile winget.zip
$sum = (Get-FileHash winget.zip -Algorithm SHA256).Hash
if ((Get-Content sums.txt) -notcontains "$sum  winget.zip") { throw 'Invalid WinGet archive' }
if ($sum -ne $env:MANIFEST_SHA256) { throw 'WinGet archive differs from native verification' }
Expand-Archive winget.zip -DestinationPath manifests
$manifest = Get-Content manifests/TarsCloud.Tarsc.installer.yaml
if ($manifest -notcontains "PackageVersion: $version") { throw 'Version mismatch' }
# Pin the Microsoft tool used to open the PR. Read its token from the environment.
Invoke-WebRequest 'https://github.com/microsoft/winget-create/releases/download/v1.28.1.0/wingetcreate.exe' -OutFile wingetcreate.exe
if ((Get-FileHash wingetcreate.exe -Algorithm SHA256).Hash -ne '63d980ba79e97042395bd6eb5992c2db9e01e9e7a8a22958a95c288f27310413') {
    throw 'Unexpected wingetcreate.exe digest'
}
.\wingetcreate.exe submit --no-open --prtitle "TarsCloud.Tarsc version $version" manifests 2>&1 | ForEach-Object {
    Write-Host $_
    if ("$_" -match 'https://github\.com/microsoft/winget-pkgs/pull/([0-9]+)') {
        "pr=$($Matches[1])" >> $env:GITHUB_OUTPUT
    }
}
if ($LASTEXITCODE -ne 0) { throw 'WinGet submission failed' }
