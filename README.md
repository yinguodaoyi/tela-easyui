# Tela EasyUI

**Portable Windows GUI for [Tela](https://github.com/sfumato-ai/tela) / MiniMax-H3. No installation, no configuration required — extract and run.**

- **GUI:** `Tela-EasyUI.exe` (Windows 10/11 x64)
- **Version:** `0.1.3` (GUI) · `tela 0.5.22 (abi v5)` (engine, bundled)
- **License:** see `LICENSE` and `THIRD_PARTY_NOTICES.txt`

> 中文说明：见 [README.zh-CN.md](README.zh-CN.md)

## Why Tela EasyUI

- **Ready to use:** portable/green package. Copy the folder anywhere and double-click `Tela-EasyUI.exe`.
- **No system setup:** no Go/Python/ComfyUI install required. VC++ runtime DLLs are bundled.
- **Built-in model downloader:** missing models can be downloaded from the GUI (Hugging Face by default; ModelScope option for Mainland China). Downloads support resume (`aria2c`).
- **Practical workflows in one place:** Image, Reference-to-Video (Ref2V), First/Last-Frame Video (FL2V), and Video Upscale.

## Requirements

| Item   | Requirement                                                                           |
| ------ | ------------------------------------------------------------------------------------- |
| OS     | Windows 10 / 11 (x64)                                                                 |
| GPU    | NVIDIA RTX 30 series or newer (12 GB VRAM tested; lower VRAM is slower)               |
| Driver | Recent NVIDIA driver with CUDA 13 support                                             |
| Disk   | ~0.7 GB for engine + space for models (H3 core ~60 GB; all upscalers ~13 GB optional) |

Tested on Windows 11 + RTX 3080 Ti (12 GB).

## Quick Start (No Configuration)

1. Extract/copy the whole folder (for example `D:\Tela-EasyUI`).
2. Run `Tela-EasyUI.exe`.
3. On first run, click **Download models** if prompted (choose **Mainland China** only if you need ModelScope).
4. Pick a workflow, fill prompt/media, click **Start generation**.
5. Outputs are saved to `outputs\` with auto-numbered filenames (no overwrite).

## Workflows

- **Image**: text-to-image, optional reference images (PNG output).
- **Ref2V**: reference-driven video generation (image/video/audio references).
- **FL2V**: first/last-frame guided video generation (first/last frame optional; can also be text-to-video).
- **Upscale**: RelayVSR x2/x4 and SeedVR2 3B INT8 x2/x4.

## Models (Downloaded on Demand)

The app recognizes exact filenames and only downloads what is missing. Existing models in a configured ComfyUI models directory can be reused.

| Purpose                                | File                                                                                    | Size (approx.) |
| -------------------------------------- | --------------------------------------------------------------------------------------- | --------------:|
| Ref2V model                            | `minimax_h3_ref2va_pruned_int8_convrot.safetensors`                                     | 19.5 GB        |
| FL2VA model                            | `minimax_h3_fl2va_pruned_int8_convrot.safetensors`                                      | 19.5 GB        |
| Text encoder (HF default)              | `qwen3vl_32b_minimax_h3_int4.safetensors`                                               | 13.7 GB        |
| Text encoder (Mainland China mirror)   | `qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors`                                          | 14.6 GB        |
| Video VAE                              | `minimax_h3_video_vae_int8_convrot.safetensors`                                         | 2.6 GB         |
| Audio VAE                              | `minimax_h3_audio_vae_fp32.safetensors`                                                 | 0.6 GB         |
| Ref2V turbo LoRA (optional)            | `minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors`                            | 1.9 GB         |
| FL2V turbo LoRA 8-step (optional)      | `minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors`                             | 1.9 GB         |
| FL2V turbo LoRA 4-step 768p (optional) | `minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors`                        | 1.9 GB         |
| RelayVSR x2/x4 (optional)              | `relayvsr_x2_lightx2v_int8_convrot.safetensors`, `relayvsr_x4_int8_convrot.safetensors` | ~4.8 GB each   |
| RelayVSR VAEs (optional)               | `relayvsr_flash_vae_x2_fp32.safetensors`, `relayvsr_flash_vae_x4_fp32.safetensors`      | ~120 MB each   |
| SeedVR2 3B INT8 (optional)             | `seedvr2_3b_int8_convrot.safetensors`                                                   | ~3.0 GB        |
| SeedVR2 VAE (optional)                 | `seedvr2_ema_vae_fp16.safetensors`                                                      | ~456 MB        |

For exact upstream sources, pinned revisions, and SHA-256 checksums, see `DEVELOPMENT_LOG.md`.

## Notes

- Output video FPS is normalized to 24 fps.
- First/last frames are keyframes (`--first-frame/--last-frame`), not `<Picture N>` prompt references. `<Picture/Video/Audio N>` refers to reference assets.
- Do not run multiple real renders concurrently on the same machine.
- The app stores settings in `telah3-config.json` next to the executable; models/outputs/prompts are stored under the selected work folder.

## Troubleshooting

- **Missing models:** use **Download models** in the app.
- **ModelScope/HF download issues:** switch source in the download dialog; downloads are resumable.
- **GPU/driver issues:** ensure an NVIDIA driver with CUDA 13 support is installed.
- **Black console window:** use `Tela-EasyUI.exe` (GUI build).

## For Developers

- Source: `go project/` (Go + `lxn/walk`)
- Build (Windows GUI, no console): see `go project/ARCHITECTURE.md`
- Release packaging: `go project/release.ps1`
- Change history: `go project/DEVELOPMENT_LOG.md`
