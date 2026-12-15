# MiniMax-H3 Video Generation · tela-h3-gui

绿色版（便携版）：整个文件夹复制到任意目录即可运行，不需要安装，不写入系统目录。
Portable (green) build: copy this folder anywhere and run it — no installer, nothing is written outside the folder.

- 界面程序 / GUI：`tela-h3-gui.exe`
- 渲染引擎 / Engine：`bin\tela.exe`（sfumato tela 0.5.20, abi v5）
- 版本 / Version：0.0.1（`tela-h3-gui.exe --version`）

---

## 1. 系统要求 / Requirements

| 项目   | 要求                                                           |
| ---- | ------------------------------------------------------------ |
| 操作系统 | Windows 10 / 11 x64                                          |
| 显卡   | NVIDIA RTX 30 系或更新（12 GB 显存实测可跑；显存越小越慢）                      |
| 驱动   | 支持 CUDA 13 的较新驱动（实测 610.88）                                  |
| 磁盘   | 引擎约 0.7 GB；模型全部下载约 60 GB（见下）                                 |
| 运行库  | 已随包附带（`bin\msvcp140*.dll`、`vcruntime140*.dll`），无需另装 VC++ 运行库 |

已在 RTX 3080 Ti 12 GB + Windows 11 上验证。

## 2. 快速开始 / Quick start

1. 把整个文件夹复制到目标位置（例如 `D:\tela`）。
2. 双击 `tela-h3-gui.exe`。
3. 第一次运行会提示缺少模型：点 **下载缺失模型 / Download models**。
   - 默认从 HuggingFace 下载；中国大陆用户勾选 **在中国大陆** 改用 ModelScope。
   - 下载支持断点续传（内置 `bin\aria2c.exe`），进度显示在日志区。
4. 模型齐了以后，在 **参考模型 / First+Last frame** 两个标签里填提示词和素材，点 **开始生成**。
5. 成品在 `outputs\`，命名形如 `h3_0001.mp4`（自动编号，不会覆盖）。

## 3. 需要哪些模型 / Which models

程序只认精确文件名，缺什么由 **下载缺失模型** 自动补齐：

| 用途                     | 文件                                                               | 大小             |
| ---------------------- | ---------------------------------------------------------------- | -------------- |
| Ref2V 主模型              | `minimax_h3_ref2va_pruned_int8_convrot.safetensors`              | 19.5 GB        |
| FL2VA 主模型              | `minimax_h3_fl2va_pruned_int8_convrot.safetensors`               | 19.5 GB        |
| 文本编码器                  | `qwen3vl_32b_minimax_h3_int4.safetensors`（大陆镜像为 NVFP4 AWQ）       | 13.7 / 14.6 GB |
| 视频 VAE                 | `minimax_h3_video_vae_int8_convrot.safetensors`                  | 2.6 GB         |
| 音频 VAE                 | `minimax_h3_audio_vae_fp32.safetensors`                          | 0.6 GB         |
| Ref2V 4 步 LoRA（可选）     | `minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors`     | 1.9 GB         |
| FL2V 8 步 LoRA（可选）      | `minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors`      | 1.9 GB         |
| FL2V 4 步 768p LoRA（可选） | `minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors` | 1.9 GB         |

下载来源、SHA-256 校验值和版本基线见 `DEVELOPMENT_LOG.md`。

## 4. 目录结构 / Layout

```
<tela>\
├─ tela-h3-gui.exe        界面程序
├─ tela-h3.cmd / .ps1     命令行入口（可选）
├─ bin\                   tela.exe、tela.dll、CUDA 运行库、C++ 运行库、aria2c.exe
├─ models\                下载的权重（diffusion_models / text_encoders / vae / loras）
├─ assets\ include\ lib\ presets\   引擎自带资源
├─ outputs\               生成的视频
├─ prompts\               每次渲染的提示词存档
├─ cache\                 引擎缓存与显存溢出（spill）
├─ telah3-config.json     本机设置（自动生成，可删除恢复默认）
└─ DEVELOPMENT_LOG.md     模型版本 / 下载地址 / 测试记录
```

所有写入都发生在本文件夹内；不会碰 `C:\Users`，也不会改动其它目录。
如果你本机已有 ComfyUI，可在 **设置** 里把 `ComfyUI 模型目录` 指向它，程序会只读复用那里的权重。

## 5. 生成参数 / Settings that matter

- **参考模型（Ref2V）**：最多 5 张图 + 5 段视频 + 5 段音频作为参考，提示词里用 `<Picture 1>`、`<Video 1>`、`<Audio 1>` 指代。
- **首尾帧（FL2VA）**：可给首帧、尾帧，也可只写提示词做文生视频。
- **生成图片（T2I）**：参考图 + 提示词生成单张 PNG（单帧、无音轨）；可用 FL2V 加速 LoRA。
- **时长**：按秒（默认）或按帧；24 fps，帧数自动取 `17k+5`，上限 60 秒（图片模式固定单帧）。
- **分辨率 / 方向**：预设按 `宽x高` 显示，预设只决定像素量；“方向”可选横屏 16:9 / 竖屏 9:16 / 方形 1:1（自动则跟随参考图，默认 16:9）。
- **显存上限**：可限制 tela 占用的显存（`--vram-budget`，自动/3–24 GB）；显存紧张时会流式加载并溢出到 `cache\spill`，而不是直接 OOM。
- **加速 LoRA**：每个标签只列出与当前模式匹配的 LoRA；选 “不使用加速 LoRA” 回到原生 25 步（更慢、细节更足）。
  FL2V 的 4 步 768p LoRA 按 1344×768 训练，接近 768p 时画质最好。
- **输出**：`outputs\` + 前缀自动编号（视频 `.mp4`，图片 `.png`）；点 “打开输出目录” 直接查看。

## 6. 命令行 / Command line

```
tela-h3.cmd t2v    --prompt "Rainy neon street, a cat crossing." --frames 73
tela-h3.cmd i2v    --first-frame D:\pics\start.png --prompt "Slow push-in." --frames 73
tela-h3.cmd ref2v  --ref "D:\pics\face.png:0.92mp" --prompt "@D:\docs\prompt.txt" --frames 73
tela-h3.cmd t2v -Fast --prompt "Quick preview." --frames 22 --size 640x384
```

`-Fast` 使用 FL2V 4 步 768p LoRA。其余参数原样传给 tela。

## 7. 自检 / Self-test

```
tela-h3-gui.exe --version
tela-h3-gui.exe --selftest-download
tela-h3-gui.exe --selftest-render --mode fl2va --frames 22 --size 640x384
tela-h3-gui.exe --selftest-render --mode ref2v --frames 22 --size 640x384
tela-h3-gui.exe --selftest-render --mode fl2va --frames 22 --size 640x384 --lora minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors
tela-h3-gui.exe --selftest-render --mode image --size 0.92mp --orientation 9:16 --vram 8gb
```

结果写在 `outputs\selftest.log`（含完整命令、耗时、退出码）。

## 8. 常见问题 / Troubleshooting

- **提示缺少运行库 / “tela.exe 无法启动”**：确认 `bin\` 里有 `msvcp140.dll`、`msvcp140_atomic_wait.dll`、`vcruntime140.dll`、`vcruntime140_1.dll`；或安装 [VC++ 2015-2022 x64](https://aka.ms/vs/17/release/vc_redist.x64.exe)。
- **视频素材没有缩略图**：缩略图需要 `ffmpeg.exe`（可选）。把 `ffmpeg.exe` 放进 `bin\` 或加入 PATH 即可；不影响渲染。
- **下载很慢或失败**：大陆用户勾选 “在中国大陆” 走 ModelScope；中断后重新点下载会自动续传。
- **显存不足 / 速度很慢**：降低分辨率或时长；`cache\` 是溢出目录，别删到一半。
- **环境检查**：顶部 **检查环境** 会跑 `tela doctor`，列出 GPU、模型、编码器、VAE、LoRA、ffmpeg 的状态。

## 9. 许可 / License

- 本 GUI 与打包脚本：见 `LICENSE`。
- `tela` 引擎及其依赖（CUTLASS、FFmpeg、CUDA 运行库、nlohmann/json 等）：见 `THIRD_PARTY_NOTICES.txt`。
- 模型权重：MiniMax-H3 Community License（下载即同意），由用户自行从 HuggingFace / ModelScope 获取。