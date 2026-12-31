# Run only on a disposable Windows runner. Local manifests require elevation.
$ErrorActionPreference = 'Stop'
if ($env:RUNNER_ENVIRONMENT -ne 'github-hosted') { throw 'Requires a GitHub-hosted runner' }
if ($env:RELEASE_TAG -notmatch '^v[0-9]+\.[0-9]+\.[0-9]+$') { throw 'Invalid tag' }
$version = $env:RELEASE_TAG.Substring(1)
$arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()
$hostKey = @{x64='windows-amd64'; arm64='windows-arm64'}[$arch]
if (!$hostKey -or $arch -ne $env:EXPECTED_ARCH) { throw "Unsupported architecture $arch" }
Set-Location $env:RUNNER_TEMP
$base = "https://github.com/TarsCloud/protoc/releases/download/v$version"
Invoke-WebRequest "$base/winget.zip" -OutFile winget.zip
Invoke-WebRequest "$base/SHA256SUMS" -OutFile sums.txt
Invoke-WebRequest "$base/tarsc.lock" -OutFile tarsc.lock
foreach ($file in 'winget.zip','tarsc.lock') {
    $hash = (Get-FileHash $file -Algorithm SHA256).Hash
    if ((Get-Content sums.txt) -notcontains "$hash  $file") { throw "Invalid $file" }
}
if ((Get-FileHash winget.zip).Hash -ne $env:MANIFEST_SHA256) { throw 'WinGet archive changed' }
$lock = Get-Content tarsc.lock -Raw | ConvertFrom-Json
if ($lock.version -ne $version) { throw 'Lock version mismatch' }
$asset = $lock.platforms.$hostKey
Expand-Archive winget.zip manifests
$manifest = Get-Content manifests/TarsCloud.Tarsc.installer.yaml
$manifest
if ($manifest -notcontains "PackageVersion: $version") { throw 'Manifest version mismatch' }
if (!(Get-Command winget -ErrorAction SilentlyContinue)) {
    $cli = 'https://github.com/microsoft/winget-cli/releases/download/v1.30.320'
    Invoke-WebRequest "$cli/DesktopAppInstaller_Dependencies.zip" -OutFile deps.zip
    Expand-Archive deps.zip deps
    $deps = (Get-ChildItem "deps/$arch" -File -Recurse -Include *.appx,*.msix).FullName
    Invoke-WebRequest "$cli/Microsoft.DesktopAppInstaller_8wekyb3d8bbwe.msixbundle" -OutFile cli.msixbundle
    Add-AppxPackage -Path ./cli.msixbundle -DependencyPath $deps -ForceApplicationShutdown
    $env:Path += ";$env:LOCALAPPDATA\Microsoft\WindowsApps"
    if (!(Get-Command winget -ErrorAction SilentlyContinue)) {
        $env:Path += ';' + (Get-AppxPackage Microsoft.DesktopAppInstaller).InstallLocation
    }
}
function Invoke-WinGetChecked {
    winget @args
    if ($LASTEXITCODE -ne 0) { throw "winget $args failed: $LASTEXITCODE" }
}
Invoke-WinGetChecked --version
Invoke-WinGetChecked settings --enable LocalManifestFiles
Invoke-WinGetChecked validate --manifest manifests
Invoke-WinGetChecked install --manifest manifests --architecture $arch --scope user --accept-source-agreements --accept-package-agreements --disable-interactivity
$env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User')
$exe = (Get-Command tarsc.exe -CommandType Application).Source
Write-Host "Resolved $exe on $arch"
$installed = (Get-FileHash $exe -Algorithm SHA256).Hash
Write-Host "Installed SHA256 $installed"
if ($installed -ne $asset.binary_sha256) { throw 'Installed binary differs from the release' }
$output = tarsc --version
$output
if ($LASTEXITCODE -ne 0 -or ($output -join ' ') -notmatch ('(?<![0-9.])' + [regex]::Escape($version) + '(?![0-9.])')) { throw 'Wrong version' }
tarsc --help
if ($LASTEXITCODE -ne 0) { throw 'Help failed' }
# Published versions through 1.1.6 required an input even on a bare invocation.
if ([version]$version -gt [version]'1.1.6') {
    & $exe
    if ($LASTEXITCODE -ne 0) { throw 'Running tarsc without arguments failed' }
}
Invoke-WinGetChecked uninstall --manifest manifests --accept-source-agreements --disable-interactivity
if (Test-Path $exe) { throw "WinGet left the command installed at $exe" }
