<#
  tela-h3.ps1 - MiniMax-H3 command line launcher for sfumato tela (Windows)

  Portable: every path is derived from this script's folder, so the whole
  directory can be copied anywhere and still works.

    <root>\bin\tela.exe        render engine (shipped with the green package)
    <root>\models              primary weight root (written by the downloader)
    <root>\cache               tela cache + spill
    <root>\outputs             rendered videos
    $env:COMFYUI_MODELS        optional read-only ComfyUI weight folder

  Usage
    .\tela-h3.ps1 [t2v|i2v|ref2v] [-Fast] <any tela render flags>

  Modes
    t2v    text -> video+audio             FL2VA + LightX2V 8-step turbo
    i2v    first/last frame -> video       FL2VA + LightX2V 8-step turbo
    ref2v  image reference -> video        Ref2VA + 4-step turbo

  -Fast  use the 4-step FL2V turbo LoRA (768p) instead of the 8-step one.
         Trained at 1344x768, so it looks best around 768p.

  Examples
    .\tela-h3.ps1 t2v   --prompt "Rainy neon street, a cat crossing." --frames 73
    .\tela-h3.ps1 i2v   --first-frame D:\pics\start.png --prompt "Slow push-in." --frames 73
    .\tela-h3.ps1 ref2v --ref "D:\pics\face.png:0.92mp" --prompt "@D:\docs\prompt.txt" --frames 73
    .\tela-h3.ps1 t2v -Fast --prompt "Quick preview." --frames 22 --size 640x384

  Any extra tela flag is passed through untouched (--size, --frames, --seed,
  --audio, --steps, --vram-budget, --crf, ...). Without a mode word, t2v is used.
#>

$ErrorActionPreference = 'Continue'

$Root = $PSScriptRoot
if (-not $Root) { $Root = Split-Path -Parent $MyInvocation.MyCommand.Path }

# --- roots: everything tela writes stays inside this folder ---------------
$comfy = $env:COMFYUI_MODELS
if (-not $comfy) {
  $local = 'D:\Comfy-Desktop\ComfyUI-Shared\models'
  if (Test-Path $local) { $comfy = $local } elseif (Test-Path (Join-Path $Root 'models')) { $comfy = Join-Path $Root 'models' }
}
$env:COMFYUI_MODELS = $comfy
$env:TELA_MODELS    = Join-Path $Root 'models'
$env:TELA_CACHE     = Join-Path $Root 'cache'
$env:TELA_SPILL_DIR = Join-Path $Root 'cache\spill'
if (-not $env:TELA_OUTPUT_DIR) { $env:TELA_OUTPUT_DIR = Join-Path $Root 'outputs' }

# --- raw arg passthrough: do NOT use param(), native-style flags must survive ---
$rest = @($args)
$fast = $false
$rest = @($rest | Where-Object { if ($_ -eq '-Fast' -or $_ -eq '-fast') { $fast = $true; $false } else { $true } })
$mode = 't2v'
if ($rest.Count -gt 0) {
  switch ($rest[0].ToLower()) {
    't2v'   { $mode = 't2v';   if ($rest.Count -gt 1) { $rest = $rest[1..($rest.Count - 1)] } else { $rest = @() } }
    'i2v'   { $mode = 'i2v';   if ($rest.Count -gt 1) { $rest = $rest[1..($rest.Count - 1)] } else { $rest = @() } }
    'ref2v' { $mode = 'ref2v'; if ($rest.Count -gt 1) { $rest = $rest[1..($rest.Count - 1)] } else { $rest = @() } }
  }
}

$common = @('--spark', 'on', '--sampler', 'euler', '--cfg', '1.0')

$fl2va   = 'minimax_h3_fl2va_pruned_int8_convrot.safetensors'
$ref2va  = 'minimax_h3_ref2va_pruned_int8_convrot.safetensors'
$lora8   = 'minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors:1.0'
$lora4fl = 'minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors:1.0'
$lora4   = 'minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors:1.0'
$knots8  = '1.0,0.976744,0.947368,0.909091,0.857143,0.782609,0.666667,0.461538,0.0'
$knots4  = '1.0,0.947368,0.857143,0.666667,0.0'

switch ($mode) {
  't2v' {
    if ($fast) { $model = @('--checkpoint', $fl2va, '--lora', $lora4fl, '--shift', '6/3', '--knots', $knots4) }
    else       { $model = @('--checkpoint', $fl2va, '--lora', $lora8,    '--shift', '6/3', '--knots', $knots8) }
  }
  'i2v' {
    if ($fast) { $model = @('--checkpoint', $fl2va, '--lora', $lora4fl, '--shift', '6/3', '--knots', $knots4) }
    else       { $model = @('--checkpoint', $fl2va, '--lora', $lora8,    '--shift', '6/3', '--knots', $knots8) }
  }
  'ref2v' { $model = @('--checkpoint', $ref2va, '--lora', $lora4, '--shift', '12/3', '--steps', '4') }
}

$telaExe = Join-Path $Root 'bin\tela.exe'
if (-not (Test-Path $telaExe)) {
  Write-Host "tela.exe not found: $telaExe" -ForegroundColor Red
  exit 2
}

Write-Host "tela-h3 [$mode$(if ($fast) {'+fast'})] -> $($model -join ' ')" -ForegroundColor DarkCyan

& $telaExe render @model @common @rest
exit $LASTEXITCODE