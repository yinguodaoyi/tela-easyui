# Tela EasyUI

**面向 [Tela](https://github.com/sfumato-ai/tela) / MiniMax-H3 的 Windows 便携图形界面。无需安装、无需配置，解压即用。**

- **界面程序：** `Tela-EasyUI.exe`（Windows 10/11 x64）
- **版本：** `0.1.3`（GUI）· `tela 0.5.22 (abi v5)`（内置引擎）
- **许可证：** 见 `LICENSE` 与 `THIRD_PARTY_NOTICES.txt`

> English: see [README.md](README.md)

## 为什么是 Tela EasyUI

- **直接使用：** 绿色/便携包，复制整个文件夹后双击 `Tela-EasyUI.exe` 即可运行。
- **无需配置环境：** 不需要安装 Go/Python/ComfyUI；已附带 VC++ 运行库 DLL。
- **内置模型下载：** 缺模型时可在界面内下载（默认 Hugging Face，中国大陆可选 ModelScope），支持断点续传（`aria2c`）。
- **常用工作流集中：** 图片生成、参考视频（Ref2V）、首尾帧视频（FL2V）、视频放大。

## 系统要求

| 项目   | 要求                                              |
| ---- | ----------------------------------------------- |
| 操作系统 | Windows 10 / 11（x64）                            |
| 显卡   | NVIDIA RTX 30 系或更新（12 GB 显存实测可跑；显存越小越慢）         |
| 驱动   | 支持 CUDA 13 的较新 NVIDIA 驱动                        |
| 磁盘   | 引擎约 0.7 GB + 模型空间（H3 核心约 60 GB；全部超分模型可选约 13 GB） |

已在 Windows 11 + RTX 3080 Ti（12 GB）上验证。

## 快速开始（无需配置）

1. 解压/复制整个文件夹（例如 `D:\Tela-EasyUI`）。
2. 运行 `Tela-EasyUI.exe`。
3. 首次运行如提示缺模型，点击 **下载缺失模型**（中国大陆用户可勾选 ModelScope）。
4. 选择工作流，填写提示词/素材，点击 **开始生成**。
5. 结果自动保存到 `outputs\`，文件名自动编号（不会覆盖）。

## 工作流

- **图片**：文生图，可选参考图（输出 PNG）。
- **Ref2V 参考视频**：参考图/视频/音频驱动的视频生成。
- **FL2V 首尾帧**：首帧/尾帧引导视频生成（首尾帧可留空，留空即文生视频）。
- **视频放大**：RelayVSR x2/x4、SeedVR2 3B INT8 x2/x4。

## 模型（按需下载）

程序只识别精确文件名，只下载缺失项；也可复用已配置的 ComfyUI 模型目录中的现有模型。

| 用途                           | 文件                                                                                     | 大小（约）     |
| ---------------------------- | -------------------------------------------------------------------------------------- | ---------:|
| Ref2V 主模型                    | `minimax_h3_ref2va_pruned_int8_convrot.safetensors`                                    | 19.5 GB   |
| FL2VA 主模型                    | `minimax_h3_fl2va_pruned_int8_convrot.safetensors`                                     | 19.5 GB   |
| 文本编码器（HF 默认）                 | `qwen3vl_32b_minimax_h3_int4.safetensors`                                              | 13.7 GB   |
| 文本编码器（大陆镜像）                  | `qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors`                                         | 14.6 GB   |
| 视频 VAE                       | `minimax_h3_video_vae_int8_convrot.safetensors`                                        | 2.6 GB    |
| 音频 VAE                       | `minimax_h3_audio_vae_fp32.safetensors`                                                | 0.6 GB    |
| Ref2V 加速 LoRA（可选）            | `minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors`                           | 1.9 GB    |
| FL2V 加速 LoRA 8-step（可选）      | `minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors`                            | 1.9 GB    |
| FL2V 加速 LoRA 4-step 768p（可选） | `minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors`                       | 1.9 GB    |
| RelayVSR x2/x4（可选）           | `relayvsr_x2_lightx2v_int8_convrot.safetensors`、`relayvsr_x4_int8_convrot.safetensors` | 各约 4.8 GB |
| RelayVSR VAE（可选）             | `relayvsr_flash_vae_x2_fp32.safetensors`、`relayvsr_flash_vae_x4_fp32.safetensors`      | 各约 120 MB |
| SeedVR2 3B INT8（可选）          | `seedvr2_3b_int8_convrot.safetensors`                                                  | 约 3.0 GB  |
| SeedVR2 VAE（可选）              | `seedvr2_ema_vae_fp16.safetensors`                                                     | 约 456 MB  |

精确上游来源、固定版本/commit 与 SHA-256 校验值见 `DEVELOPMENT_LOG.md`。

## 说明

- 输出视频帧率统一规范为 24 fps。
- 首帧/尾帧是关键帧（`--first-frame/--last-frame`），不是提示词里的 `<Picture N>`；`<Picture/Video/Audio N>` 仅指参考素材。
- 同一台机器不要并发运行真实渲染任务。
- 配置保存在程序旁的 `telah3-config.json`；模型/输出/提示词保存在所选工作目录下。

## 常见问题

- **缺模型：** 在界面里点“下载缺失模型”。
- **下载慢/失败：** 在下载窗口切换 Hugging Face / ModelScope；支持断点续传。
- **显卡/驱动问题：** 请确认安装了支持 CUDA 13 的 NVIDIA 驱动。
- **出现黑色控制台窗口：** 请使用 `Tela-EasyUI.exe`（GUI 构建）。

## 开发者

- 源码：`go project/`（Go + `lxn/walk`）
- 构建（Windows GUI，无控制台）：见 `go project/ARCHITECTURE.md`
- 打包脚本：`go project/release.ps1`
- 变更记录：`go project/DEVELOPMENT_LOG.md`
