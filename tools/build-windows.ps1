param([string]$OutputPath = '..\..\outputs\Inkling-WithIcon.exe')

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$env:GOCACHE = [System.IO.Path]::GetFullPath((Join-Path $root '..\go-cache'))
New-Item -ItemType Directory -Force -Path $env:GOCACHE | Out-Null
if ([System.IO.Path]::IsPathRooted($OutputPath)) {
    $output = [System.IO.Path]::GetFullPath($OutputPath)
} else {
    $output = [System.IO.Path]::GetFullPath((Join-Path $root $OutputPath))
}
$outputDir = Split-Path -Parent $output
New-Item -ItemType Directory -Force -Path $outputDir | Out-Null

Push-Location $root
try {
    go build -ldflags='-H windowsgui -s -w' -o $output .\cmd\inkling
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed with exit code $LASTEXITCODE"
    }
    & (Join-Path $PSScriptRoot 'embed-icon.ps1') -Executable $output -IconPath (Join-Path $root 'cmd\inkling\Inkling.ico')
    if ($LASTEXITCODE -ne 0) {
        throw "Icon embedding failed with exit code $LASTEXITCODE"
    }
} finally {
    Pop-Location
}

Write-Host "Built $output"
