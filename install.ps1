$ErrorActionPreference = "Stop"

$repository = "TONresistor/gocoon-agent"
$version = $env:GOCOON_AGENT_VERSION
$installDirectory = $env:GOCOON_AGENT_INSTALL_DIR

if (-not [System.Runtime.InteropServices.RuntimeInformation]::IsOSPlatform([System.Runtime.InteropServices.OSPlatform]::Windows)) {
    throw "gocoon-agent: install.ps1 supports Windows only"
}

if ([string]::IsNullOrWhiteSpace($version)) {
    $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$repository/releases/latest" -Headers @{ "User-Agent" = "gocoon-agent-installer" }
    $version = $release.tag_name
}

if ($version -notmatch '^v') {
    throw "gocoon-agent: invalid release version: $version"
}

$architecture = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()
switch ($architecture) {
    "x64" { $architecture = "amd64" }
    "arm64" { $architecture = "arm64" }
    default { throw "gocoon-agent: unsupported architecture: $architecture" }
}

if ([string]::IsNullOrWhiteSpace($installDirectory)) {
    $installDirectory = Join-Path $HOME ".local\bin"
}

$target = "windows-$architecture"
$archiveName = "gocoon-agent-$version-$target.zip"
$releaseBase = $env:GOCOON_AGENT_RELEASE_BASE_URL
if ([string]::IsNullOrWhiteSpace($releaseBase)) {
    $releaseBase = "https://github.com/$repository/releases/download/$version"
}

$workDirectory = Join-Path ([System.IO.Path]::GetTempPath()) ("gocoon-agent-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $workDirectory | Out-Null

try {
    $archivePath = Join-Path $workDirectory $archiveName
    $checksumsPath = Join-Path $workDirectory "SHA256SUMS.txt"
    Invoke-WebRequest -UseBasicParsing -Uri "$releaseBase/$archiveName" -OutFile $archivePath
    Invoke-WebRequest -UseBasicParsing -Uri "$releaseBase/SHA256SUMS.txt" -OutFile $checksumsPath

    $archivePattern = [regex]::Escape($archiveName)
    $checksumLine = Get-Content $checksumsPath | Where-Object { $_ -match "^[0-9a-fA-F]{64}\s+\*?$archivePattern$" } | Select-Object -First 1
    if ([string]::IsNullOrWhiteSpace($checksumLine)) {
        throw "gocoon-agent: checksum not found for $archiveName"
    }

    $expected = ($checksumLine -split '\s+')[0].ToLowerInvariant()
    $actual = (Get-FileHash -Algorithm SHA256 -Path $archivePath).Hash.ToLowerInvariant()
    if ($actual -ne $expected) {
        throw "gocoon-agent: checksum verification failed for $archiveName"
    }

    Expand-Archive -Path $archivePath -DestinationPath $workDirectory -Force
    $sourceBinary = Join-Path $workDirectory "gocoon-agent-$version-$target\gocoon-agent.exe"
    if (-not (Test-Path -LiteralPath $sourceBinary -PathType Leaf)) {
        throw "gocoon-agent: release archive does not contain gocoon-agent.exe"
    }

    New-Item -ItemType Directory -Force -Path $installDirectory | Out-Null
    $destination = Join-Path $installDirectory "gocoon-agent.exe"
    if (Test-Path -LiteralPath $destination -PathType Leaf) {
        Copy-Item -LiteralPath $destination -Destination "$destination.old" -Force
    }
    Copy-Item -LiteralPath $sourceBinary -Destination $destination -Force

    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $pathEntries = @($userPath -split ';' | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
    $pathAdded = -not ($pathEntries | Where-Object { $_.TrimEnd('\') -ieq $installDirectory.TrimEnd('\') })
    if ($pathAdded) {
        $newUserPath = (@($installDirectory) + $pathEntries) -join ';'
        [Environment]::SetEnvironmentVariable("Path", $newUserPath, "User")
    }

    & $destination --version
    Write-Host "installed to $destination"
    if ($pathAdded) {
        Write-Host "open a new terminal, then run: gocoon-agent"
    } else {
        Write-Host "run: gocoon-agent"
    }
}
finally {
    Remove-Item -LiteralPath $workDirectory -Recurse -Force -ErrorAction SilentlyContinue
}
