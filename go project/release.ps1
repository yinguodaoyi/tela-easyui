param(
	[string]$Root = 'D:\tela\tela-easyui',
	[string]$RuntimeRoot = '',
	[string]$Out = 'D:\tela\release',
	[string]$Version = '0.1.6',
	[switch]$SkipBuild,
	[switch]$IncludeModels,
	[switch]$Zip
)

$ErrorActionPreference = 'Stop'
if (-not $RuntimeRoot) { $RuntimeRoot = $Root }
New-Item -ItemType Directory -Force -Path $Out | Out-Null

# Green (portable) release builder.
#
# Source of truth: $Root\go project (GitHub working copy source/docs).
# Output: a copy-and-run package with no Go sources, no machine-specific config,
# no outputs/cache/prompts, and no model weights unless -IncludeModels is set.

$src = Join-Path $Root 'go project'
$name = "Tela-EasyUI-$Version-win64"
$stage = Join-Path $Out $name
$exe = Join-Path $stage 'Tela-EasyUI.exe'
$buildExe = Join-Path $Out "Tela-EasyUI-$Version-build.exe"

if (-not (Test-Path $src)) { throw "source folder not found: $src" }

if (-not $SkipBuild) {
	Write-Host "==> building Tela-EasyUI.exe ($Version)"
	if (-not (Get-Command go -ErrorAction SilentlyContinue)) { throw 'go is not on PATH' }
	$prev = Get-Location
	Set-Location $src
	try {
		& go build -trimpath -ldflags "-H windowsgui -s -w" -o $buildExe .
		if ($LASTEXITCODE -ne 0) { throw "go build failed (exit $LASTEXITCODE)" }
		& go vet ./...
		if ($LASTEXITCODE -ne 0) { throw "go vet failed (exit $LASTEXITCODE)" }
		& go test -count=1 ./...
		if ($LASTEXITCODE -ne 0) { throw "go test failed (exit $LASTEXITCODE)" }
	} finally {
		Set-Location $prev
	}
}

Write-Host "==> staging $stage"
if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
New-Item -ItemType Directory -Force -Path $stage | Out-Null

if (-not $SkipBuild) {
	Copy-Item $buildExe $exe -Force
	Remove-Item $buildExe -Force -ErrorAction SilentlyContinue
} else {
	$prebuilt = Join-Path $Root 'Tela-EasyUI.exe'
	if (-not (Test-Path $prebuilt)) { $prebuilt = 'D:\tela\Tela-EasyUI.exe' }
	if (-not (Test-Path $prebuilt)) { throw "executable not found for -SkipBuild: $prebuilt" }
	Copy-Item $prebuilt $exe -Force
}
if (-not (Test-Path $exe)) { throw "executable not built: $exe" }

# Runtime payload: prefer $RuntimeRoot (e.g. the upgraded D:\tela deployment),
# fall back to $Root for docs/assets that only live in the working copy.
$dirs = @('assets', 'bin', 'docs', 'include', 'lib', 'presets')
foreach ($d in $dirs) {
	$s = Join-Path $RuntimeRoot $d
	if (-not (Test-Path $s)) { $s = Join-Path $Root $d }
	if (Test-Path $s) {
		Write-Host "    copy $d\ from $s"
		Copy-Item $s (Join-Path $stage $d) -Recurse -Force
	} else {
		Write-Warning "missing directory: $s"
	}
}

# Root-level files.
foreach ($f in @('LICENSE', 'THIRD_PARTY_NOTICES.txt', 'tela-h3.cmd', 'tela-h3.ps1')) {
	$s = Join-Path $RuntimeRoot $f
	if (-not (Test-Path $s)) { $s = Join-Path $Root $f }
	if (Test-Path $s) { Copy-Item $s $stage -Force } else { Write-Warning "missing $f" }
}

# Documentation: English README at root + Chinese README. Prefer the canonical
# repo-root files ($Root), falling back to $src for older layouts.
$readme = Join-Path $Root 'README.md'
if (-not (Test-Path $readme)) { $readme = Join-Path $src 'README.md' }
$readmeZh = Join-Path $Root 'README.zh-CN.md'
if (-not (Test-Path $readmeZh)) { $readmeZh = Join-Path $src 'README.zh-CN.md' }
if (Test-Path $readme) { Copy-Item $readme (Join-Path $stage 'README.md') -Force } else { throw "missing README: $readme" }
if (Test-Path $readmeZh) { Copy-Item $readmeZh (Join-Path $stage 'README.zh-CN.md') -Force } else { Write-Warning "missing README.zh-CN.md" }

# Developer/reference docs.
$dev = Join-Path $src 'DEVELOPMENT_LOG.md'
$arch = Join-Path $src 'ARCHITECTURE.md'
if (Test-Path $dev) { Copy-Item $dev $stage -Force }
if (Test-Path $arch) { Copy-Item $arch $stage -Force }
$changelog = Join-Path $Root 'CHANGELOG.md'
if (Test-Path $changelog) { Copy-Item $changelog $stage -Force }

# Standalone HTML help docs (in addition to the embedded in-app help).
$helpDir = Join-Path $stage 'docs\help'
foreach ($h in @('帮助.html', 'help.html', 'help_en.html')) {
	$hs = Join-Path $RuntimeRoot $h
	if (Test-Path $hs) {
		New-Item -ItemType Directory -Force -Path $helpDir | Out-Null
		Copy-Item $hs $helpDir -Force
	}
}

# Icon source (small, useful for branding/reference).
$icon = Join-Path $src 'Tela EasyUIico.ico'
if (Test-Path $icon) { Copy-Item $icon $stage -Force }

# Runtime folders: empty, created on first use by the app.
foreach ($d in @('models\diffusion_models', 'models\text_encoders', 'models\vae', 'models\loras', 'outputs', 'prompts', 'cache')) {
	New-Item -ItemType Directory -Force -Path (Join-Path $stage $d) | Out-Null
}

# Required engine/runtime files. Prefer $Root\bin, fall back to D:\tela\bin for missing runtime deps.
$need = @('tela.exe', 'tela.dll', 'aria2c.exe', 'ffmpeg.exe', 'msvcp140.dll', 'msvcp140_atomic_wait.dll', 'vcruntime140.dll', 'vcruntime140_1.dll')
$fallbackBins = @((Join-Path $RuntimeRoot 'bin'), (Join-Path $Root 'bin'), 'D:\tela\bin') | Select-Object -Unique
foreach ($n in $need) {
	$dst = Join-Path $stage (Join-Path 'bin' $n)
	if (-not (Test-Path $dst)) {
		foreach ($fb in $fallbackBins) {
			$srcFile = Join-Path $fb $n
			if (Test-Path $srcFile) { Copy-Item $srcFile $dst -Force; Write-Host "    fill bin\$n from $fb"; break }
		}
	}
	if (-not (Test-Path $dst)) { throw "missing required runtime file: bin\$n" }
}

# Tela 0.5.26+ / 0.6.x (cu134) links cuBLASLt/cuDART 13; do not ship unused CUDA 12 DLLs
# (~480 MB) when the engine only references the 13 runtime.
$engineText = [Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes((Join-Path $stage 'bin\tela.exe'))) +
              [Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes((Join-Path $stage 'bin\tela.dll')))
if ($engineText.Contains('cublasLt64_13.dll') -and -not $engineText.Contains('cublasLt64_12.dll')) {
	foreach ($unused in @('cublasLt64_12.dll', 'cudart64_12.dll')) {
		$p = Join-Path $stage (Join-Path 'bin' $unused)
		if (Test-Path $p) { Remove-Item $p -Force; Write-Host "    prune unused bin\$unused" }
	}
}

# Never ship machine/user data. The stage is rebuilt from scratch, but enforce
# this here as well in case a future copy rule changes.
foreach ($p in @('telah3-config.json', 'presets\telah3-config.json')) {
	$staged = Join-Path $stage $p
	if (Test-Path $staged) { Remove-Item $staged -Force }
}
foreach ($d in @('outputs', 'cache', 'prompts')) {
	$stagedDir = Join-Path $stage $d
	if (Test-Path $stagedDir) {
		Get-ChildItem $stagedDir -Recurse -File -Force -ErrorAction SilentlyContinue | Remove-Item -Force
	}
}

if ($IncludeModels) {
	Write-Host '==> copying weights (this can take a while)'
	foreach ($d in @('diffusion_models', 'text_encoders', 'vae', 'loras')) {
		$s = Join-Path $RuntimeRoot (Join-Path 'models' $d)
		if (Test-Path $s) {
			Copy-Item $s (Join-Path $stage (Join-Path 'models' $d)) -Recurse -Force
		}
	}
}

# Sanity check: packaged engine must start.
Write-Host '==> checking the packaged engine starts'
Push-Location $stage
try {
	$engineOut = & (Join-Path $stage 'bin\tela.exe') --version 2>&1
	$engineLine = ($engineOut | Select-Object -First 1)
	Write-Host "    $engineLine"
	if (-not (Test-Path $exe)) { throw "packaged GUI missing: $exe" }
	$guiSize = [math]::Round((Get-Item $exe).Length / 1MB, 2)
	Write-Host "    Tela-EasyUI.exe present ($guiSize MB)"
} finally {
	Pop-Location
}

if ($Zip) {
	$zipPath = Join-Path $Out "$name.zip"
	Write-Host "==> zipping $zipPath"
	if (Test-Path $zipPath) { Remove-Item $zipPath -Force }
	Add-Type -AssemblyName System.IO.Compression.FileSystem
	[System.IO.Compression.ZipFile]::CreateFromDirectory(
		$stage, $zipPath,
		[System.IO.Compression.CompressionLevel]::Optimal, $false)
	$size = [math]::Round((Get-Item $zipPath).Length / 1MB, 1)
	Write-Host "    $zipPath ($size MB)"
}

Write-Host ''
Write-Host "release ready: $stage"
if ($Zip) { Write-Host "zip ready: $zipPath" }
