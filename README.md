<div align="center">

# Tela-EasyUI

**A portable, zero-UI-overhead native Windows desktop GUI for [`sfumato-ai/tela`](https://github.com/sfumato-ai/tela) and MiniMax-H3.**

[![Release v0.1.6](docs/assets/badges/release.svg)](https://github.com/yinguodaoyi/tela-easyui/releases)
[![Windows x64](docs/assets/badges/platform.svg)](https://github.com/yinguodaoyi/tela-easyui/releases)
[![Built with Go/Win32](docs/assets/badges/built-with-go.svg)](https://golang.org/)
[![Apache-2.0](docs/assets/badges/license.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md)

<br/>

<img src="docs/assets/screenshot-hero.png" alt="Tela-EasyUI Screenshot" width="820"/>

</div>

---

## ✨ What is Tela-EasyUI?

**Tela-EasyUI** is a lightweight desktop application written in **Go** that wraps the powerful command-line inference engine [`sfumato-ai/tela`](https://github.com/sfumato-ai/tela) and **MiniMax-H3** in an intuitive, beginner-friendly graphical interface.

It is built as a **portable Windows app**: extract the ZIP and run it. No Python, no ComfyUI node setup, no CLI arguments to memorize.

> 中文说明：见 [README.zh-CN.md](README.zh-CN.md)

## 🚀 Key Features & Advantages

- **📦 Zero Python, truly portable** — no Python version conflicts, virtual environments, or node graphs. Unzip and launch `Tela-EasyUI.exe`.
- **🎮 Native Win32 GUI, no browser GPU tax** — built on native Windows controls rather than Electron/WebView/Gradio. There is no browser compositor competing for VRAM; GPU memory goes to inference, not to drawing the interface.
- **🌐 Built-in model downloader with dual mirrors** — missing H3 weights and acceleration LoRAs are detected and fetched into the right folders. Use Hugging Face by default, or switch to ModelScope for faster downloads in mainland China. Downloads resume after interruption (`aria2c`).
- **💾 Reuse existing ComfyUI models** — recursively scan any folder to reuse existing weights: discovered paths are saved immediately and shared by **Download models**, **one-shot render**, and **serve**; zero-space hard links on the same drive, absolute paths on other drives with **no cross-drive copying**.
- **🎬 Full MiniMax-H3 workflow suite** — complex `tela` flags become clear visual controls:
  - **Text-to-Image / Image-to-Image** (single PNG output, optional reference images)
  - **Reference-to-Video** (image, video and audio references, S1/S2 speakers)
  - **First & Last Frame Control** for guided video generation
  - **AI Video Upscaling** with RelayVSR x2/x4 and SeedVR2 3B INT8 x2/x4
- **🪄 Built-in prompt wizard** — no need to memorize prompting or cinematography jargon. Step-by-step selections build professional H3 prompts (shot size, camera angle, movement, lens, lighting, action chain, micro-expression, dialogue, soundscape).
- **🛠 Practical details** — auto-numbered outputs (never overwritten), prompt save/load, VRAM cap, orientation/size linkage, seed control, and EN/ZH UI.

## 📊 Why Choose Tela-EasyUI?

| Feature           | Raw CLI (`tela`)            | WebUI / ComfyUI                        | **Tela-EasyUI**                                  |
|:----------------- |:--------------------------- |:-------------------------------------- |:------------------------------------------------ |
| Environment setup | Manual CLI & paths          | Python + dependencies + nodes          | **Zero-config portable ZIP**                     |
| UI VRAM overhead  | `0 MB`                      | Browser GPU process (~500 MB – 1.5 GB) | **~0 MB (native Win32)**                         |
| Model management  | Manual download & placement | Manual download & placement            | **Auto-download + dual mirrors + recursive scan / hard-link reuse** |
| Ease of use       | Steep learning curve        | Complex node graphs                    | **Intuitive GUI + prompt wizard**                |
| Portability       | Machine-dependent           | Install required                       | **Copy the folder and run**                      |

## 🏁 Quick Start (No Configuration)

1. Download the latest portable archive from the [Releases page](https://github.com/yinguodaoyi/tela-easyui/releases) and extract it anywhere on Windows.
2. Double-click `Tela-EasyUI.exe`.
3. If prompted about missing models, click **Download models** (choose **Mainland China** only if you want ModelScope).
4. *(Optional)* In **Settings**, use **Recursive scan** to reuse existing model weights from any folder (paths saved immediately; same-drive hard links, cross-drive absolute paths with no copying — works in both one-shot and serve).
5. Pick a workflow, optionally open **Prompt Wizard**, fill in media, then click **Start generation**.
6. Outputs are saved to `outputs\` with auto-numbered filenames — no overwrite.

> On first launch the window opens maximized in English. If you switch to Chinese in **Settings**, the choice is remembered for the next launch. The default output filename prefix is `tela-easyui-`.

## Requirements

| Item   | Requirement                                                                          |
| ------ | ------------------------------------------------------------------------------------ |
| OS     | Windows 10 / 11 (x64)                                                                |
| GPU    | NVIDIA RTX 30 series or newer (12 GB VRAM tested; lower VRAM is slower)              |
| Driver | Recent NVIDIA driver with CUDA 13 support                                            |
| Disk   | ~0.7 GB for the engine + model space (H3 core ~60 GB; all upscalers ~13 GB optional) |

Tested on Windows 11 + RTX 3080 Ti (12 GB). The package bundles the required Microsoft C++ runtime DLLs, so no separate VC++ install is needed.

## Models (Downloaded on Demand)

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

Upstream sources, pinned revisions and SHA-256 checksums: `DEVELOPMENT_LOG.md`.

### Cross-drive and multi-ComfyUI reuse

- **One resolver everywhere:** **Download models** (`MissingAssets`), one-shot `render`, and `serve` share a single model resolver. Weights found by scan that pass the missing-model check are passed to the engine by explicit absolute path — on any drive, in any nested folder.
- **Never copies weights across drives:** same-volume models get precision-matching hard links under `<WorkDir>\models`; cross-drive models live only as `ModelPaths` entries in `telah3-config.json` and are never copied or written into ComfyUI folders.
- **Serve cross-drive lazy loading:** `serve` starts offline with `--start-free --offline` (ready in seconds, no eager VRAM preload, no online decoder auto-download) and bridges cross-drive checkpoints on the first request via lightweight NTFS junctions under `<WorkDir>\.serve_models`. Base sessions start with `--lora none` so the engine's `presets/default.txt` is not loaded accidentally.

## 📝 Notes

- Output video FPS is normalized to 24 fps.
- First/last frames are keyframes (`--first-frame/--last-frame`), **not** `<Picture N>` prompt tags. `<Picture/Video/Audio N>` refers only to reference assets.
- Do not run multiple real renders concurrently on the same machine.
- Settings are stored in `telah3-config.json` next to the executable; models/outputs/prompts live under the selected work folder.

## ❓ Troubleshooting

- **Missing models** → if weights already exist on another drive or in an existing ComfyUI folder, run **Recursive scan** in Settings first; use **Download models** only for what is still missing. If the dialog says models are ready via absolute paths and `tela doctor` may report errors, that only means the standalone `tela doctor` CLI cannot see custom paths — GUI generation is unaffected.
- **Slow/failed downloads** → switch Hugging Face / ModelScope in the download dialog; transfers resume.
- **GPU/driver errors** → install a recent NVIDIA driver with CUDA 13 support.
- **Black console window** → launch `Tela-EasyUI.exe` (the GUI subsystem build).

## 🧑‍💻 For Developers

- Source: `go project/` (Go + `lxn/walk`)
- Architecture and build notes: `go project/ARCHITECTURE.md`
- Change history / model pins: `go project/DEVELOPMENT_LOG.md`
- Release packaging: `go project/release.ps1`
- GUI version: `0.1.6`; bundled engine: `sfumato tela 0.6.3 (abi v5)` (`cu134`)

## 🙏 Acknowledgments

Powered by [sfumato-ai/tela](https://github.com/sfumato-ai/tela) and MiniMax-H3.

## 📄 License

Licensed under the [Apache License 2.0](LICENSE).

## 👤 About the Author

I'm a Grade 10 high school student in Canada, and this is my first officially released application. I built Tela-EasyUI to lower the barrier to AI tools so that more people can use them conveniently. If you have any ideas or feedback about this project, feel free to leave a comment — suggestions and corrections are very welcome.
