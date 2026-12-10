$ErrorActionPreference = 'Stop'

$Repo = 'chunnylab/sopwith-camel'
$Arch = if ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq 'Arm64') { 'arm64' } else { 'amd64' }
$Archive = "sopwith-camel_windows_${Arch}.zip"
$BaseUrl = "https://github.com/${Repo}/releases/latest/download"
$InstallDir = if ($env:SOPWITH_INSTALL_DIR) { $env:SOPWITH_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'sopwith-camel\bin' }

$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("sopwith-install-" + [System.Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force -Path $TmpDir | Out-Null

try {
    $ZipPath = Join-Path $TmpDir $Archive
    $SumPath = Join-Path $TmpDir 'checksums.txt'

    Write-Host "Downloading $Archive..."
    Invoke-WebRequest -Uri "$BaseUrl/$Archive" -OutFile $ZipPath
    Invoke-WebRequest -Uri "$BaseUrl/checksums.txt" -OutFile $SumPath

    $Expected = (Get-Content $SumPath | Where-Object { $_ -match "\s$([regex]::Escape($Archive))$" } | Select-Object -First 1) -split '\s+' | Select-Object -First 1
    if ($Expected) {
        $Actual = (Get-FileHash -Path $ZipPath -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($Actual -ne $Expected.ToLowerInvariant()) {
            throw "Checksum mismatch for $Archive"
        }
    }

    Expand-Archive -Path $ZipPath -DestinationPath $TmpDir -Force
    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    Copy-Item -Path (Join-Path $TmpDir 'sopwith-camel.exe') -Destination (Join-Path $InstallDir 'sopwith-camel.exe') -Force

    $UserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (-not $UserPath) { $UserPath = '' }
    if (($UserPath -split ';') -notcontains $InstallDir) {
        $NewPath = if ($UserPath.Trim()) { "$UserPath;$InstallDir" } else { $InstallDir }
        [Environment]::SetEnvironmentVariable('Path', $NewPath, 'User')
        $env:Path = "$env:Path;$InstallDir"
    }

    Write-Host "Installed to $(Join-Path $InstallDir 'sopwith-camel.exe')"
    Write-Host 'Run: sopwith-camel tui'
} finally {
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $TmpDir
}
