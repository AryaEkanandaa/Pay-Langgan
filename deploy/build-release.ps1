# Builds a PayLanggan release for a Linux VPS, on this Windows machine:
#
#   powershell -ExecutionPolicy Bypass -File deploy\build-release.ps1 -Domain paylanggan.domainmu.com
#
# Result: deploy\release\paylanggan-<waktu>-<commit>.tar.gz containing
#   bin/        api, worker, migrate, create-super-admin (linux, static)
#   web/        the frontend, built with VITE_API_URL=https://<Domain>
#   email/      the email renderer as one file (needs only Node.js 20+)
#   Migrations/ the SQL migrations
#   deploy/     production.env.example and the server scripts
#   VERSION
# Copy it to the server and run deploy/server/deploy.sh (see deploy/README.md).
param(
    [Parameter(Mandatory = $true)][string]$Domain,
    [ValidateSet('amd64', 'arm64')][string]$Arch = 'amd64',
    # Build even with uncommitted changes (the version is marked -dirty).
    [switch]$AllowDirty
)

$ErrorActionPreference = 'Stop'
if ($Domain -notmatch '^[A-Za-z0-9.-]+\.[A-Za-z]{2,}$') { throw "Domain tidak valid: $Domain (tanpa https://)" }

$root = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
$backend = Join-Path $root 'Backend'
$frontend = Join-Path $root 'Frontend'

function Invoke-Checked([string]$what, [scriptblock]$command) {
    $saved = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try { & $command } finally { $ErrorActionPreference = $saved }
    if ($LASTEXITCODE -ne 0) { throw "$what gagal (exit $LASTEXITCODE)" }
}

Push-Location $root
try {
    $commit = (git rev-parse --short HEAD).Trim()
    $dirty = [bool](git status --porcelain -- Backend Frontend Migrations deploy)
    if ($dirty -and -not $AllowDirty) {
        throw 'Ada perubahan yang belum di-commit di Backend, Frontend, Migrations atau deploy. Commit dulu, atau pakai -AllowDirty.'
    }
} finally { Pop-Location }

$name = 'paylanggan-{0}-{1}{2}' -f (Get-Date -Format 'yyyyMMdd-HHmm'), $commit, ($(if ($dirty) { '-dirty' } else { '' }))
$releaseRoot = Join-Path $PSScriptRoot 'release'
$out = Join-Path $releaseRoot $name
if (Test-Path $out) { Remove-Item -Recurse -Force $out }
New-Item -ItemType Directory -Force -Path (Join-Path $out 'bin'), (Join-Path $out 'web'), (Join-Path $out 'email') | Out-Null
Write-Output "Release: $name (linux/$Arch, https://$Domain)"

# 1. Backend binaries.
$savedGo = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH; CGO_ENABLED = $env:CGO_ENABLED }
$env:GOOS = 'linux'; $env:GOARCH = $Arch; $env:CGO_ENABLED = '0'
Push-Location $backend
try {
    foreach ($cmd in @('api', 'worker', 'migrate', 'create-super-admin')) {
        Invoke-Checked "go build $cmd" { go build -trimpath -ldflags '-s -w' -o (Join-Path $out "bin/$cmd") "./cmd/$cmd" }
    }
} finally {
    Pop-Location
    foreach ($key in $savedGo.Keys) {
        if ($savedGo[$key]) { Set-Item -Path "Env:$key" -Value $savedGo[$key] }
        else { Remove-Item "Env:$key" -ErrorAction SilentlyContinue }
    }
}
Write-Output 'Backend: selesai.'

# 2. Frontend and email renderer. VITE_API_URL from the environment wins over
# Frontend/.env and .env.local.
$savedApi = $env:VITE_API_URL
$env:VITE_API_URL = "https://$Domain"
Push-Location $frontend
try {
    Invoke-Checked 'npm run build' { npm run build --silent }
    Invoke-Checked 'npm run email:bundle' { npm run email:bundle --silent }
} finally {
    Pop-Location
    if ($savedApi) { $env:VITE_API_URL = $savedApi } else { Remove-Item Env:VITE_API_URL -ErrorAction SilentlyContinue }
}
Copy-Item -Recurse -Path (Join-Path $frontend 'dist\*') -Destination (Join-Path $out 'web')
Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $out 'web\email-render-server.mjs')
Copy-Item -Path (Join-Path $frontend 'dist-email\email-render-server.mjs') -Destination (Join-Path $out 'email')

$builtJs = Get-ChildItem -Path (Join-Path $out 'web\assets') -Filter '*.js' | ForEach-Object { [IO.File]::ReadAllText($_.FullName) }
if (-not ($builtJs -match [regex]::Escape("https://$Domain"))) { throw "Build frontend tidak memuat https://$Domain" }
if ($builtJs -match 'localhost:8080') { throw 'Build frontend masih memuat localhost:8080' }
Write-Output 'Frontend dan renderer email: selesai.'

# 3. Migrations and server files. Shell scripts and units must have LF.
Copy-Item -Recurse -Path (Join-Path $root 'Migrations') -Destination (Join-Path $out 'Migrations')
New-Item -ItemType Directory -Force -Path (Join-Path $out 'deploy') | Out-Null
Copy-Item -Path (Join-Path $PSScriptRoot 'production.env.example'), (Join-Path $PSScriptRoot 'README.md') -Destination (Join-Path $out 'deploy')
Copy-Item -Recurse -Path (Join-Path $PSScriptRoot 'server') -Destination (Join-Path $out 'deploy\server')
foreach ($file in Get-ChildItem -Recurse -File -Path (Join-Path $out 'deploy')) {
    if ([IO.File]::ReadAllText($file.FullName).Contains("`r")) { throw "$($file.FullName) memakai CRLF; harus LF (lihat .gitattributes)" }
}
$version = "release=$name`ncommit=$commit`ndirty=$dirty`ndomain=$Domain`narch=$Arch`nbuilt=$((Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ'))`n"
[IO.File]::WriteAllText((Join-Path $out 'VERSION'), $version, (New-Object System.Text.UTF8Encoding($false)))

# 4. Archive (tar.exe ships with Windows 10 and later).
$archive = Join-Path $releaseRoot "$name.tar.gz"
Invoke-Checked 'tar' { tar -czf $archive -C $releaseRoot $name }
Remove-Item -Recurse -Force $out
$size = '{0:N1} MB' -f ((Get-Item $archive).Length / 1MB)
Write-Output ''
Write-Output "Selesai: $archive ($size)"
Write-Output 'Salin ke server lalu pasang:'
Write-Output "  scp `"$archive`" user@server:/tmp/"
Write-Output "  ssh user@server 'cd /tmp && tar -xzf $name.tar.gz && sudo bash $name/deploy/server/deploy.sh /tmp/$name.tar.gz'"
