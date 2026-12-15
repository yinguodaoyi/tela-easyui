param(
	[string]$Root = 'D:\tela',
	[string]$Out = 'D:\tela\release',
	[string]$Version = '0.0.1',
	[switch]$SkipBuild,
	[switch]$IncludeModels,
	[switch]$Zip
)

$ErrorActionPreference = 'Stop'

# Green (portable) release builder.
#
# The release folder is a copy-and-run package: no Go sources, no machine
# specific config, no rendered videos. The GitHub repository keeps "go project"
# (source + docs); only this packaged folder is shipped to users.

$src = Join-Path $Root 'go project'
$name = "tela-h3-gui-$Version-win64"
$stage = Join-Path $Out $name
$exe = Join-Path $stage 'tela-h3-gui.exe'

if (-not (Test-Path $src)) { throw "source folder not found: $src" }

if (-not $SkipBuild) {
	Write-Host "==> building $exe"
	if (-not (Get-Command go -ErrorAction SilentlyContinue)) { throw 'go is not on PATH' }
	New-Item -ItemType Directory -Force -Path $stage | Out-Null
	$prev = Get-Location
	Set-Location $src
	try {
		& go build -trimpath -ldflags "-H windowsgui -s -w" -o $exe .
		if ($LASTEXITCODE -ne 0) { throw "go build failed (exit $LASTEXITCODE)" }
		& go vet ./...
		& go test ./...
		if ($LASTEXITCODE -ne 0) { throw "go test failed (exit $LASTEXITCODE)" }
	} finally {
		Set-Location $prev
	}
}

if (-not (Test-Path $exe)) { throw "executable not built: $exe (pass -SkipBuild after building manually)" }

Write-Host "==> staging $stage"
if (Test-Path $stage) { Remove-Item $stage -Recurse -Force }
New-Item -ItemType Directory -Force -Path $stage | Out-Null

# Folder / file copy lists: everything a copied folder needs at run time.
$dirs = @('assets', 'include', 'lib', 'presets', 'bin')
foreach ($d in $dirs) {
	$s = Join-Path $Root $d
	if (Test-Path $s) {
		Write-Host "    copy $d\"
		Copy-Item $s (Join-Path $stage $d) -Recurse -Force
	}
}

$files = @('tela-h3-gui.exe', 'tela-h3.cmd', 'tela-h3.ps1', 'LICENSE', 'THIRD_PARTY_NOTICES.txt', 'README.md')
foreach ($f in $files) {
	$s = Join-Path $Root $f
	if (Test-Path $s) {
		Copy-Item $s $stage -Force
	} elseif ($f -ne 'tela-h3-gui.exe' -and $f -ne 'README.md') {
		Write-Warning "missing $f"
	}
}

# Developer documentation ships too: it pins model versions and download URLs.
$dev = Join-Path $src 'DEVELOPMENT_LOG.md'
if (Test-Path $dev) { Copy-Item $dev $stage -Force }

# Runtime folders: empty, created on first use by the app.
foreach ($d in @('models\diffusion_models', 'models\text_encoders', 'models\vae', 'models\loras', 'outputs', 'prompts', 'cache')) {
	New-Item -ItemType Directory -Force -Path (Join-Path $stage $d) | Out-Null
}

# The engine's own runtime files must be present for a machine without the
# Visual C++ redistributable. ffmpeg.exe is bundled for video thumbnail preview.
$need = @('tela.exe', 'tela.dll', 'aria2c.exe', 'ffmpeg.exe', 'msvcp140.dll', 'msvcp140_atomic_wait.dll', 'vcruntime140.dll', 'vcruntime140_1.dll')
foreach ($n in $need) {
	if (-not (Test-Path (Join-Path $stage (Join-Path 'bin' $n)))) { throw "missing required runtime file: bin\$n" }
}

if ($IncludeModels) {
	Write-Host '==> copying weights (this can take a while)'
	foreach ($d in @('diffusion_models', 'text_encoders', 'vae', 'loras')) {
		$s = Join-Path $Root (Join-Path 'models' $d)
		if (Test-Path $s) {
			Copy-Item $s (Join-Path $stage (Join-Path 'models' $d)) -Recurse -Force
		}
	}
}

# Sanity check: the packaged engine must start on its own.
Write-Host '==> checking the packaged engine starts'
Push-Location $stage
try {
	# tela.exe is a console program, so its version lands in the captured output.
	# tela-h3-gui.exe is built with -H windowsgui and has no attached console, so
	# only its presence can be verified here.
	$engineOut = & (Join-Path $stage 'bin\tela.exe') --version 2>&1
	Write-Host "    $($engineOut | Select-Object -First 1)"
	if (-not (Test-Path $exe)) { throw "packaged GUI missing: $exe" }
	$guiSize = [math]::Round((Get-Item $exe).Length / 1MB, 2)
	Write-Host "    tela-h3-gui.exe present ($guiSize MB); check it with: tela-h3-gui.exe --version"
} finally {
	Pop-Location
}

if ($Zip) {
	$zipPath = Join-Path $Out "$name.zip"
	Write-Host "==> zipping $zipPath"
	if (Test-Path $zipPath) { Remove-Item $zipPath -Force }
	Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $zipPath -CompressionLevel Optimal
	$size = [math]::Round((Get-Item $zipPath).Length / 1MB, 1)
	Write-Host "    $zipPath ($size MB)"
}

Write-Host ''
Write-Host "release ready: $stage"