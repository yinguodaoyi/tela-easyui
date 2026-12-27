# Architecture and developer handoff

Last updated: 2026-12-30  
Application version: `0.1.6` (GUI)  
Bundled engine verified in this workspace: `sfumato tela 0.6.3 (abi v5)` (`cu134`)

## Product overview

Tela Easy UI is a portable Windows front end for Tela's MiniMax H3 workflows. The user selects a workflow, supplies media and settings, and the app builds and runs a Tela command. The intended distribution is a ZIP that can be extracted and run without installing Go or modifying a ComfyUI installation.

Current workflows:

- Image generation, with optional reference images.
- Reference video generation.
- First/last-frame video generation.
- Video upscaling with RelayVSR x2/x4 and SeedVR2 3B INT8 x2/x4.

The UI supports Chinese and English. Output video frame rate is normalized to 24 fps.

## Source-of-truth folders

The GitHub working copy is `D:\tela\tela-easyui`; Go source is in `D:\tela\tela-easyui\go project`. Built test/runtime exe is copied to `D:\tela\Tela-EasyUI.exe` (and `D:\tela\tela-h3-gui.exe` as compatibility name). Portable release is assembled into `D:\tela\release\Tela-EasyUI-<version>-win64\` (zip optional).

The older legacy source tree that used to live at `D:\tela\go project` (v0.0.1 baseline) was removed from the working area on 2026-12-16 after being backed up to `D:\tela\backups\go-project-legacy-0.0.1-20261216-002747.zip` (29 files). Do not recreate or build from that location; use `D:\tela\tela-easyui\go project` as the only active source.

Note: `release.ps1` defaults `$Root` to `D:\tela\tela-easyui` and derives its source as `$Root\go project`; output goes to `D:\tela\release` by default.

## Code map

| Path | Responsibility |
| --- | --- |
| `main.go` | Walk main window, workflow navigation, shared generation controls, state synchronization, app startup and shutdown. |
| `pages.go` | Image/reference-video/first-last-frame pages, media selectors, prompt editors (template/wizard/save/load), and reusable grouped panels. |
| `prompt_wizard.go` | Step-by-step prompt wizard for Ref2V/FL2V/Image; generates H3-style prompt text (Ref2V/FL2V six sections). |
| `upscale.go` | Upscale page controls, model/scale selection, input-dimension lookup, and UI-to-plan adapter. |
| `tiles.go` | Clickable/drag-and-drop media cards, thumbnails, preview/playback, and custom card painting. |
| `run.go` | Render request collection, command planning adapter, Tela process lifecycle, output logging/progress, output naming, and 24 fps post-processing. |
| `downloader.go` | Download dialog and process/progress UI. Model catalog and asset URL logic are adapters to `internal/core`. |
| `settings_dialog.go` | Settings, environment check, command preview, and language-restart dialogs. |
| `widgets.go` | Shared Walk layout/control helpers, dark text/input helpers, path pickers, and command quoting helpers. |
| `config.go` | Thin aliases/adapters that preserve the desktop layer's existing names while delegating storage and normalization to core. |
| `internal/core/config.go` | Settings/UI state types, defaults, merge/normalization, config file paths, and JSON persistence. |
| `internal/core/models.go` | Model catalog, missing-asset filtering (`ModelPresent`/`MissingAssets`/`ModelDoctorVisible`), source selection, and downloader discovery. |
| `internal/core/model_resolve.go` | Single deterministic model resolver (precision ranking, safetensors header detection, tokenizer discovery, `BuildComponentArgs`, `ComponentFingerprint`, `ModelKey`/`FindModelFile`). Walk-free. |
| `internal/core/model_scan.go` | Recursive model scan (`ScanModelRoots` skipping symlinks/cache dirs), `MergeModelPaths` dedup/pruning, precision-aware same-volume `LinkDiscoveredModels` (under `<WorkDir>/models` only). |
| `internal/engine/serve/backend_local.go` | Local `tela serve` lifecycle/options (`--start-free --offline`, `serveLoraArgs`, `buildServeExtraArgs`, bare `model` ID via `checkpointModelID`). |
| `internal/engine/serve/models_view.go` | Cross-drive `--models` view bridge for serve lazy checkpoint lookup (`serveModelsDirForCheckpoint` + native NTFS junction via `DeviceIoControl` under `<WorkDir>/.serve_models`). |
| `internal/engine/router/router.go` | Session router with `SessionKey` (checkpoint/LoRA schedule/`ComponentSig`/`UseServe`), serve close/restart on `ComponentSig` change, and ledger-gate fallback to one-shot via `Options.BuildOneshotPlan`. |
| `internal/core/upscale.go` | UI-independent upscale request validation and Tela render plan construction. |
| `release.ps1` | Portable package assembly from the GitHub working copy (`D:\tela\tela-easyui` by default): builds GUI, stages runtime files, creates release folder/zip. |

## UI/core boundary

`internal/core` must remain independent of Walk. Keep window controls, events, localized labels, progress widgets, and process interaction in the desktop package. Convert UI state to plain Go request values before calling core functions. Core functions should return plain values/errors so they can be checked without opening a window.

Model catalog/discovery/download URL selection and upscale planning have already moved into core. H3 generation planning and command construction remain in `run.go`; extracting that logic into core is a future decoupling task.

## Model lookup and downloads

- Existing models in the configured ComfyUI models directory and in `Settings.ModelPaths` (populated by recursive scan) are reused where supported.
- Tela-owned downloaded models are stored beneath the configured work directory's `models` folder; the app never writes into ComfyUI folders (including `ComfyUI-Shared`).
- The downloader uses ModelScope when the user selects the Mainland China option and Hugging Face otherwise, and supports resumable transfers through aria2/curl discovery.
- Upscaler catalog and model paths are in `internal/core/models.go`; command planning is in `internal/core/upscale.go`.
- Keep model filenames, expected sizes, repositories, and download URLs in sync with `DEVELOPMENT_LOG.md` when updating model assets.

### Unified model resolution invariant (cross-drive)

- `internal/core/model_resolve.go` is the single source of truth for resolving checkpoint, text encoder, video VAE (encode/decode), audio VAE, image VAE, tokenizer, LoRAs and derived `--quant` flags. Both `ModelPresent` / `MissingAssets` ("Download missing models") and `buildPlan` (`run.go`) and `serve.LocalBackend` call into this resolver / `FindModelFile` / `BuildComponentArgs`.
- **Invariant:** whatever scan and `MissingAssets` treat as present must also resolve via explicit paths for rendering, in both one-shot `render` and `serve`, cross-drive included. Never rely on the engine's internal directory search for discovered models.
- `Settings.ModelPaths` is persisted immediately after a scan completes (`saveConfig` in `settings_dialog.go`), before the dialog closes. `MergeModelPaths` drops missing files and resolves competing keys deterministically (precision rank, depth, path).
- Hard links are only created by `os.Link` on the same volume under `<WorkDir>/models` (precision-matched via canonical aliases, skipping non-H3/relayvsr/seedvr2 lookalikes); cross-volume linking never falls back to copying weights.

### Serve startup and lazy-load model resolution (tela 0.6.3)

- Local serve starts with `--start-free --offline`: `/health` becomes `ready` in ~2 s with `vram_loaded:false`, weights load lazily on first job, and offline mode prevents online `taeh3_decoder`/asset fetches. One-shot `render` also passes `--offline`.
- `buildServeExtraArgs` always passes explicit absolute `--text-encoder`, `--video-vae`, `--video-vae-decode`, `--audio-vae` (`NeedAudio: true` because serve `/v1/models` `capabilities` are fixed from startup flags) and `--tokenizer` (plus optional `--image-vae` and `--quant`).
- `serveLoraArgs` emits `--lora none` when `LoraFile == ""` to suppress `presets/default.txt`, and otherwise emits `--lora <abs>:<weight> --spark on --sampler ... --cfg 1.0 --shift ...` plus `--knots` or `--steps` (never forces `--steps` when `knots` is set; per-job HTTP multipart has no steps override so startup schedule governs).
- Under `--start-free`, `tela serve` re-resolves the job's bare `model` name strictly at `<--models>/diffusion_models/<base>`. `serveModelsDirForCheckpoint` (`models_view.go`) ensures that path resolves to the exact resolved checkpoint: it reuses `modelsDir` when `<modelsDir>/diffusion_models/<base>` is already the same file, and otherwise creates `<WorkDir>/.serve_models/<sha256(dir)[:16]>/diffusion_models` as an NTFS directory junction (cross-volume, no admin, zero bytes copied) to `filepath.Dir(checkpoint)` via `FSCTL_SET_REPARSE_POINT` (stdlib `syscall`, fallback `os.Symlink`, never copying weights or touching ComfyUI). Removal of a stale link only uses `os.Remove` on the link itself, never `RemoveAll`.
- HTTP multipart `model` is always the bare basename (`checkpointModelID`); absolute `model` gets HTTP 400 `invalid_value` and unknown names get 404.
- Router `SessionKey` / `ComponentSig` tracks `ComponentFingerprint` when `UseServe` is set so switching checkpoint source/quantization restarts serve; `Router` ledger-gate fallback builds a full one-shot plan lazily via `Options.BuildOneshotPlan`.

## Walk theme and layout constraints

The app uses stock Walk controls and app-level Walk containers. Surfaces and custom-painted media cards can use app palette colors. LineEdit, TextEdit, and NumberEdit accept background/text colors. Native PushButtons, CheckBoxes, ComboBoxes, and TabWidget headers are substantially painted by the Windows theme; their colors cannot all be made consistent through the public Walk API alone. Replacing those visuals requires app-level custom drawing or a Windows theme integration. Do not modify Walk's source as a shortcut.

Current visual follow-ups:

- Dark grayscale surfaces and dark text-entry fields are implemented.
- Dropdowns are intentionally left with their native light background.
- Checkbox text uses adjacent light-colored labels because the native checkbox text color is not exposed.
- Selected TabWidget header text and native PushButton colors remain system-rendered; they have not been fully themed.
- The window now starts maximized. `SetSize(1830x1360)` is still applied after the UI is built, then `ShowWindow(SW_MAXIMIZE)` runs after `Show()`; this also applies to the fresh process created after a language switch.

## Build and output

Build the GitHub working copy from `D:\tela\tela-easyui\go project` and write the Windows GUI binary directly to the Tela root:

```powershell
Set-Location 'D:\tela\tela-easyui\go project'
go build -trimpath -ldflags "-H windowsgui -s -w" -o 'D:\tela\Tela-EasyUI.exe' .
```

`-H windowsgui` is required to avoid a blank console window appearing alongside the GUI. `D:\tela\tela-h3-gui.exe` is currently a compatibility copy of the same build; prefer launching `Tela-EasyUI.exe`.

Useful source checks when specifically requested:

```powershell
Set-Location 'D:\tela\tela-easyui\go project'
go test ./...
go vet ./...
```

The last build used the GUI subsystem and produced both root executables with the same size/hash. No live visual verification of the startup size was completed.

## Version and release maintenance

- Current app version is defined in `envcheck.go` as `appVersion`; keep README/release metadata in sync when it changes.
- `release.ps1` packages from the GitHub working copy root (`D:\tela\tela-easyui` default), source in `go project`, and stages a portable folder named `Tela-EasyUI-<version>-win64`.
- The release package should include runtime files, app assets, notices, and documentation, but not machine-specific config, generated outputs, caches, prompts, or model weights unless explicitly requested.
- Before a real release, confirm bundled `bin\tela.exe --version` and record it in README/release notes.

## 2026-12-16 UI changes (0.1.3 working)

- Prompt editor: added “Save prompt / Load prompt” (Windows dialog) next to template/wizard; saves to `<WorkDir>\prompts\saved\<FilePrefix><0001>.txt` (prefix from main window file prefix). `UIState.PromptSaveNext` persisted in `telah3-config.json`.
- Win11 visual compatibility: app manifest embedded (`telah3.exe.manifest`), prefers `Segoe UI Variable` with fallback; applies DWM rounded corners + dark title bar when supported (no-op otherwise).
- Media reference areas: replaced TabWidget page tabs with button selectors (same behavior) to improve dark-theme readability.
- Removed disabled “本次输出 / Output” preview row; `refreshOutputPreview()` kept as no-op for call sites.
- Prompt wizard: added step-by-step wizard (`prompt_wizard.go`) for Ref2V/FL2V/Image. Ref2V/FL2V support S1/S2 (S2 optional), up to 2 refs per subject, optional scene ref, optional audio ref/use, action+micro-expression, multi-line dialogue (`S1:`/`S2:`), and generate H3 six-section prompts. FL2V wizard explicitly distinguishes first/last frame keyframes from `<Picture N>` reference assets.
- Application icon: `Tela EasyUIico.ico` embedded via `telah3.rc` -> `rsrc_windows_amd64.syso`.

## 2026-12-17 startup/defaults changes

- Default interface language is English; a saved Chinese choice is restored on the next launch.
- Every startup, including the restarted process after a language switch, maximizes the main window with `ShowWindow(SW_MAXIMIZE)`.
- Default output filename prefix is `tela-easyui-`; custom prefixes already saved in config are preserved.
- The window icon is applied with `mw.SetIcon()` from the embedded resource (ICO fallback), so it appears in the title bar and taskbar.
- Settings/environment-check directory labels use the shared light-gray dark-text helper.
- `release.ps1` stages only runtime/docs/assets, rejects machine config and generated data, writes its temp exe under `D:\tela\release`, and builds the zip with .NET `ZipFile`.

## Next work

1. Smoke-test prompt wizard on Windows (all steps/back/skip/generate, S1/S2 refs, audio refs, FL2V keyframe-vs-reference guidance, dropdown widths).
2. Smoke-test prompt save/load (save dialog path/name change, overwrite confirm, load `.txt`, prefix/next-number behavior).
3. Confirm Win11 rounded corners/dark title bar on target machines; icon display is now applied in code, but Windows icon cache can still require a fresh launch.
4. Continue extracting H3 render planning from `run.go` into `internal/core` before large UI redesigns.
5. If requested, add per-step graphic illustrations to wizard (needs image assets/resource strategy).
