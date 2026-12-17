# MiniMax-H3 GUI 开发日志

本文件记录 **下载来源、版本、校验值** 与关键测试结果。上游模型或 LoRA 升级时，
先比对这里再改代码，避免“文件名没变、权重变了”导致的错配故障。

- 记录日期：2026-12-13，最后更新 2026-12-16
- 程序：`D:\tela\Tela-EasyUI.exe`（版本 0.1.3，Go 1.23.3 + lxn/walk，windowsgui；构建源码 `D:\tela\tela-easyui\go project`）
- 运行时：`sfumato tela 0.5.22 (abi v5)`（`D:\tela\bin\tela.exe --version`，2026-12-16 本地确认）；下载器：`aria2 1.37.0`（`D:\tela\bin\aria2c.exe`）
- 绿色版打包：`go project\release.ps1`（默认打包 `D:\tela\tela-easyui` -> `D:\tela\release\Tela-EasyUI-<version>-win64`）
- 上游信息查询时间：2026-12-13（HuggingFace API + ModelScope API）；2026-12-16 仅确认本地 tela 引擎版本已更新为 0.5.22

## 1. 上游仓库版本（本次锁定基线）

| 仓库 | 平台 | 版本（commit / revision） | 最后更新 |
| --- | --- | --- | --- |
| `Comfy-Org/MiniMax-H3` | HuggingFace | `4b53a35191437de05370da548e59aeabe2a5a09a`（main） | 2026-11-15 09:54 UTC |
| `sfumato-ai/MiniMax-H3-INT4` | HuggingFace | `7b3aca37f1a8447cf60e64108a0e6ae12a5cec2b`（main） | 2026-12-06 18:14 UTC |
| `Comfy-Org/MiniMax-H3` | ModelScope | `master`（内容与 HF 同步，SHA-256 一致） | 2026-11-15 |

说明：程序当前使用 `resolve/main` 和 `resolve/master`，两个镜像均可断点续传。
若需要绝对不可变下载地址，可把 `main` 换成上表 HF commit SHA
（如 `https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/4b53a35191437de05370da548e59aeabe2a5a09a/<路径>`）；
ModelScope 不对外提供 commit SHA，只能按 `master` + 下表的 SHA-256 校验。

## 2. 程序会下载的文件清单

> 路径均为仓库内路径；程序写入 `<workDir>\models\<kind>\`，绝不改动 ComfyUI 目录。
> “版本”取自文件名；SHA-256 为上游 LFS 对象哈希，可直接用 `Get-FileHash -Algorithm SHA256` 校验。

| # | 用途 | 文件名 | 大小（字节） | SHA-256 |
| - | --- | --- | --- | --- |
| 1 | Ref2V 主模型（INT8, pruned） | `minimax_h3_ref2va_pruned_int8_convrot.safetensors` | 20,970,379,616 | `9255f52b6677845ad238f20dfaafa94727053694127ab7f255c048f0f9365779` |
| 2 | FL2VA 主模型（INT8, pruned） | `minimax_h3_fl2va_pruned_int8_convrot.safetensors` | 20,970,379,616 | `e889202c41dafb67b10d67b97f0d8541508036a6090af23425a5c2615d03c47a` |
| 3 | 文本编码器（INT4/W4A8，默认，仅 HF） | `qwen3vl_32b_minimax_h3_int4.safetensors` | 14,725,124,160 | `55aa13b2a012ca32f09f1c898e93f66344f3b897559068d11733dabff6ac0a6b` |
| 4 | 文本编码器（NVFP4 AWQ，中国大陆镜像用） | `qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors` | 15,687,142,551 | `35a88d51044231fe332301d7a62aa81e3f2cba62febeb446e2c1e3e0ef76f2c6` |
| 5 | 视频 VAE（INT8） | `minimax_h3_video_vae_int8_convrot.safetensors` | 2,811,065,184 | `52a2c8c73583c86e4f41cdcce3a6ad0ea562987bc0bf3d60a0cef5f5c8e60c0e` |
| 6 | 音频 VAE（FP32） | `minimax_h3_audio_vae_fp32.safetensors` | 605,254,808 | `8e505d95dd1561d47abd43d4238fd40d9bb1ae9e147ed0a4cba778d76ae4db48` |
| 7 | Ref2V 4 步加速 LoRA（v0.1，默认） | `minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors` | 1,956,193,000 | `5b9ab5ade15d0775676d01a907268a69a1468dc6033b3b0d3ded5502f3ebb84c` |
| 8 | FL2V 8 步加速 LoRA（v1.0，默认） | `minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors` | 1,956,193,000 | `2339acdf19bfe123f46b971ea35d367a84adb85de43627e1eceafa5a5b2b111e` |
| 9 | FL2V 4 步加速 LoRA（v1.0 768p） | `minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors` | 1,956,192,992 | `c396a9a06f58399e9df9754b18299818d84a2ddd371724ba48fe4a41221437dc` |

### 2.1 下载 URL（程序实际拼接的地址）

**HuggingFace（默认，`download models` → 不勾选“中国大陆”）**

1. `https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/main/diffusion_models/minimax_h3_ref2va_pruned_int8_convrot.safetensors`
2. `https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/main/diffusion_models/minimax_h3_fl2va_pruned_int8_convrot.safetensors`
3. `https://huggingface.co/sfumato-ai/MiniMax-H3-INT4/resolve/main/text_encoders/qwen3vl_32b_minimax_h3_int4.safetensors`
4. `https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/main/text_encoders/qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors`
5. `https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/main/vae/minimax_h3_video_vae_int8_convrot.safetensors`
6. `https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/main/vae/minimax_h3_audio_vae_fp32.safetensors`
7. `https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/main/loras/minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors`
8. `https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/main/loras/minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors`
9. `https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/main/loras/minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors`

**ModelScope（勾选“在中国大陆”）**

1. `https://modelscope.cn/models/Comfy-Org/MiniMax-H3/resolve/master/diffusion_models/minimax_h3_ref2va_pruned_int8_convrot.safetensors`
2. `https://modelscope.cn/models/Comfy-Org/MiniMax-H3/resolve/master/diffusion_models/minimax_h3_fl2va_pruned_int8_convrot.safetensors`
3. 文本编码器：**ModelScope 没有 INT4 文件**，改用 4：
4. `https://modelscope.cn/models/Comfy-Org/MiniMax-H3/resolve/master/text_encoders/qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors`
5. `https://modelscope.cn/models/Comfy-Org/MiniMax-H3/resolve/master/vae/minimax_h3_video_vae_int8_convrot.safetensors`
6. `https://modelscope.cn/models/Comfy-Org/MiniMax-H3/resolve/master/vae/minimax_h3_audio_vae_fp32.safetensors`
7. `https://modelscope.cn/models/Comfy-Org/MiniMax-H3/resolve/master/loras/minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors`
8. `https://modelscope.cn/models/Comfy-Org/MiniMax-H3/resolve/master/loras/minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors`
9. `https://modelscope.cn/models/Comfy-Org/MiniMax-H3/resolve/master/loras/minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors`

### 2.2 本机已安装文件（2026-12-13 核对，大小与上表一致）

| 用途 | 本地路径 |
| --- | --- |
| Ref2V / FL2VA 主模型 | `D:\Comfy-Desktop\ComfyUI-Shared\models\diffusion_models\`（两个 pruned int8 文件） |
| INT4 文本编码器 | `D:\tela\models\text_encoders\qwen3vl_32b_minimax_h3_int4.safetensors` |
| Video / Audio VAE | `D:\Comfy-Desktop\ComfyUI-Shared\models\vae\`（int8 video + fp32 audio） |
| 4 步 / 8 步 Turbo LoRA | `D:\Comfy-Desktop\ComfyUI-Shared\models\loras\`（Ref2V v0.1 / FL2V v1.0 8 步） |
| FL2V 4 步 768p Turbo LoRA | `D:\tela\models\loras\minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors` |

模型查找顺序：先 `<workDir>\models\<kind>\`，再 `comfyModelsDir\<kind>\`。
下载器对文本编码器/VAE 接受任意 H3 变体（按 `qwen3vl_32b_minimax_h3*`、`minimax_h3_*_vae*` 前缀），
对主模型和 LoRA 只按**精确文件名**认领。

## 3. 模式 ↔ 模型 ↔ LoRA 兼容矩阵（错配会直接出故障）

两种模式共用 `--spark on --sampler euler --cfg 1.0`；文本编码器自动探测（INT4 → int8 → NVFP4）。

| 模式 | 主模型 | 加速 LoRA | 采样参数 |
| --- | --- | --- | --- |
| Ref2V（参考模型） | `minimax_h3_ref2va_pruned_int8_convrot` | `minimax_h3_ref2v_turbo_4step_v0.1` | `--shift 12/3 --steps 4` |
| Ref2V 原生 | 同上 | `--lora none` | `--shift 6/3 --steps 25` |
| FL2VA（首尾帧 / 文生视频） | `minimax_h3_fl2va_pruned_int8_convrot` | `minimax_h3_fl2v_turbo_8step_v1.0` | `--shift 6/3 --knots 1.0,0.976744,0.947368,0.909091,0.857143,0.782609,0.666667,0.461538,0.0` |
| FL2VA 4 步 768p | 同上 | `minimax_h3_fl2v_turbo_4step_v1.0_768p` | `--shift 6/3 --knots 1.0,0.947368,0.857143,0.666667,0.0` |
| FL2VA 原生 | 同上 | `--lora none` | `--shift 6/3 --steps 25` |

常见错配症状：

- 4 步 LoRA 用在 FL2VA 主模型（或 8 步用在 Ref2V）：画面撕裂、噪点、结构崩坏。
- LoRA 与 shift/knots 不配套：过曝、运动塌缩、音画不同步。
- 主模型 / LoRA 被上游同名更新但未同步本表：加载结构报错，或“能跑但质量异常”。
- 用 Intel/旧卡误下 NVFP4（大陆镜像）编码器：能跑但更慢；INT4 文件只在 HF 提供。

## 4. 仓库里存在、但当前程序**未**内置下载的 LoRA

这些文件 2026-12-13 已存在于 `Comfy-Org/MiniMax-H3`，升级时可按需加入 `lora.go` 的 profile：

| 文件名 | 大小（字节） | SHA-256 | 备注 |
| --- | --- | --- | --- |
| `loras/pika_h3_flex_fl2va_v1_bf16.safetensors` | 1,956,172,304 | `cc5453aeecd6189468409003fe4cf1b57e52ff3a830a0a154b87decbe07358b7` | Pika FL2VA，代码未建 profile |
| `loras/pika_h3_flex_ref2va_v1_bf16.safetensors` | 1,956,172,304 | `de3745ceb7d8d5c20898dd8fa3a05f1c0b00089ccd55297b2a8bab95c766b0e0` | Pika Ref2VA，`lora.go` 已支持，装上即出现在选择器 |

> `minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors` 已接入 `lora.go`
> （4 步 / shift 6/3 / 4 点 knots，见第 3 节）并移入第 2 节下载清单；2026-12-14 完成实跑验证。

`lora.go` 里还保留了 AnyFlow（`anyflow2_h3_ref2va_33b_4step`、`anyflow2_h3_t2va_33b_4step`）的 profile，
但当前 Comfy-Org 仓库没有这两个文件；安装到 `models\loras` 后选择器会自动列出。

## 5. 上游升级时的检查清单

1. **先比对再动手**：用第 1 节 commit SHA / 第 2 节 SHA-256 判断是否变化。
   校验命令：
   ```powershell
   Get-FileHash 'D:\...\minimax_h3_ref2va_pruned_int8_convrot.safetensors' -Algorithm SHA256
   ```
2. 若同名文件内容变了（size 或 SHA-256 不同）：删掉旧文件重新下载；不要新旧混用缓存。
3. 更新代码中的版本常量，保持三处一致：
   - `run.go` 第 20–23 行：`checkpointRef2VA` / `checkpointFL2VA` / `lora4Step` / `lora8Step` / `lora4StepFL768` / `knots8Step` / `knots4StepFL768`
   - `downloader.go` `modelCatalog()`：文件名、`Size`、HF/MS 仓库与路径
   - `lora.go` `h3LoraProfiles`：`Match` / `Steps` / `Shift` / `Knots` / `Sampler`
   - `envcheck.go` `appVersion`（同时更新 `README.md` 与发布包名）
4. 本文件表格同步更新（URL、大小、SHA-256、commit）。
5. 回归验证：
   - `go test ./...`、`go vet ./...`
   - `tela-h3-gui.exe --selftest-render --mode ref2v --frames 22 --size 640x384`
   - `tela-h3-gui.exe --selftest-render --mode fl2va --frames 22 --size 640x384`
   - 下载器自检：`--selftest-download`
   - 两种模式各通过 GUI 真渲染一次，确认 exit=0 且输出可播放（H.264+AAC/24fps）。

## 6. 回归测试记录

### 2026-12-13

| 测试 | 配置 | 结果 |
| --- | --- | --- |
| Ref2V 真渲染（GUI 路径） | 640x384 / 22 帧 / 4-step Turbo | exit=0，5m57s，H.264 640x384 24fps + AAC，175,538 B |
| FL2VA 真渲染（selftest，同 buildPlan） | 640x384 / 22 帧 / 8-step Turbo | exit=0，4m01s，H.264 640x384 24fps + AAC，PASS |
| 下载器（真实下载） | aria2c，HF | 12,531 B 自检文件下载成功，断点续传正常 |
| UI 语言切换 | 中文 ↔ English | 保存后自动重启，`language` 持久化，默认 English |
| 分辨率持久化 | `0.92mp` ↔ `1280x704 · 16:9 720p` | 重启后标签正确恢复，配置存原始值 |

### 2026-12-14

| 测试 | 配置 | 结果 |
| --- | --- | --- |
| FL2V 4 步 768p LoRA 下载 | aria2c，HF `loras/` | 1,956,192,992 B，SHA-256 与上游一致（`c396a9a0…437dc`） |
| FL2VA 4 步真渲染（selftest） | 640x384 / 22 帧 / `--lora …4step_v1.0_768p…` | exit=0，4m44s，H.264 640x384 24fps + AAC，PASS；tela 日志 `schedule source=explicit --knots steps=4 shift=6/3` |
| LoRA 选择器 | 首尾帧标签 | 列出 8 步（推荐）/ 4 步 768p / 原生 25 步；切换后提示行与配置同步，重启保持 |
| 环境检查（最终 exe） | `tela doctor` | Passed（exit=0）：GPU RTX 3080 Ti、2 checkpoints、te=5 vae=5 lora=8、ffmpeg=ok |
| 绿色版复制运行 | 打包目录 + 伪造失效配置（`Z:\nowhere`） | 启动正常，配置自动改写为包内 `workDir` / `outputDir` |
| 单元测试 | `go test ./...`、`go vet ./...` | 全部通过（含 4 步 768p profile、knots、运行库探测） |

## 7. 绿色版（portable）打包与发布（2026-12-14）

### 7.1 审计发现的问题与处理

| # | 问题 | 处理 |
| - | --- | --- |
| 1 | `bin\` 缺少 Microsoft C++ 运行库，别的机器没有 VC++  redistributable 时 `tela.exe` 直接起不来 | 随包附带 `msvcp140.dll`、`msvcp140_atomic_wait.dll`、`vcruntime140.dll`、`vcruntime140_1.dll`（14.51.36247.0，app-local 部署）；`THIRD_PARTY_NOTICES.txt` 第 9 节说明 |
| 2 | 运行库缺失时报错晦涩 | 新增 `envcheck.go`：`missingVCRuntime()` 在启动渲染前检查、doctor 面板顶部告警、启动失败时附安装链接 |
| 3 | `aria2c.exe`（GPLv2）没有版权声明 | `THIRD_PARTY_NOTICES.txt` 新增第 8 节（版本 1.37.0、上游、源码地址） |
| 4 | 没有面向用户的说明 | 新增 `README.md`：要求、快速开始、模型清单、目录、参数、CLI、自检、排错 |
| 5 | 仓库会把 723 MB 的 `bin\`（含 493 MB cuBLAS）带进 GitHub | 新增 `.gitignore`：忽略 `bin/ models/ outputs/ prompts/ cache/ release/ *.exe *.zip *.syso telah3-config.json`；保留 `go project/` 源码与 `assets/ include/ lib/ presets/` |
| 6 | `tela-h3.ps1` 写死 `D:\tela`、`D:\Comfy-Desktop` | 改为按 `$PSScriptRoot` 推导，并新增 `-Fast`（FL2V 4 步 768p）；`tela-h3.cmd` 不变 |
| 7 | 没有版本号 | `envcheck.go` `appVersion = "1.0.0"`，`tela-h3-gui.exe --version` 可查 |
| 8 | 残留 `tela-h3-gui.exe~`、selftest 输出 | 已删除；`outputs\` 只留用户自己的 `bubu_0001.mp4` |

### 7.2 打包脚本

```powershell
& 'D:\tela\go project\release.ps1'                      # 构建 + 组装到 D:\tela\release\<name>-win64
& 'D:\tela\go project\release.ps1' -Zip                 # 另外生成 zip
& 'D:\tela\go project\release.ps1' -IncludeModels       # 连权重一起打（约 60 GB，仅本地分发）
& 'D:\tela\go project\release.ps1' -SkipBuild -Version 0.0.1
```

脚本做四件事：`go build/vet/test` → 复制运行所需目录与文件 → 校验必需运行时文件齐全 → 用打包后的 `bin\tela.exe --version` 验证引擎可启动。

**打包内容**：`tela-h3-gui.exe`、`tela-h3.cmd/.ps1`、`bin\`（tela.exe、tela.dll、CUDA、C++ 运行库、aria2c）、`assets\ include\ lib\ presets\`、空的 `models\ outputs\ prompts\ cache\`、`README.md`、`LICENSE`、`THIRD_PARTY_NOTICES.txt`、`DEVELOPMENT_LOG.md`。
**不打包**：`go project\`（源码只进 GitHub）、`telah3-config.json`（本机配置，首次运行自动生成）、`outputs\` 里的成品、`cache\`。

### 7.3 已知限制

- **GitHub 仓库单文件上限 100 MB**：`bin\cublasLt64_13.dll` 有 493 MB，仓库里放不下。
  所以 GitHub 仓库只放源码（`go project\` + `release.ps1` + 文档 + `.gitignore`）；
  二进制包用 **GitHub Release 附件**（单个附件上限 2 GB，当前 zip 458.7 MB）或网盘 / 内网共享分发。
- **模型不入库**：约 60 GB，靠程序内 “下载缺失模型” 补齐（HF / ModelScope，断点续传）。
- **ffmpeg 可选**：只影响视频素材缩略图，不影响渲染；需要时把 `ffmpeg.exe` 放进 `bin\`。
- **显存**：12 GB 卡实测可跑（INT8 主模型 + spill）；更小显存需要降低分辨率或时长。

## 8. 参考

- Comfy-Org 模型说明（含量化选择建议）：<https://huggingface.co/Comfy-Org/MiniMax-H3>
- INT4/W4A8 编码器（sfumato-ai）：<https://huggingface.co/sfumato-ai/MiniMax-H3-INT4>
- 原始模型：<https://huggingface.co/MiniMaxAI/MiniMax-H3>
- Turbo LoRA 上游：<https://huggingface.co/lightx2v/Minimax-h3-Turbo>



## 2026-12-15 追加（v0.0.1 功能：图片模式 / 显存上限 / 横竖屏方向）

- 版本：`0.0.1`（`envcheck.go appVersion`；版本号从 0.0.1 起算，不再使用 1.0.0）。
- 构建：`go build -trimpath -ldflags "-H windowsgui -s -w" -o D:\tela\tela-h3-gui.exe .`（Go 1.23.3，`tela-h3-gui.exe` 6,772,736 B）。

### 新增功能

| 项 | 实现 |
| --- | --- |
| 生成图片标签（T2I） | 第三个标签 `Image · T2I`：最多 5 张参考图 + 提示词；单帧静图，强制 `--frames 1 --audio none`，输出 `.png`（`outputs\<prefix>_####.png`，与视频编号独立）。 |
| 显存上限 | 三个标签共用“显存上限”下拉（自动 / 3–24 GB）；非自动时传 `--vram-budget <value>` 给 `tela render`（tela 支持 `auto|3gb|4gb|6gb|8gb|12gb|16gb|24gb|<MiB>mb|<GiB>gb`）。 |
| 横竖屏方向 | 三个标签共用“方向”下拉（自动 / 16:9 横屏 / 9:16 竖屏 / 1:1 方形）；预设只决定像素量，方向决定形状。`1280x704`+竖屏→`704x1280`，`0.92mp`+竖屏→`704x1280`，`0.92mp`+方形→`960x960`；均保持 32 对齐。`auto` 保持原行为（跟随参考图，默认 16:9）。 |
| 图片模式加速 LoRA | 图片渲染走 FL2VA checkpoint，复用 FL2V 加速 LoRA（8-step / 4-step 768p）；不提供 Ref2V 专用 4-step。 |

### 代码变更

- `main.go`：第三个标签 `img`、方向/显存下拉、图片模式禁用时长/帧/音频控件、拖拽对图片标签仅接收图片、命令预览/持久化接入 orientation/vram。
- `pages.go`：`ImgPanel`（5 槽参考图 + 提示词模板）、`activeMediaPanel` 对图片标签返回 nil。
- `run.go`：`modeImg` 分支（`--frames 1 --audio none`、`.png` 输出、`--vram-budget`、orientation reshape）、`buildPlan`/`currentInput` 接入。
- `size.go`：`applyOrientation` / `effectiveSize` / `orientationValue*`。
- `vram.go`（新）：`vramBudgets` / `vramArgs` / `normalizeVram` / `vramValueAt`。
- `config.go`：`ImgState`、`UIState.Orientation/Vram/Img`、默认值与迁移。
- `lora.go`：`matchLoraProfile` 允许 `modeImg` 匹配 FL2V profile。
- `selftest.go`：`--mode image`、`--orientation`、`--vram`。
- `naming_test.go` / `size_test.go` / `lora_test.go`：补齐 png 命名、方向/显存 round-trip 与 reshape、图片模式 LoRA 用例。

### 验证（非渲染）

- `gofmt` / `go vet ./...` / `go test -count=1 ./...`：通过（`ok telah3 0.170s`）。
- GUI 实测（`TELA_H3_TEST_TAB=2` 启动）：图片标签可见；时长/按帧/生成音频控件禁用；方向下拉 4 项、显存下拉 8 项；LoRA 列表显示 8-step / 4-step 768p / native（无 Ref2V 4-step）。
- 命令预览实测（方向=9:16，显存=8 GB，图片模板）：`D:\tela\bin\tela.exe render --checkpoint minimax_h3_fl2va_pruned_int8_convrot.safetensors --spark on --lora minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors:1.0 --sampler euler --cfg 1.0 --shift 6/3 --knots 1.0,0.976744,0.947368,0.909091,0.857143,0.782609,0.666667,0.461538,0.0 --text-encoder D:\tela\models\text_encoders\qwen3vl_32b_minimax_h3_int4.safetensors --size 704x1280 --frames 1 --seed -1 --audio none --prompt @D:\tela\prompts\prompt_image_20261215_020808.txt --vram-budget 8gb -o D:\tela\outputs\bubu_0001.png`（含 `--size 704x1280` 竖屏重排、`--frames 1 --audio none`、`--vram-budget 8gb`、`.png` 输出）。
- 配置持久化实测：`telah3-config.json` 保存 `orientation`/`vram`/`img` 块；重启后可回读（本次测试后已将 `img.prompt` 清空、方向/显存恢复 `auto`）。
- 真渲染验证（2026-12-15，GPU 空闲后逐个执行，未并发）：全部 PASS（exit=0，输出非空）。
  - FL2VA（横屏 + 显存上限）：`--selftest-render --mode fl2va --frames 22 --size 640x384 --vram 8gb` → `D:\tela\outputs\selftest_0002.mp4`（99,117 B），4m03s；命令含 `--vram-budget 8gb`，8-step FL2V turbo，640x384。
  - Ref2V（竖屏 + 显存上限）：`--selftest-render --mode ref2v --frames 22 --size 640x384 --orientation 9:16 --vram 8gb` → `D:\tela\outputs\selftest_0003.mp4`（154,295 B），3m58s；命令含 `--size 384x640 --vram-budget 8gb`（方向重排生效），4-step Ref2V turbo。
  - 图片模式（竖屏 + 显存上限 + 单帧 PNG）：`--selftest-render --mode image --size 0.92mp --orientation 9:16 --vram 8gb --prompt "..."` → `D:\tela\outputs\selftest_0001.png`（1,246,371 B），6m11s；命令含 `--size 704x1280 --frames 1 --audio none --vram-budget 8gb -o ...png`（方向重排/显存上限/图片单帧输出均生效）。

## 2026-12-15 收尾（分辨率/方向联动 + 种子模式 + ffmpeg 内置）

### 代码/行为调整
- `size.go` / `main.go`：分辨率与方向联动（全局三标签）。方向切换时重建分辨率列表为对应形状并自动换算当前值（同像素量：`1280x704` + 竖屏 → `704x1280`；1:1 切到方形档）。分辨率按从小到大重排；新增高分辨率预设（标“高显存”）：16:9 含 `1536x864/1920x1088/2048x1152`，9:16 含 `864x1536/1088x1920/1152x2048`，1:1 含 `1280x1280/1536x1536`。`auto` 保留 `0.92mp`。
- `tela render --help` 确认：`--size <0.92mp|WxH> | --width <w> --height <h>`，无写死 2K/4K 上限；自定义 `WxH` 可用（32 对齐）。2K 预设可用但 8GB 显存偏紧（建议配合显存上限）；4K 未加预设（8GB 不现实，2160 非 32 对齐），可手输 32 对齐 WxH。
- `main.go`：种子增加 `随机/固定` 模式（全局）。随机=-1；固定保留数字种子；手改数字自动视为固定；兼容旧 `seed` 配置。
- `bin/ffmpeg.exe`（ffmpeg 9.0.2-full_build-www.gyan.dev，227,823,104 B）内置进 `D:\tela\bin\`，GUI 优先使用 `bin\ffmpeg.exe` 做视频预览缩略图；用户无需自行安装。
- `release.ps1`：将 `ffmpeg.exe` 加入必需运行时文件校验。`README.md` / `settings_dialog.go` 文案更新；`THIRD_PARTY_NOTICES.txt` 补充 bundled ffmpeg.exe（gyan.dev）说明（与 tela 内置 ffmpeg_gazer 区分）。

### 验证（非渲染）
- `go vet ./...` + `go test -count=1 ./...` 通过（size/orientation/label round-trip 测试已更新）。
- GUI 冒烟（脚本启动，未渲染）：切 9:16 时分辨率列表自动变竖屏档；切 1:1 变方形档；种子显示 Random/Fixed。
- 构建：`D:\tela\tela-h3-gui.exe`（v0.0.1，6,786,560 B，2026-12-15 04:25:33）。

### 打包
- `D:\tela\go project\release.ps1 -Version 0.0.1 -SkipBuild -Zip` 执行成功（`bin\tela.exe --version` = `sfumato tela 0.5.20 (abi v5)`）。
- `D:\tela\release\tela-h3-gui-0.0.1-win64.zip`（569,677,251 B，2026-12-15 04:36:40），含 `bin\ffmpeg.exe`。用户解压后除模型需点击下载外其余现成。
- 源码/文档已同步：`D:\tela\README.md`、`D:\tela\go project\README.md`、`D:\tela\THIRD_PARTY_NOTICES.txt`、`D:\tela\go project\THIRD_PARTY_NOTICES.txt`。


## 2026-12-15 (v0.1.3 UI refresh)

- Renamed the app to Tela Easy UI and replaced the primary mode tabs with four workflow buttons: image generation, reference video, first/last-frame video, and video upscaling. Asset categories remain in inner tabs.
- Added subtle workflow tint backgrounds using existing Walk containers; no Walk source or custom control development.
- Removed the free-form extra-arguments field and command passthrough. Renamed the VRAM selector label to VRAM limit.
- Prompt templates now follow the selected interface language while Tela tags and field keys remain English.
- Persisted the active workflow and updated version metadata to 0.1.3.


## 2026-12-15 (v0.1.3 UI theme follow-up)

- Replaced the large pastel navigation backplates with native Walk PushButtons. The selected workflow is marked with a check and bold text.
- Shifted the main workspace toward a night theme: dark application/workflow background, cool-gray content cards, and thin workflow-colored borders around assets, prompts, task settings, and logs.
- Kept the primary render action as a standard Walk PushButton, using its existing bold/size emphasis. No custom-drawn controls or Walk source changes.
- Rebuilt successfully and copied `tela-h3-gui.exe` to `D:\tela\tela-h3-gui.exe`; `--version` reports `0.1.3`. No GUI visual check or test suite was run for this styling pass.


## 2026-12-16 (v0.1.3 UI and startup-size follow-up)

- Changed the custom UI surfaces and media cards to dark neutral grays. TextEdit, LineEdit, and NumberEdit use dark backgrounds with light text; content borders are gray. Dropdowns intentionally retain their native light background.
- Replaced native text inside the main “By frames” and “Generate audio” checkboxes with adjacent light-gray labels, since Walk does not expose checkbox text color. Settings, environment-check, model-download, and command-preview dialogs use dark surfaces and light labels.
- Widened the prompt-template button to 184 px for the English “Insert prompt template” label.
- Startup size is set to 1830x1360. SetSize was moved to immediately after buildUI() returns and before Show(), so all controls/layouts exist first. The user previously reported that the size still looked unchanged; reopening and checking the actual bounds remains pending.
- Built from D:/tela/tela-easyui/go project using go build -trimpath -ldflags "-H windowsgui -s -w" -o D:/tela/Tela-EasyUI.exe . Copied the same output to D:/tela/tela-h3-gui.exe as a compatibility alias. Both root files were present at 2026-12-16 00:02 and were 6,849,024 bytes. The GUI subsystem flag prevents a console window.
- gofmt and go build completed. No test suite or live UI visual check was run for these changes; the UI automation helper did not expose the app window.
- The GitHub source copy is D:/tela/tela-easyui/go project. Separate older source at D:/tela/go project still sets 1280x880. release.ps1 defaults to $Root/go project, so with $Root = D:/tela it targets the older tree; fix its source-root calculation before packaging the GitHub source.
- New configurations default the output prefix to tela-easyui-. Saved custom prefixes are preserved; the local D:/tela/telah3-config.json was reset to tela-easyui- on 2026-12-17.
- Walk native PushButton backgrounds and TabWidget header text colors remain system-rendered; the selected tab label may still be black. Full control requires an app-level custom tab/button or Windows theme integration, without modifying Walk itself.


## 11. 2026-12-16 变更（v0.1.3 GUI，tela 0.5.22）

### 11.1 本地运行时确认

- `D:\tela\bin\tela.exe --version`：`sfumato tela 0.5.22 (abi v5)`（用户已替换为最新版；本次记录以本地实际文件为准）。

### 11.2 代码/功能变更

| 项 | 说明 |
| --- | --- |
| 提示词保存/载入 | `pages.go`：提示词框下新增“保存提示词/载入提示词”；保存到 `<WorkDir>\prompts\saved\<文件名前缀><0001>.txt`（前缀取主窗口“文件名前缀”，空则 `prompt`）；使用 Windows 原生保存/打开对话框；同名覆盖由系统对话框确认；编号持久化到 `UIState.PromptSaveNext`（`internal/core/config.go`）。 |
| 提示词向导 | 新增 `prompt_wizard.go`，Ref2V/FL2V/Img 共用入口；分步向导（上一步/跳过/下一步/生成）。Ref2V/FL2V 生成 H3 六段式提示词（`subject_definitions/summary/retention_analysis/detailed_description/overall_soundscape/non_diegetic_music`）；支持 S1/S2（S2 可选）、每角色最多 2 张参考图、可选场景参考图、可选音频参考与用途、动作链+微表情、多行对白（`S1:`/`S2:`）。FL2V 明确：首/尾帧是关键帧，不写 `<Picture N>`；`<Picture/Audio N>` 仅指参考素材槽位。 |
| Win11 样式兼容 | `main.go`/`telah3.exe.manifest`：嵌入 manifest；优先 `Segoe UI Variable`（回退 `Segoe UI`/`Microsoft YaHei UI`）；通过 `dwmapi` 尝试设置暗色标题栏与圆角（不支持则静默跳过）。 |
| 资源区可读性 | `pages.go`/`upscale.go`：将资源区 TabWidget 切换改为按钮选择器（同功能），改善深色主题下标签可读性。 |
| 输出预览行 | `main.go`：移除禁用的“本次输出 / Output”输入行；`refreshOutputPreview()` 保留为空操作以兼容现有调用。 |
| 应用图标 | `Tela EasyUIico.ico` + `telah3.rc` + `rsrc_windows_amd64.syso`：exe 嵌入图标资源。 |
| README/发布 | `README.md` 改为英文主文档（强调免安装/免配置/直接使用），新增 `README.zh-CN.md`；`release.ps1` 调整为从 `D:\tela\tela-easyui` 打包，产物名 `Tela-EasyUI-<version>-win64`，包含 `README.zh-CN.md` 与 `Tela-EasyUIico.ico`。 |

### 11.3 验证

- `go vet ./...`：通过（2026-12-16）
- `go test -count=1 ./...`：通过（`ok telah3 0.185s`，`? telah3/internal/core [no test files]`）
- 已构建：`D:\tela\Tela-EasyUI.exe` / `D:\tela\tela-h3-gui.exe`（0.1.3，GUI，带图标）
- GUI 实机点击验证：未在本次自动化环境完成（需人工确认向导流程/保存载入弹窗/图标与 Win11 样式）。

### 11.4 2026-12-17 补充（默认语言 / 最大化 / 前缀 / 文档）

| 项 | 说明 |
| --- | --- |
| 默认语言与记忆 | 新配置默认 `Language: en`（`internal/core/config.go`）；设置为中文后写入 `telah3-config.json`，下次启动读取并恢复中文。新增 `config_defaults_test.go` 锁定默认英文、中文归一化与持久化行为。 |
| 窗口最大化 | `main.go` 启动显示窗口后调用 `ShowWindow(SW_MAXIMIZE)`；切换语言会重启进程，新进程同样最大化。 |
| 输出文件前缀 | 新配置默认 `tela-easyui-`（`DefaultUI().OutputPrefix`）；已有配置里的自定义前缀继续保留，不覆盖。 |
| README | 加入 GitHub 风格徽章、项目优势/对比表、截图（`docs/assets/screenshot-hero.png`）与文末作者简介；`release.ps1` 已把 `docs` 纳入绿色包。 |

### 11.5 2026-12-17 发布前整理

| 项 | 说明 |
| --- | --- |
| 窗口图标 | `main.go` 启动时用 `walk.NewIconFromResourceId(1)` 读取内嵌图标并调用 `mw.SetIcon()`，标题栏左上角与任务栏显示用户图标；内嵌资源缺失时回退到包内 `Tela EasyUIico.ico`。 |
| 深色标签 | `settings_dialog.go` 的 `dialogDirRow()` 改用 `newFixedDarkText()`；设置/环境检查中的目录标签改为浅灰色，和其他文字一致。 |
| 默认值落地 | 代码默认语言为 `en`、默认输出前缀为 `tela-easyui-`；本机 `D:\tela\telah3-config.json` 中旧的 `bubu` 已重置，中文界面设置保留。 |
| 文档 | 两份 README 增加“首次启动英文最大化、中文记忆、默认前缀”说明，并在文末保留作者简介；`DEVELOPMENT_LOG.md` / `ARCHITECTURE.md` 同步最新行为。 |
| 发布脚本 | `release.ps1` 在 `D:\tela\release` 内生成临时 exe（不写系统临时目录），用 `go test -count=1`，显式清除 staged 的用户数据，并改用 .NET `ZipFile` 打包以避免 `Compress-Archive` 占用文件的问题。 |
| 仓库整理 | `.gitignore` 保留对 `bin/models/outputs/prompts/cache/release/config` 的忽略，并为 `go project/rsrc_windows_amd64.syso` 加例外，确保克隆后仍可复现内嵌图标构建。源码/文档已在本地 Git 提交，未 push。 |

### 11.6 2026-12-17 README 徽章离线可用

- README 顶部原来的 4 个徽章来自 `img.shields.io` 远程图片；MarkText 等本地 Markdown 预览器在无网络/证书受限时会显示为加载失败。
- 已把 4 个徽章保存为 `docs/assets/badges/*.svg`，并改成相对路径引用；GitHub 与本地离线预览都能显示，截图仍继续使用 `docs/assets/screenshot-hero.png`。
