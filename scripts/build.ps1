param(
    [string]$PgRoot = $env:SQLTRAINER_PG_ROOT,
    [string]$OutputDir = 'dist',
    [string]$Version,
    [switch]$Test
)

$ErrorActionPreference = 'Stop'
if ($env:OS -ne 'Windows_NT' -or -not [Environment]::Is64BitOperatingSystem) {
    throw 'Build on Windows x64.'
}

if (-not $PgRoot) {
    $preferred = Join-Path $env:ProgramFiles 'PostgreSQL\18'
    if (Test-Path -LiteralPath (Join-Path $preferred 'bin\postgres.exe')) {
        $PgRoot = $preferred
    }
}
if (-not $PgRoot -or -not (Test-Path -LiteralPath (Join-Path $PgRoot 'bin\postgres.exe'))) {
    throw 'Specify -PgRoot with a PostgreSQL 18 x64 distribution containing bin, lib and share.'
}
$PgRoot = (Resolve-Path -LiteralPath $PgRoot).Path

function Invoke-BuildCommand {
    param([string]$Program, [string[]]$Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program exited with code $LASTEXITCODE." }
}

$project = Split-Path -Parent $PSScriptRoot
if (-not $Version) {
    $Version = [IO.File]::ReadAllText((Join-Path $project 'cmd\sqltrainer\version.txt')).Trim()
}
if ($Version -notmatch '^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$') {
    throw 'Use a version in the form major.minor.patch.'
}
$resource = Join-Path $project 'cmd\sqltrainer\trainer_windows_amd64.syso'
$dist = [IO.Path]::GetFullPath([IO.Path]::Combine($project, $OutputDir))
$package = Join-Path $dist 'SQL-Trainer'
$postgres = Join-Path $package 'postgres'
$pgBin = Join-Path $postgres 'bin'
$pgLib = Join-Path $postgres 'lib'
$pgShare = Join-Path $postgres 'share'
$archive = Join-Path $dist 'SQL-Trainer-Windows-x64.zip'
$oldGoArch = $env:GOARCH
$oldGoOS = $env:GOOS
$oldCgo = $env:CGO_ENABLED
$oldPgBin = $env:SQLTRAINER_PG_BIN

Push-Location -LiteralPath $project
try {
    $env:GOARCH = 'amd64'
    $env:GOOS = 'windows'
    $env:CGO_ENABLED = '0'
    Invoke-BuildCommand 'npm.cmd' @('--prefix', 'web', 'ci', '--no-audit', '--no-fund')
    Invoke-BuildCommand 'npm.cmd' @('--prefix', 'web', 'run', 'build')
    [IO.File]::WriteAllText((Join-Path $project 'web\dist\.gitkeep'), '')

    foreach ($directory in @($package, $pgBin, $pgLib, $pgShare)) {
        [void][IO.Directory]::CreateDirectory($directory)
    }
    foreach ($exe in @('initdb.exe', 'postgres.exe', 'pg_ctl.exe')) {
        Copy-Item -LiteralPath (Join-Path $PgRoot "bin\$exe") -Destination $pgBin -Force
    }
    Get-ChildItem -LiteralPath (Join-Path $PgRoot 'bin') -Filter '*.dll' -File |
        Where-Object Name -NotMatch '^(?:wx|testplug)' |
        Copy-Item -Destination $pgBin -Force
    foreach ($dll in @('dict_snowball.dll', 'plpgsql.dll')) {
        Copy-Item -LiteralPath (Join-Path $PgRoot "lib\$dll") -Destination $pgLib -Force
    }
    Get-ChildItem -LiteralPath (Join-Path $PgRoot 'share') -File |
        Copy-Item -Destination $pgShare -Force
    foreach ($name in @('timezone', 'timezonesets', 'tsearch_data', 'extension')) {
        $source = Join-Path $PgRoot "share\$name"
        if ($name -eq 'extension') {
            $destination = Join-Path $pgShare $name
            [void][IO.Directory]::CreateDirectory($destination)
            Get-ChildItem -LiteralPath $source -Filter 'plpgsql*' -File |
                Copy-Item -Destination $destination -Force
        } else {
            Copy-Item -LiteralPath $source -Destination $pgShare -Recurse -Force
        }
    }
    foreach ($notice in @('server_license.txt', 'commandlinetools_3rd_party_licenses.txt', 'COPYRIGHT')) {
        $source = Join-Path $PgRoot $notice
        if (Test-Path -LiteralPath $source) { Copy-Item -LiteralPath $source -Destination $postgres -Force }
    }

    if ($Test) {
        $env:SQLTRAINER_PG_BIN = $pgBin
        Invoke-BuildCommand 'go' @('test', '-count=1', './...')
    }

    Invoke-BuildCommand 'go' @('run', 'github.com/akavel/rsrc@v0.10.2', '-arch', 'amd64', '-ico', 'scripts/trainer.ico', '-o', $resource)
    Invoke-BuildCommand 'go' @('build', '-trimpath', '-ldflags', "-H=windowsgui -s -w -X main.buildVersion=$Version", '-o', (Join-Path $package 'SQL Trainer.exe'), './cmd/sqltrainer')
    [IO.File]::WriteAllText((Join-Path $package 'version.txt'), $Version)

    Copy-Item -LiteralPath (Join-Path $project 'README.md') -Destination (Join-Path $package 'README.md') -Force
    $licenses = Join-Path $package 'frontend-licenses'
    [void][IO.Directory]::CreateDirectory($licenses)
    foreach ($module in @('react', 'react-dom', 'scheduler', 'lucide-react')) {
        $license = Join-Path $project "web\node_modules\$module\LICENSE"
        if (Test-Path -LiteralPath $license) {
            Copy-Item -LiteralPath $license -Destination (Join-Path $licenses "$module.txt") -Force
        }
    }
    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $temporaryArchive = Join-Path $dist ('SQL-Trainer-' + [guid]::NewGuid().ToString('N') + '.tmp')
    try {
        $zip = [IO.Compression.ZipFile]::Open($temporaryArchive, [IO.Compression.ZipArchiveMode]::Create)
        try {
            Get-ChildItem -LiteralPath $package -File -Recurse | ForEach-Object {
                $entry = 'SQL-Trainer/' + $_.FullName.Substring($package.Length + 1).Replace([char]92, [char]47)
                [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $_.FullName, $entry, [IO.Compression.CompressionLevel]::Optimal)
            }
        }
        finally {
            $zip.Dispose()
        }
        if (Test-Path -LiteralPath $archive) {
            [IO.File]::Replace($temporaryArchive, $archive, [NullString]::Value)
        } else {
            [IO.File]::Move($temporaryArchive, $archive)
        }
    }
    finally {
        if (Test-Path -LiteralPath $temporaryArchive) { Remove-Item -LiteralPath $temporaryArchive -Force }
    }
    Write-Output $archive
}
finally {
    if (Test-Path -LiteralPath $resource) { Remove-Item -LiteralPath $resource -Force }
    $env:GOARCH = $oldGoArch
    $env:GOOS = $oldGoOS
    $env:CGO_ENABLED = $oldCgo
    $env:SQLTRAINER_PG_BIN = $oldPgBin
    Pop-Location
}
