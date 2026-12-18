# Run only on a disposable Windows runner. Local manifests require elevation.
$ErrorActionPreference = 'Stop'
if ($env:RUNNER_ENVIRONMENT -ne 'github-hosted') { throw 'Requires a GitHub-hosted runner' }
$version = $env:VERSION
if ($version -notmatch '^\d+\.\d+\.\d+$') { throw 'Invalid version' }
$arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()
$hostKey = @{x64='windows-amd64'; arm64='windows-arm64'}[$arch]
if (!$hostKey) { throw "Unsupported architecture $arch" }
Set-Location $env:RUNNER_TEMP
$base = "https://github.com/TarsCloud/protoc/releases/download/v$version"
Invoke-WebRequest "$base/winget.zip" -OutFile winget.zip
Invoke-WebRequest "$base/SHA256SUMS" -OutFile sums.txt
Invoke-WebRequest "$base/tarsc.lock" -OutFile tarsc.lock
foreach ($file in 'winget.zip','tarsc.lock') {
    $hash = (Get-FileHash $file -Algorithm SHA256).Hash
    if ((Get-Content sums.txt) -notcontains "$hash  $file") { throw "Invalid $file" }
}
$asset = (Get-Content tarsc.lock -Raw | ConvertFrom-Json).platforms.$hostKey
Expand-Archive winget.zip manifests
Get-Content manifests/TarsCloud.Tarsc.installer.yaml
if (!(Get-Command winget -ErrorAction SilentlyContinue)) {
    Install-Module Microsoft.WinGet.Client -Scope CurrentUser -Force -Repository PSGallery
    Repair-WinGetPackageManager -AllUsers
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
if ($LASTEXITCODE -ne 0 -or ($output -join ' ') -notmatch [regex]::Escape($version)) { throw 'Wrong version' }
tarsc --help
if ($LASTEXITCODE -ne 0) { throw 'Help failed' }
Invoke-WinGetChecked uninstall --id TarsCloud.Tarsc --exact --disable-interactivity
