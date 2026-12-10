# Life Suite installer for Windows (decision 0050, docs/setup.md "Install").
#
#   irm https://github.com/alexandrelamberty/life/releases/latest/download/install.ps1 | iex
#
# installs life (the CLI). For another part, or another version, set these first:
#
#   $env:LIFE_COMPONENT = 'desktop'   # life (default), desktop or lifed
#   $env:LIFE_VERSION   = 'v0.1.0'    # default: the release this script comes from
#   $env:LIFE_INSTALL_DIR = 'D:\bin'  # life, lifed: default %LOCALAPPDATA%\Programs\<name>
#
# life and lifed go into %LOCALAPPDATA%\Programs\<name>, added to your PATH;
# desktop runs the per-user installer silently (Start menu: Life Suite). No
# admin rights needed. Every download is checked against the release's
# SHA256SUMS. The apps are not signed by Microsoft yet: a downloaded file can
# show a SmartScreen warning, a file fetched by this script does not.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue' # Invoke-WebRequest is much faster without it

$Repo = 'alexandrelamberty/life'
$DefaultVersion = 'latest'

function Install-LifeSuite {
    $component = if ($env:LIFE_COMPONENT) { $env:LIFE_COMPONENT } else { 'life' }
    $version = if ($env:LIFE_VERSION) { $env:LIFE_VERSION } else { $DefaultVersion }
    if ($component -notin @('life', 'lifed', 'desktop')) {
        throw "LIFE_COMPONENT must be life, lifed or desktop, not '$component'"
    }

    $arch = switch ($env:PROCESSOR_ARCHITECTURE) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        default { throw "unsupported processor $($env:PROCESSOR_ARCHITECTURE)" }
    }

    if ($env:LIFE_INSTALL_BASE) {
        $base = $env:LIFE_INSTALL_BASE
    } elseif ($version -eq 'latest') {
        $base = "https://github.com/$Repo/releases/latest/download"
    } else {
        if (-not $version.StartsWith('v') -and $version -ne 'edge') { $version = "v$version" }
        $base = "https://github.com/$Repo/releases/download/$version"
    }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("life-install-" + [guid]::NewGuid())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Invoke-WebRequest -UseBasicParsing -Uri "$base/SHA256SUMS" -OutFile "$tmp\SHA256SUMS"
        $sums = @{}
        foreach ($line in Get-Content "$tmp\SHA256SUMS") {
            $f = $line -split '\s+', 2
            if ($f.Count -eq 2) { $sums[$f[1].TrimStart('*')] = $f[0].ToLower() }
        }

        function Get-Asset([string]$name) {
            if (-not $sums.ContainsKey($name)) { throw "$name is not in this release" }
            Write-Host "==> downloading $name"
            $file = Join-Path $tmp $name
            Invoke-WebRequest -UseBasicParsing -Uri "$base/$name" -OutFile $file
            $got = (Get-FileHash -Algorithm SHA256 -Path $file).Hash.ToLower()
            if ($got -ne $sums[$name]) { throw "${name}: checksum mismatch, not installed" }
            return $file
        }

        Write-Host "==> Life Suite $version`: $component for windows/$arch"
        if ($component -eq 'desktop') {
            # Built for amd64; Windows on ARM runs it emulated.
            $setup = Get-Asset 'life-desktop_windows_amd64_setup.exe'
            $p = Start-Process -FilePath $setup -ArgumentList '/S' -Wait -PassThru
            if ($p.ExitCode -ne 0) { throw "the installer failed (exit code $($p.ExitCode))" }
            Write-Host "==> installed Life Suite (Start menu), in $env:LOCALAPPDATA\Programs\Life Suite"
            return
        }

        $zip = Get-Asset "${component}_windows_$arch.zip"
        $dir = if ($env:LIFE_INSTALL_DIR) { $env:LIFE_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\$component" }
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        Expand-Archive -Path $zip -DestinationPath "$tmp\x" -Force
        Copy-Item -Force "$tmp\x\$component.exe" (Join-Path $dir "$component.exe")
        Write-Host "==> installed $(Join-Path $dir "$component.exe")"

        $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        if (-not (($userPath -split ';') -contains $dir)) {
            $newPath = if ($userPath) { "$userPath;$dir" } else { $dir }
            [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
            Write-Host "    added $dir to your PATH: open a new terminal to use $component"
        }
    } finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }
}

Install-LifeSuite
