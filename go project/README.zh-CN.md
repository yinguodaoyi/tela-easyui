<div align="center">

# Tela-EasyUI

**面向 [`sfumato-ai/tela`](https://github.com/sfumato-ai/tela) 与 MiniMax-H3 的便携、零界面显存占用的原生 Windows 桌面 GUI。**

[![Release v0.1.7](docs/assets/badges/release.svg)](https://github.com/yinguodaoyi/tela-easyui/releases)
[![Windows x64](docs/assets/badges/platform.svg)](https://github.com/yinguodaoyi/tela-easyui/releases)
[![Built with Go/Win32](docs/assets/badges/built-with-go.svg)](https://golang.org/)
[![Apache-2.0](docs/assets/badges/license.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md)

<br/>

<img src="docs/assets/screenshot-hero.png" alt="Tela-EasyUI 界面截图" width="820"/>

</div>

---

## ✨ Tela-EasyUI 是什么？

**Tela-EasyUI** 是用 **Go** 编写的轻量级桌面程序，把强大的命令行推理引擎 [`sfumato-ai/tela`](https://github.com/sfumato-ai/tela) 与 **MiniMax-H3** 包装成直观、新手友好的图形界面。

它是**便携 Windows 应用**：解压即可运行。不需要 Python、不需要配置 ComfyUI 节点，也不用记命令行参数。

> English: see [README.md](README.md)

## 🚀 核心优势

- **📦 零 Python，真正便携** —— 没有 Python 版本冲突、虚拟环境或节点图。解压后双击 `Tela-EasyUI.exe` 即可。
- **🎮 原生 Win32 GUI，不抢显存** —— 基于原生 Windows 控件，而非 Electron/WebView/Gradio 这类浏览器套壳。没有浏览器合成器占用 GPU 显存，显存全部留给推理本身。
- **🌐 内置模型下载 + 双镜像** —— 自动检测缺失的 H3 权重与加速 LoRA，并下载到正确目录。默认 Hugging Face，中国大陆可切换 ModelScope 加速；支持断点续传（`aria2c`）。
- **💾 复用已有模型权重** —— 可递归扫描任意目录复用已有权重：扫描路径立即保存，“下载缺失模型”检查、单次渲染与服务模式共用同一解析结果；同盘创建 0 占用硬链接（不复制），跨盘通过绝对路径直接使用、绝不跨盘复制。
- **🎬 完整 MiniMax-H3 工作流** —— 把复杂的 `tela` 参数变成清晰的可视化控件：
  - **文生图 / 图生图**（单张 PNG，可选参考图）
  - **参考视频生成**（图片/视频/音频参考，S1/S2 说话人）
  - **首尾帧控制** 引导视频生成
  - **AI 视频放大**：RelayVSR x2/x4、SeedVR2 3B INT8 x2/x4
- **🪄 内置提示词向导** —— 不必背提示词或摄影术语。分步选择景别、机位、运镜、镜头、灯光、动作链、微表情、对白与环境声，即可生成专业的 H3 六段式提示词。
- **🛠 实用细节** —— 输出自动编号不覆盖、提示词保存/载入、显存上限、方向/尺寸联动、随机/固定种子、中英文界面。

## 📊 为什么选择 Tela-EasyUI？

| 对比项    | 原始 CLI（`tela`） | WebUI / ComfyUI               | **Tela-EasyUI**             |
|:------ |:-------------- |:----------------------------- |:--------------------------- |
| 环境配置   | 手动命令行与路径       | Python + 依赖 + 节点              | **零配置便携 ZIP**               |
| 界面显存占用 | `0 MB`         | 浏览器 GPU 进程（约 500 MB – 1.5 GB） | **约 0 MB（原生 Win32）**        |
| 模型管理   | 手动下载与放置        | 手动下载与放置                       | **自动下载 + 双镜像 + 递归扫描/硬链接复用** |
| 易用性    | 学习曲线陡峭         | 复杂节点图                         | **直观 GUI + 提示词向导**          |
| 便携性    | 依赖本机环境         | 需要安装                          | **复制文件夹即可运行**               |

## 🏁 快速开始（无需配置）

1. 从 [Releases 页面](https://github.com/yinguodaoyi/tela-easyui/releases) 下载最新便携包，解压到任意位置。
2. 双击 `Tela-EasyUI.exe`。
3. 如提示缺少模型，点击 **下载缺失模型**（仅当想用 ModelScope 时才勾选 **中国大陆**）。
4. *（可选）* 在**设置**中使用“递归扫描指定目录”复用已有模型权重（路径立即保存；同盘硬链接不占额外空间，跨盘使用绝对路径且绝不复制，渲染与服务模式均直接可用）。
5. 选择工作流，可打开 **提示词向导**，填入素材后点击 **开始生成**。
6. 成品保存在 `outputs\`，文件名自动编号，不会覆盖。

> 首次启动会以英文界面最大化打开；在 **设置** 中切换为中文后，下次启动会自动记住。默认输出文件名前缀为 `tela-easyui-`。

## 系统要求

| 项目   | 要求                                              |
| ---- | ----------------------------------------------- |
| 操作系统 | Windows 10 / 11（x64）                            |
| 显卡   | NVIDIA RTX 30 系或更新（12 GB 显存实测可跑；显存越小越慢）         |
| 驱动   | 支持 CUDA 13 的较新 NVIDIA 驱动                        |
| 磁盘   | 引擎约 0.7 GB + 模型空间（H3 核心约 60 GB；全部超分模型可选约 13 GB） |

已在 Windows 11 + RTX 3080 Ti（12 GB）上验证。安装包已附带所需 Microsoft C++ 运行库 DLL，无需单独安装 VC++。

## 模型（按需下载）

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

精确上游来源、固定版本与 SHA-256 校验值见 `DEVELOPMENT_LOG.md`。

### 跨盘与多 ComfyUI 目录复用说明

- **模型解析全局一致**：“下载缺失模型”检查、单次渲染（`tela render`）与服务模式（`tela serve`）共用同一个模型解析器。扫描发现并通过检查的旧权重，无论在哪个盘、嵌套多深，都会以显式绝对路径传给引擎，无需移动到固定目录。
- **绝不跨盘复制权重**：同盘模型优先在 `<工作目录>\models` 下建立同精度硬链接；跨盘模型只记录 `telah3-config.json` 中的 `ModelPaths` 绝对路径，从不复制大文件，也不写入 ComfyUI 目录。若需重装或换机，删除 `ModelPaths` 或删除同盘硬链接即可。
- **服务模式跨盘懒加载**：`serve` 以 `--start-free --offline` 启动（秒级就绪、不预占显存、不联网自动下载解码器），首次请求时通过工作目录下 `.serve_models` 的轻量目录联接（NTFS Junction）找到跨盘 checkpoint；基础模型未选 LoRA 时以 `--lora none` 启动，不会意外加载引擎预设 LoRA。

## 📝 说明

- 输出视频帧率统一规范为 24 fps。
- 首帧/尾帧是关键帧（`--first-frame/--last-frame`），**不是**提示词里的 `<Picture N>`；`<Picture/Video/Audio N>` 仅指参考素材。
- 同一台机器不要并发运行真实渲染任务。
- 配置保存在程序旁的 `telah3-config.json`；模型/输出/提示词保存在所选工作目录下。

## ❓ 常见问题

- **缺模型** → 若别的盘或已有 ComfyUI 里已有权重，先在“设置 → 递归扫描”复用；确认没有再点“下载缺失模型”。若界面提示“模型已就绪（通过绝对路径发现），tela doctor 可能报错”，这只是 `tela doctor` 命令行不识别自定义路径的提示，不影响 GUI 生成。
- **下载慢/失败** → 在下载窗口切换 Hugging Face / ModelScope；支持断点续传。
- **显卡/驱动报错** → 安装支持 CUDA 13 的较新 NVIDIA 驱动。
- **出现黑色控制台窗口** → 请使用 `Tela-EasyUI.exe`（GUI 子系统构建）。

## 🧑‍💻 开发者

- 源码：`go project/`（Go + `lxn/walk`）
- 架构与构建说明：`go project/ARCHITECTURE.md`
- 变更记录 / 模型版本锁定：`go project/DEVELOPMENT_LOG.md`
- 打包脚本：`go project/release.ps1`
- GUI 版本：`0.1.7`；内置引擎：`sfumato tela 0.6.3 (abi v5)`（`cu134`）

## 🙏 致谢

由 [sfumato-ai/tela](https://github.com/sfumato-ai/tela) 与 MiniMax-H3 提供支持。

## 📄 许可证

基于 [Apache License 2.0](LICENSE) 发布。

## 👤 作者简介

我是一名加拿大 10 年级（Grade 10）高中生，这是我第一次正式发布应用软件。我希望 Tela-EasyUI 能拉低 AI 的使用门槛，让更多人可以方便地使用 AI 工具。如果你对这个软件有任何想法，欢迎留言指正。
