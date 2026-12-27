# MiniMax-H3 GUI 开发日志

本文件记录 **下载来源、版本、校验值** 与关键测试结果。上游模型或 LoRA 升级时，
先比对这里再改代码，避免“文件名没变、权重变了”导致的错配故障。

- 记录日期：2026-12-13，最后更新 2026-12-20
- 程序：`D:\tela\Tela-EasyUI.exe`（版本 0.1.3，Go 1.23.3 + lxn/walk，windowsgui；构建源码 `D:\tela\tela-easyui\go project`）
- 运行时：`sfumato tela 0.6.3 (abi v5)`（`D:\tela\bin\tela.exe --version`，2026-12-30 本地确认，详见第 22 节；`0.5.25`/`0.5.26` 为历史记录）；下载器：`aria2 1.37.0`（`D:\tela\bin\aria2c.exe`）
- 绿色版打包：`go project\release.ps1`（默认打包 `D:\tela\tela-easyui` -> `D:\tela\release\Tela-EasyUI-<version>-win64`）
- 上游信息查询时间：2026-12-13（HuggingFace API + ModelScope API）；2026-12-16 仅确认本地 tela 引擎版本已更新为 0.5.22

## 1. 上游仓库版本（本次锁定基线）

| 仓库                           | 平台          | 版本（commit / revision）                            | 最后更新                 |
| ---------------------------- | ----------- | ------------------------------------------------ | -------------------- |
| `Comfy-Org/MiniMax-H3`       | HuggingFace | `4b53a35191437de05370da548e59aeabe2a5a09a`（main） | 2026-11-15 09:54 UTC |
| `sfumato-ai/MiniMax-H3-INT4` | HuggingFace | `7b3aca37f1a8447cf60e64108a0e6ae12a5cec2b`（main） | 2026-12-06 18:14 UTC |
| `Comfy-Org/MiniMax-H3`       | ModelScope  | `master`（内容与 HF 同步，SHA-256 一致）                   | 2026-11-15           |

说明：程序当前使用 `resolve/main` 和 `resolve/master`，两个镜像均可断点续传。
若需要绝对不可变下载地址，可把 `main` 换成上表 HF commit SHA
（如 `https://huggingface.co/Comfy-Org/MiniMax-H3/resolve/4b53a35191437de05370da548e59aeabe2a5a09a/<路径>`）；
ModelScope 不对外提供 commit SHA，只能按 `master` + 下表的 SHA-256 校验。

## 2. 程序会下载的文件清单

> 路径均为仓库内路径；程序写入 `<workDir>\models\<kind>\`，绝不改动 ComfyUI 目录。
> “版本”取自文件名；SHA-256 为上游 LFS 对象哈希，可直接用 `Get-FileHash -Algorithm SHA256` 校验。

| #   | 用途                         | 文件名                                                              | 大小（字节）         | SHA-256                                                            |
| --- | -------------------------- | ---------------------------------------------------------------- | -------------- | ------------------------------------------------------------------ |
| 1   | Ref2V 主模型（INT8, pruned）    | `minimax_h3_ref2va_pruned_int8_convrot.safetensors`              | 20,970,379,616 | `9255f52b6677845ad238f20dfaafa94727053694127ab7f255c048f0f9365779` |
| 2   | FL2VA 主模型（INT8, pruned）    | `minimax_h3_fl2va_pruned_int8_convrot.safetensors`               | 20,970,379,616 | `e889202c41dafb67b10d67b97f0d8541508036a6090af23425a5c2615d03c47a` |
| 3   | 文本编码器（INT4/W4A8，默认，仅 HF）   | `qwen3vl_32b_minimax_h3_int4.safetensors`                        | 14,725,124,160 | `55aa13b2a012ca32f09f1c898e93f66344f3b897559068d11733dabff6ac0a6b` |
| 4   | 文本编码器（NVFP4 AWQ，中国大陆镜像用）   | `qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors`                   | 15,687,142,551 | `35a88d51044231fe332301d7a62aa81e3f2cba62febeb446e2c1e3e0ef76f2c6` |
| 5   | 视频 VAE（INT8）               | `minimax_h3_video_vae_int8_convrot.safetensors`                  | 2,811,065,184  | `52a2c8c73583c86e4f41cdcce3a6ad0ea562987bc0bf3d60a0cef5f5c8e60c0e` |
| 6   | 音频 VAE（FP32）               | `minimax_h3_audio_vae_fp32.safetensors`                          | 605,254,808    | `8e505d95dd1561d47abd43d4238fd40d9bb1ae9e147ed0a4cba778d76ae4db48` |
| 7   | Ref2V 4 步加速 LoRA（v0.1，默认）  | `minimax_h3_ref2v_turbo_4step_v0.1_comfyui_bf16.safetensors`     | 1,956,193,000  | `5b9ab5ade15d0775676d01a907268a69a1468dc6033b3b0d3ded5502f3ebb84c` |
| 8   | FL2V 8 步加速 LoRA（v1.0，默认）   | `minimax_h3_fl2v_turbo_8step_v1.0_comfyui_bf16.safetensors`      | 1,956,193,000  | `2339acdf19bfe123f46b971ea35d367a84adb85de43627e1eceafa5a5b2b111e` |
| 9   | FL2V 4 步加速 LoRA（v1.0 768p） | `minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors` | 1,956,192,992  | `c396a9a06f58399e9df9754b18299818d84a2ddd371724ba48fe4a41221437dc` |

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

| 用途                       | 本地路径                                                                                  |
| ------------------------ | ------------------------------------------------------------------------------------- |
| Ref2V / FL2VA 主模型        | `D:\Comfy-Desktop\ComfyUI-Shared\models\diffusion_models\`（两个 pruned int8 文件）         |
| INT4 文本编码器               | `D:\tela\models\text_encoders\qwen3vl_32b_minimax_h3_int4.safetensors`                |
| Video / Audio VAE        | `D:\Comfy-Desktop\ComfyUI-Shared\models\vae\`（int8 video + fp32 audio）                |
| 4 步 / 8 步 Turbo LoRA     | `D:\Comfy-Desktop\ComfyUI-Shared\models\loras\`（Ref2V v0.1 / FL2V v1.0 8 步）           |
| FL2V 4 步 768p Turbo LoRA | `D:\tela\models\loras\minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors` |

模型查找顺序：先 `<workDir>\models\<kind>\`，再 `comfyModelsDir\<kind>\`。
下载器对文本编码器/VAE 接受任意 H3 变体（按 `qwen3vl_32b_minimax_h3*`、`minimax_h3_*_vae*` 前缀），
对主模型和 LoRA 只按**精确文件名**认领。

## 3. 模式 ↔ 模型 ↔ LoRA 兼容矩阵（错配会直接出故障）

两种模式共用 `--spark on --sampler euler --cfg 1.0`；文本编码器自动探测（INT4 → int8 → NVFP4）。

| 模式                | 主模型                                     | 加速 LoRA                                 | 采样参数                                                                                         |
| ----------------- | --------------------------------------- | --------------------------------------- | -------------------------------------------------------------------------------------------- |
| Ref2V（参考模型）       | `minimax_h3_ref2va_pruned_int8_convrot` | `minimax_h3_ref2v_turbo_4step_v0.1`     | `--shift 12/3 --steps 4`                                                                     |
| Ref2V 原生          | 同上                                      | `--lora none`                           | `--shift 6/3 --steps 25`                                                                     |
| FL2VA（首尾帧 / 文生视频） | `minimax_h3_fl2va_pruned_int8_convrot`  | `minimax_h3_fl2v_turbo_8step_v1.0`      | `--shift 6/3 --knots 1.0,0.976744,0.947368,0.909091,0.857143,0.782609,0.666667,0.461538,0.0` |
| FL2VA 4 步 768p    | 同上                                      | `minimax_h3_fl2v_turbo_4step_v1.0_768p` | `--shift 6/3 --knots 1.0,0.947368,0.857143,0.666667,0.0`                                     |
| FL2VA 原生          | 同上                                      | `--lora none`                           | `--shift 6/3 --steps 25`                                                                     |

常见错配症状：

- 4 步 LoRA 用在 FL2VA 主模型（或 8 步用在 Ref2V）：画面撕裂、噪点、结构崩坏。
- LoRA 与 shift/knots 不配套：过曝、运动塌缩、音画不同步。
- 主模型 / LoRA 被上游同名更新但未同步本表：加载结构报错，或“能跑但质量异常”。
- 用 Intel/旧卡误下 NVFP4（大陆镜像）编码器：能跑但更慢；INT4 文件只在 HF 提供。

## 4. 仓库里存在、但当前程序**未**内置下载的 LoRA

这些文件 2026-12-13 已存在于 `Comfy-Org/MiniMax-H3`，升级时可按需加入 `lora.go` 的 profile：

| 文件名                                             | 大小（字节）        | SHA-256                                                            | 备注                                  |
| ----------------------------------------------- | ------------- | ------------------------------------------------------------------ | ----------------------------------- |
| `loras/pika_h3_flex_fl2va_v1_bf16.safetensors`  | 1,956,172,304 | `cc5453aeecd6189468409003fe4cf1b57e52ff3a830a0a154b87decbe07358b7` | Pika FL2VA，代码未建 profile             |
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

| 测试                              | 配置                                | 结果                                               |
| ------------------------------- | --------------------------------- | ------------------------------------------------ |
| Ref2V 真渲染（GUI 路径）               | 640x384 / 22 帧 / 4-step Turbo     | exit=0，5m57s，H.264 640x384 24fps + AAC，175,538 B |
| FL2VA 真渲染（selftest，同 buildPlan） | 640x384 / 22 帧 / 8-step Turbo     | exit=0，4m01s，H.264 640x384 24fps + AAC，PASS      |
| 下载器（真实下载）                       | aria2c，HF                         | 12,531 B 自检文件下载成功，断点续传正常                         |
| UI 语言切换                         | 中文 ↔ English                      | 保存后自动重启，`language` 持久化，默认 English                |
| 分辨率持久化                          | `0.92mp` ↔ `1280x704 · 16:9 720p` | 重启后标签正确恢复，配置存原始值                                 |

### 2026-12-14

| 测试                     | 配置                                          | 结果                                                                                                       |
| ---------------------- | ------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| FL2V 4 步 768p LoRA 下载  | aria2c，HF `loras/`                          | 1,956,192,992 B，SHA-256 与上游一致（`c396a9a0…437dc`）                                                          |
| FL2VA 4 步真渲染（selftest） | 640x384 / 22 帧 / `--lora …4step_v1.0_768p…` | exit=0，4m44s，H.264 640x384 24fps + AAC，PASS；tela 日志 `schedule source=explicit --knots steps=4 shift=6/3` |
| LoRA 选择器               | 首尾帧标签                                       | 列出 8 步（推荐）/ 4 步 768p / 原生 25 步；切换后提示行与配置同步，重启保持                                                          |
| 环境检查（最终 exe）           | `tela doctor`                               | Passed（exit=0）：GPU RTX 3080 Ti、2 checkpoints、te=5 vae=5 lora=8、ffmpeg=ok                                 |
| 绿色版复制运行                | 打包目录 + 伪造失效配置（`Z:\nowhere`）                 | 启动正常，配置自动改写为包内 `workDir` / `outputDir`                                                                   |
| 单元测试                   | `go test ./...`、`go vet ./...`              | 全部通过（含 4 步 768p profile、knots、运行库探测）                                                                     |

## 7. 绿色版（portable）打包与发布（2026-12-14）

### 7.1 审计发现的问题与处理

| #   | 问题                                                                          | 处理                                                                                                                                                              |
| --- | --------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | `bin\` 缺少 Microsoft C++ 运行库，别的机器没有 VC++  redistributable 时 `tela.exe` 直接起不来 | 随包附带 `msvcp140.dll`、`msvcp140_atomic_wait.dll`、`vcruntime140.dll`、`vcruntime140_1.dll`（14.51.36247.0，app-local 部署）；`THIRD_PARTY_NOTICES.txt` 第 9 节说明            |
| 2   | 运行库缺失时报错晦涩                                                                  | 新增 `envcheck.go`：`missingVCRuntime()` 在启动渲染前检查、doctor 面板顶部告警、启动失败时附安装链接                                                                                         |
| 3   | `aria2c.exe`（GPLv2）没有版权声明                                                   | `THIRD_PARTY_NOTICES.txt` 新增第 8 节（版本 1.37.0、上游、源码地址）                                                                                                            |
| 4   | 没有面向用户的说明                                                                   | 新增 `README.md`：要求、快速开始、模型清单、目录、参数、CLI、自检、排错                                                                                                                     |
| 5   | 仓库会把 723 MB 的 `bin\`（含 493 MB cuBLAS）带进 GitHub                              | 新增 `.gitignore`：忽略 `bin/ models/ outputs/ prompts/ cache/ release/ *.exe *.zip *.syso telah3-config.json`；保留 `go project/` 源码与 `assets/ include/ lib/ presets/` |
| 6   | `tela-h3.ps1` 写死 `D:\tela`、`D:\Comfy-Desktop`                               | 改为按 `$PSScriptRoot` 推导，并新增 `-Fast`（FL2V 4 步 768p）；`tela-h3.cmd` 不变                                                                                              |
| 7   | 没有版本号                                                                       | `envcheck.go` `appVersion = "1.0.0"`，`tela-h3-gui.exe --version` 可查                                                                                             |
| 8   | 残留 `tela-h3-gui.exe~`、selftest 输出                                           | 已删除；`outputs\` 只留用户自己的 `bubu_0001.mp4`                                                                                                                          |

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

| 项           | 实现                                                                                                                                                                         |
| ----------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 生成图片标签（T2I） | 第三个标签 `Image · T2I`：最多 5 张参考图 + 提示词；单帧静图，强制 `--frames 1 --audio none`，输出 `.png`（`outputs\<prefix>_####.png`，与视频编号独立）。                                                      |
| 显存上限        | 三个标签共用“显存上限”下拉（自动 / 3–24 GB）；非自动时传 `--vram-budget <value>` 给 `tela render`（tela 支持 `auto                                                                                   |
| 横竖屏方向       | 三个标签共用“方向”下拉（自动 / 16:9 横屏 / 9:16 竖屏 / 1:1 方形）；预设只决定像素量，方向决定形状。`1280x704`+竖屏→`704x1280`，`0.92mp`+竖屏→`704x1280`，`0.92mp`+方形→`960x960`；均保持 32 对齐。`auto` 保持原行为（跟随参考图，默认 16:9）。 |
| 图片模式加速 LoRA | 图片渲染走 FL2VA checkpoint，复用 FL2V 加速 LoRA（8-step / 4-step 768p）；不提供 Ref2V 专用 4-step。                                                                                          |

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

| 项          | 说明                                                                                                                                                                                                                                                                                                                                          |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 提示词保存/载入   | `pages.go`：提示词框下新增“保存提示词/载入提示词”；保存到 `<WorkDir>\prompts\saved\<文件名前缀><0001>.txt`（前缀取主窗口“文件名前缀”，空则 `prompt`）；使用 Windows 原生保存/打开对话框；同名覆盖由系统对话框确认；编号持久化到 `UIState.PromptSaveNext`（`internal/core/config.go`）。                                                                                                                                   |
| 提示词向导      | 新增 `prompt_wizard.go`，Ref2V/FL2V/Img 共用入口；分步向导（上一步/跳过/下一步/生成）。Ref2V/FL2V 生成 H3 六段式提示词（`subject_definitions/summary/retention_analysis/detailed_description/overall_soundscape/non_diegetic_music`）；支持 S1/S2（S2 可选）、每角色最多 2 张参考图、可选场景参考图、可选音频参考与用途、动作链+微表情、多行对白（`S1:`/`S2:`）。FL2V 明确：首/尾帧是关键帧，不写 `<Picture N>`；`<Picture/Audio N>` 仅指参考素材槽位。 |
| Win11 样式兼容 | `main.go`/`telah3.exe.manifest`：嵌入 manifest；优先 `Segoe UI Variable`（回退 `Segoe UI`/`Microsoft YaHei UI`）；通过 `dwmapi` 尝试设置暗色标题栏与圆角（不支持则静默跳过）。                                                                                                                                                                                                  |
| 资源区可读性     | `pages.go`/`upscale.go`：将资源区 TabWidget 切换改为按钮选择器（同功能），改善深色主题下标签可读性。                                                                                                                                                                                                                                                                         |
| 输出预览行      | `main.go`：移除禁用的“本次输出 / Output”输入行；`refreshOutputPreview()` 保留为空操作以兼容现有调用。                                                                                                                                                                                                                                                                   |
| 应用图标       | `Tela EasyUIico.ico` + `telah3.rc` + `rsrc_windows_amd64.syso`：exe 嵌入图标资源。                                                                                                                                                                                                                                                                  |
| README/发布  | `README.md` 改为英文主文档（强调免安装/免配置/直接使用），新增 `README.zh-CN.md`；`release.ps1` 调整为从 `D:\tela\tela-easyui` 打包，产物名 `Tela-EasyUI-<version>-win64`，包含 `README.zh-CN.md` 与 `Tela-EasyUIico.ico`。                                                                                                                                                         |

### 11.3 验证

- `go vet ./...`：通过（2026-12-16）
- `go test -count=1 ./...`：通过（`ok telah3 0.185s`，`? telah3/internal/core [no test files]`）
- 已构建：`D:\tela\Tela-EasyUI.exe` / `D:\tela\tela-h3-gui.exe`（0.1.3，GUI，带图标）
- GUI 实机点击验证：未在本次自动化环境完成（需人工确认向导流程/保存载入弹窗/图标与 Win11 样式）。

### 11.4 2026-12-17 补充（默认语言 / 最大化 / 前缀 / 文档）

| 项       | 说明                                                                                                                                         |
| ------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| 默认语言与记忆 | 新配置默认 `Language: en`（`internal/core/config.go`）；设置为中文后写入 `telah3-config.json`，下次启动读取并恢复中文。新增 `config_defaults_test.go` 锁定默认英文、中文归一化与持久化行为。 |
| 窗口最大化   | `main.go` 启动显示窗口后调用 `ShowWindow(SW_MAXIMIZE)`；切换语言会重启进程，新进程同样最大化。                                                                          |
| 输出文件前缀  | 新配置默认 `tela-easyui-`（`DefaultUI().OutputPrefix`）；已有配置里的自定义前缀继续保留，不覆盖。                                                                      |
| README  | 加入 GitHub 风格徽章、项目优势/对比表、截图（`docs/assets/screenshot-hero.png`）与文末作者简介；`release.ps1` 已把 `docs` 纳入绿色包。                                        |

### 11.5 2026-12-17 发布前整理

| 项     | 说明                                                                                                                                                          |
| ----- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 窗口图标  | `main.go` 启动时用 `walk.NewIconFromResourceId(1)` 读取内嵌图标并调用 `mw.SetIcon()`，标题栏左上角与任务栏显示用户图标；内嵌资源缺失时回退到包内 `Tela EasyUIico.ico`。                                 |
| 深色标签  | `settings_dialog.go` 的 `dialogDirRow()` 改用 `newFixedDarkText()`；设置/环境检查中的目录标签改为浅灰色，和其他文字一致。                                                                 |
| 默认值落地 | 代码默认语言为 `en`、默认输出前缀为 `tela-easyui-`；本机 `D:\tela\telah3-config.json` 中旧的 `bubu` 已重置，中文界面设置保留。                                                                |
| 文档    | 两份 README 增加“首次启动英文最大化、中文记忆、默认前缀”说明，并在文末保留作者简介；`DEVELOPMENT_LOG.md` / `ARCHITECTURE.md` 同步最新行为。                                                             |
| 发布脚本  | `release.ps1` 在 `D:\tela\release` 内生成临时 exe（不写系统临时目录），用 `go test -count=1`，显式清除 staged 的用户数据，并改用 .NET `ZipFile` 打包以避免 `Compress-Archive` 占用文件的问题。           |
| 仓库整理  | `.gitignore` 保留对 `bin/models/outputs/prompts/cache/release/config` 的忽略，并为 `go project/rsrc_windows_amd64.syso` 加例外，确保克隆后仍可复现内嵌图标构建。源码/文档已在本地 Git 提交，未 push。 |

### 11.6 2026-12-17 README 徽章离线可用

- README 顶部原来的 4 个徽章来自 `img.shields.io` 远程图片；MarkText 等本地 Markdown 预览器在无网络/证书受限时会显示为加载失败。
- 已把 4 个徽章保存为 `docs/assets/badges/*.svg`，并改成相对路径引用；GitHub 与本地离线预览都能显示，截图仍继续使用 `docs/assets/screenshot-hero.png`。

---

## 12. 2026-12-18 / 19 队列系统 + Server 执行（Phase 0-5.5）

> 状态文档：`QUEUE_SERVER_PLAN.md`（分阶段计划 + 执行记录）。本节是开发日志摘要。
> 版本目标：`v0.2.0`。基线：`v0.1.4`（commit `a184d9e`）。

### 12.1 目标

- 增加**任务队列**：可编辑、可重跑版本（v002）、可持久化恢复（关机/断电不丢）。
- 队列执行使用 **`tela serve` 常驻服务**，复用同一服务会话减少重复加载权重。
- 支持**暂停后关闭软件、下次继续**；**异常关机/断电后恢复队列**。
- 为未来**网络渲染**预留松耦合结构（本版不实现网络渲染）。

### 12.2 分阶段完成记录

| Phase | 内容 | 状态 | 关键产出 |
|---|---|---|---|
| 0 | serve API 探测定稿 | ✅ | `GET /health`、`GET /v1/models`、`POST /v1/images/generations`（b64_json）、`POST /v1/videos` + poll + content + delete |
| 1 | 队列领域模型 + 持久化 | ✅ | `internal/core/queue_model.go`、`queue_store.go`（原子写）、`queue_naming.go`（版本化编号） |
| 2 | engine 接口 + oneshot 适配 | ✅ | `internal/engine/types.go`（Backend/Job/JobSpec）、`internal/engine/oneshot/backend.go` |
| 3 | local serve 后端 | ✅ | `internal/engine/serve/`（backend_local / lifecycle_local / client_http / schema）；真实 smoke：同会话 2 个 image 任务通过 |
| 4 | 队列调度器 | ✅ | `internal/queue/queue_service.go`（开始/暂停/结束/取消/重跑/排序/回收）；`internal/engine/fake/backend.go`；7 个调度测试 |
| 5 | GUI 接入与持久化恢复 | ✅ | `queue_page.go`（队列页 UI）；第 5 导航标签；oneshot 门禁；关闭停服；崩溃恢复 |
| 5.5 | 队列智能路由 | ✅ | `internal/engine/router/`（serve/oneshot 混合执行）；按钮移位；回收下拉框；18 个路由测试 |

### 12.3 Phase 5.5 设计要点

**执行规则（用户确认）：**
1. 相邻任务同类型且 serve 支持 → 复用 serve 会话，免重载权重；连续完成 N 个后重启一次（下拉框，默认 10）
2. 相邻任务类型不一致但都支持 serve → 关旧 serve → 按新类型重启
3. 不支持 serve 的任务（超分/参考素材/首尾帧/LoRA）→ 先关 serve 让出显存 → oneshot 串行执行
4. 队列结束/暂停/关机 → 停 serve 释放显卡

**路由决策：**
- 图片（无参考图）→ serve image 端点
- 纯文本视频 → serve video 端点（fl2va / ref2va checkpoint 按模式）
- 带参考素材/首尾帧/LoRA/超分 → oneshot 兜底

**待补测项：** serve 是否支持加载 LoRA（用户了解可能支持，Phase 0 未深测；若支持则改路由）。

### 12.4 测试记录（2026-12-19）

| 测试 | 结果 |
|---|---|
| `go build ./...` | ✅ |
| `go vet ./...` | ✅ |
| `go test ./... -count=1` | ✅ 6 包全过 |
| `go test -race ./... -count=1` | ✅ 无 race |
| Router 路由决策（12 子测试） | ✅ |
| Router 会话管理（6 测试） | ✅ |
| Queue 调度器（7 测试） | ✅ 含 race 修复 |
| exe 构建 + 启动验证 | ✅ responding=True |
| GUITEST 自动化 smoke | ⚠️ 桌面显存占满（11.2/12GB）tela 拒绝启动，环境问题非代码 bug |

### 12.5 修复记录

| 问题 | 修复 |
|---|---|
| 队列页 stack overflow（新建 layout 递归） | 复用 `newWorkflowPage` 已有 VBoxLayout |
| 队列页 deadlock（refresh 持锁调 SetModel 触发回调再锁） | refresh 先释放锁再更新 UI |
| `recycleLabel` 参数类型 | `L(fmt.Sprintf(...))` → `fmt.Sprintf(L(...), n)` |
| race 模式 `ServerRunning` 时序 | `waitFor` 加 `st.ServerRunning` 条件 |
| `ServeFactory` 签名不匹配 | 改为 `(engine.Backend, error)` |

### 12.6 Git 提交

```
a184d9e v0.1.4: portable path fix, wizard spacing, quick defaults  (基线)
0769564 v0.2.0 Phase 1-5: queue model, engine backends, serve adapter, scheduler, GUI integration
bcc116e fix: queue page stack overflow + deadlock on startup
ea41854 Phase 5.5: queue smart routing (serve/oneshot hybrid)
67c2fdf docs: Phase 5.5 implementation status + test record
```

### 12.7 下次继续的工作

1. **手工 smoke 测试**（用户）：加入任务→运行；暂停后关闭重开仍 paused；继续完成；0001 重跑出 v002；超分入队 oneshot 兜底
2. **serve LoRA 支持补测**：探测 `/v1/videos` / `/v1/images/generations` 是否接受 lora 字段
3. **Phase 6 收尾**：不支持参数提示、配置项（recycleAfterN/端口/自动继续开关）、日志完善、文档更新、版本打包


---

## 13. 2026-12-20 音频模式改造 + 测试收尾（关机前记录）

### 13.1 背景/问题

- 用户反馈：参考视频+参考音频后，生成视频只把参考音当音轨播放，角色没有按提示词念台词。
- 本地环境：`sfumato tela 0.5.25 (abi v5)`（`D:\tela\bin\tela.exe --help` 已确认）。

### 13.2 调查结论（已确认，基于 tela 0.5.25 CLI + sfumato-ai/tela 文档）

- `--audio <forced|generate|none|path[:start-end]>`
  - `path`：输出音轨/配音来源（不占 `<Audio K>` 标签）。
  - `generate`：明确要求生成音频（包括 T2V 说话场景）。
  - `none`：静音。
- `--ref <voice.wav>`：音色参考（离散 `<Audio 1..N>`）。编号按 CLI `--ref` 顺序、类型内独立计数；N>=2 自动切 generate 且拒绝 forced。
- 角色“照着说”必须同时有：说话人绑定 `(S1)/(S2)` + 台词标签 `<d>[Language] ...</d>`。只有 `(S1)` 只绑定音色，不等于开口说。
- `--audio forced` 做音频替换/配音时不要写 `(S1)`/`<d>`（避免嘴型冲突/双音轨感）。
- `||` 多窗口提示词要配 `--window-frames` 才是真窗口续接渲染（本轮未做 UI）。

### 13.3 代码改动（已提交）

- `internal/core/config.go`：新增 `UIState.AudioMode`（none/generate/voiceRef/track）+ `NormalizeAudioMode`；`MergeUI` 从旧 `Audio bool` 迁移。
- `internal/core/queue_model.go`：`TaskParams.AudioMode` 入队快照。
- `internal/engine/types.go`：`Request.AudioMode`。
- `run.go`：`planInput.audioMode`；`buildPlan` 四模式映射：
  - none -> `--audio none`
  - generate -> `--audio generate`
  - voiceRef -> 音频文件走 `--ref`（音色）+ `--audio generate`
  - track -> 首个音频走 `--audio <path>`（输出音轨），不作为 `--ref`
  - image 强制 none；track 无音频文件回退 generate；旧 `audio bool` 兼容。
- `main.go`：音频复选框 + 模式下拉框（无音频/合成语音/音色参考/音轨配音）；collect/restore/applyModeControls 联动。
- `queue_page.go`：任务快照与 buildQueueSpec 透传 `AudioMode`。
- `internal/engine/router/router.go`：`AudioMode==track` 路由 oneshot（serve 无音频轨道支持）。
- 测试：`internal/engine/router/router_test.go` 新增 3 个路由用例；新增 `audio_mode_test.go`（buildPlan 7 子测试）；修复 `queue_service_test.go` cancel 测试 race 时序（等待 `ServerRunning`）。

### 13.4 已执行测试（本轮实际跑过）

| 测试 | 结果 | 说明 |
|---|---|---|
| `go vet ./...` | ✅ | 通过 |
| `go test ./... -count=1` | ✅ | 56 tests PASS（6 包；engine/fake 无测试文件） |
| `go test -race ./... -count=1` | ✅ | 通过（中途遇到一次瞬时 build cache failed，重跑通过） |
| Router 路由决策 | ✅ | 15 子测试，含 track image/video -> oneshot、voiceRef -> serve |
| `audio_mode_test.go` | ✅ | 7 子测试覆盖 none/generate/voiceRef/track/图片强制none/track空音频回退/旧字段兼容 |
| 配置/路径/LoRA/输出命名/队列持久化等既有单测 | ✅ | 随全量 `go test` 通过 |
| exe 构建 | ✅ | `go build -o D:\tela\Tela-EasyUI.exe .` / `D:\tela\tela-h3-gui.exe` |
| exe 启动响应（无真实渲染） | ✅ | 启动后 `responding=True`，已关闭 |
| 真实 oneshot T2V（none） | ✅ | tela 0.5.25，RTX 3080 Ti，22帧/8步/640x384；输出 `D:\tela\outputs\_agent_test_t2v_none.mp4`（87163 bytes） |
| 真实 oneshot T2V（track 配音） | ✅ | `--audio <wav>`；输出 `D:\tela\outputs\_agent_test_t2v_track.mp4`（90114 bytes），测试音频 `D:\tela\outputs\_agent_test_tone.wav` |

### 13.5 未执行/受限测试（需要后续手工或空闲显卡）

| 项目 | 状态 | 原因/后续做法 |
|---|---|---|
| GUI 手工 smoke（本轮） | ⏸ 未做 | 需要人工点 UI：四模式音频实际出片、查看命令确认参数、音色参考+`(S1)`+`<d>` 台词口型同步 |
| GUITEST 自动 smoke（真实渲染） | ⏸ 未做 | 避免占用显卡；之前曾因显存占满失败。后续空闲显卡再跑 `TELA_H3_GUITEST=1` |
| serve `/docs` 冒烟（按 GUI 路径） | ⚠️ 未通过/未完成 | 用 render 风格参数起 `tela serve` 报 `unknown option 'size'`（serve 不接受 render 参数）；最小 `serve --checkpoint ... --spark on --port` 可启动并加载模型，但本次未等到 `/docs` 就绪即停止（显存/时间风险）。需按 serve 真实 schema 专项 smoke |
| 队列真实 serve 路径出片 | ⏸ 未做 | 依赖 serve 专项 smoke 通过后再测 |
| 队列 GUI 恢复/重跑/超分兜底/track 入队兜底 | ⏸ 未做 | 需要手工操作 GUI |
| 首尾帧/参考图/参考视频+音色参考真实出片 | ⏸ 未做 | 需要空闲显卡与真实素材 |
| 更高步数/正式质量出片 | ⏸ 未做 | 本轮仅做低步数 smoke（8 steps） |

### 13.6 需要用户后续手工重点验证

1. 参考视频页：选“音色参考”+ 拖入音频 + 提示词写 `(S1)` 和 `<d>[Chinese] ...</d>` -> “查看命令”应含 `--audio generate` 且音频文件走 `--ref`；出片角色应按台词说话。
2. 参考视频页：选“音轨配音”+ 拖入音频 -> “查看命令”应含 `--audio <该音频路径>` 且该音频不应再出现为 `--ref`。
3. 选“无音频” -> `--audio none`；选“合成语音”且无音频参考 -> `--audio generate`。
4. 图片模式：音频应被强制关闭/none。
5. 队列：track 任务入队后应走 oneshot（日志显示 oneshot 兜底原因）；暂停/结束后 serve 被停止。

### 13.7 风险/后续待办

- Prompt wizard 仍未自动生成 `<d>...</d>`/说话人模板（用户最容易漏）。
- `serve` 的真实可用参数/健康检查/视频接口需按 0.5.25 schema 重新 smoke（本轮仅确认最小启动会加载模型）。
- serve 是否支持 LoRA 仍未确认；当前 router 对 LoRA 保守走 oneshot。
- `||` + `--window-frames`/`--shots`、`--first-frame :prompt`/局部锁定 UI 未做。

### 13.8 Git 状态（本记录写入时）

- 分支：`main`（未推送）
- 最近提交：
  - `b0c38b3` test: audio_mode_test.go buildPlan audio mode verification (7 subtests)
  - `9b4de75` Phase 5.5 audio overhaul: 4-mode audio dropdown + track routing
  - `7670f27` docs: development log entry for queue system (Phase 0-5.5)
- 本文件本次追加为未提交文档记录（准备提交）。

---

## 14. 2026-12-20 真实 smoke 全覆盖 + 队列/路由缺陷修复

### 14.1 目标与约束

- 继续“先自动化/模拟、后人工体验”的策略：把四个功能页的 UI 参数选择映射到正确的 oneshot 命令或本地 serve API，并用真实低压力 smoke 逐项确认。
- 全程一次只跑一个真实任务；分辨率 640x384、22 帧、4/8 步；不并发渲染/serve；不写入 `D:\Comfy-Desktop\ComfyUI-Shared`（只读模型源）。

### 14.2 本轮发现并修复的问题

| 问题 | 修复 |
|---|---|
| `Router` 只有 `ServeInfo()`，队列调度器查找的是 `ServerInfoProvider.ServerInfo()`，导致队列文件不记录 serve listen/PID | 增加 `Router.ServerInfo()` 委托（保留 `ServeInfo()` 兼容），并加编译期接口断言与单测 |
| 路由只把 `AudioMode==track` 判为 oneshot；`generate`/`voiceRef` 在没有 LoRA/参考素材时会误走 serve，serve 不会生成语音 | `audioNeedsOneshot()` 覆盖 generate/voiceRef/track；image/video 均保守走 oneshot；路由用例更新 |
| 队列持久化任务重建 oneshot plan 时漏传 `task.Params.AudioMode`，入队后音频模式退回 none | `planInputFromTask` 补 `audioMode`；新增队列重建音频模式单测 |
| 队列执行超分没有做 24 fps 后处理，任务会标记成功但输出只有 `-tela-*` 临时文件 | 队列新增可注入 `ResultFinalizer`；GUI 注入 `finalizeQueueResult` 调用真实 `convertUpscaleFPS`；失败标记任务失败；新增 2 个 finalizer 单测 |
| 路由器 oneshot 兜底没有日志，路由日志异步乱序 | oneshot 兜底写明确日志；`logf` 改为同步（UI sink 非阻塞） |
| 直接超分 smoke 漏调 UI 的 24 fps 后处理，误判为渲染失败 | smoke 调用真实 `convertUpscaleFPS` 后通过；不是产品 bug |

### 14.3 自动化/模拟覆盖（无真实 GPU）

- 新增 `ui_workflow_test.go`：模拟四个功能页生成队列任务，再验证 plan/路由/serve API 参数：
  - Image：纯图 → serve image 会话；校验 model/prompt/size/seed/response_format；
  - Ref2V：track 音频 + 参考图 → oneshot；`--audio <wav>`、`--ref <image>`，音轨不再走 `--ref`，LoRA 参数正确；
  - FL2V：首尾帧 → oneshot；`--first-frame`/`--last-frame`/`--lora`/`--audio none` 均正确；
  - Upscale：`--upscaler` + `TempOutPath` + oneshot；
  - 额外：队列重建保留 `generate` 并强制 oneshot；纯文本视频 → serve video 请求字段正确。
- `internal/queue/queue_service_test.go`：新增 finalizer 成功改写输出路径、finalizer 失败标记任务失败两个测试。
- `internal/engine/router/router_test.go`：voiceRef/generate 不再误走 serve，`ServerInfo()` 委托断言。
- `go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 全部通过。

### 14.4 真实低压力 smoke（逐项串行）

| 项目 | 执行方式 | 结果 | 输出 |
|---|---|---|---|
| local serve 图片（2 张） | `TELA_SMOKE=1 go test ./internal/engine/serve -run TestSmokeLocalServeTwoImages` | ✅ 510.56s | `b64_json` PNG 落盘 |
| local serve 视频 | `TELA_SMOKE_VIDEO=1 go test ./internal/engine/serve -run TestSmokeLocalServeVideo` | ✅ 383.10s | `/health`→`/v1/models`→创建/轮询/下载/删除全通 |
| oneshot generate 语音 | `TELA_SMOKE_AUDIO=1 go test . -run TestSmokeUIPlanGenerateSpeech` | ✅ 375.18s | `_agent_smoke_generate.mp4` 160662 B；ffprobe 有 AAC 32kHz/2ch |
| oneshot voiceRef 音色参考 | `TELA_SMOKE_VOICEREF=1 go test . -run TestSmokeUIPlanVoiceRef` | ✅ 356.40s | `_agent_smoke_voiceref.mp4` 129532 B；ffprobe 有 AAC 32kHz/2ch |
| FL2V 首帧 | `TELA_SMOKE_FIRSTFRAME=1 go test . -run TestSmokeUIPlanFirstFrame` | ✅ 483.45s | `_agent_smoke_firstframe.mp4` 68980 B |
| 超分（直接渲染路径） | `TELA_SMOKE_UPSCALE=1 go test . -run TestSmokeUIPlanUpscale` | ✅ 47.32s | `_agent_smoke_upscale.mp4` 505258 B（含 24 fps 后处理） |
| 队列超分（Add→Start→oneshot→Finalize） | `TELA_SMOKE_QUEUE=1 go test . -run TestSmokeQueueUpscale` | ✅ 46.69s | `_agent_smoke_queue_upscale.mp4` 486632 B；队列回到 idle、server 信息清空 |
| 队列图片（Add→Start→serve session） | `TELA_SMOKE_QUEUE_IMAGE=1 go test . -run TestSmokeQueueImage` | ✅ 374.17s | `_agent_smoke_queue_image.png` 170214 B；日志确认 serve session started |

- 之前手工命令里的 `tela: unknown option 'size'` 已确认是 smoke 命令写错，不是程序 bug；正确 serve 启动参数为 `serve --listen --models --checkpoint --max-queue --job-ttl-s`。

### 14.5 新增 opt-in 测试入口

- `internal/engine/serve/smoke_local_test.go`：`TELA_SMOKE_VIDEO=1`。
- `smoke_plan_test.go`：`TELA_SMOKE_AUDIO=1`、`TELA_SMOKE_VOICEREF=1`、`TELA_SMOKE_FIRSTFRAME=1`、`TELA_SMOKE_UPSCALE=1`。
- `smoke_queue_test.go`：`TELA_SMOKE_QUEUE=1`、`TELA_SMOKE_QUEUE_IMAGE=1`。
- 默认 `go test ./...` 不会触发这些真实 GPU smoke。

### 14.6 仍待人工/后续

- GUI 手工交互与体验：拖放、提示词模板、音频下拉联动、队列按钮/暂停恢复/重跑编号、预览与日志观感。
- Prompt wizard 仍未自动插入 `(S1)/(S2)` + `<d>[Language] ...</d>`。
- serve LoRA 支持未确认，当前保守走 oneshot。
- `||` + `--window-frames`、`--shots`、`--first-frame :prompt`、局部锁定 UI 未实现。

---

## 15. 2026-12-20 serve refs 能力再调查（用于后续继续开发）

### 15.1 当前代码状态（本记录写入时）

- HEAD：`c3c215b fix: full UI-plan routing coverage and queue finalizer`，分支 `main`，未 push。
- 工作区新增未跟踪文件：`internal/engine/serve/probe_serve_api_test.go`（真实 serve API/schema 探测，opt-in）。
- 当前 `Router.Route()` 仍然把 **参考图/参考视频/参考音频(generate、voiceRef、track)、首尾帧、LoRA、超分** 路由到 oneshot；只有无参考的 image 和纯文本 video 路由到本地 serve。
- `internal/engine/serve/schema.go` 的请求结构仍只有 model/prompt/size/frames/seed；`client_http.EncodeMultipart` 只是为将来 refs 上传预留。

### 15.2 证据：旧的“Phase 0 serve 不支持 refs”结论已经过时

| 来源 | 发现 |
|---|---|
| 本地 `D:\tela\bin\tela.exe` | `sfumato tela 0.5.25 (abi v5)`；二进制字符串含 `/v1/images/edits`、`/v1/videos`、`/v1/refmods`、`input_reference`、`image_url`、`multipart/form-data is only supported on /v1/images/edits`、`--allow-local-paths` |
| 上游 `sfumato-ai/tela` `docs/cli.md` | `/v1/images/edits` 支持 multipart 或 JSON 的 `image`/`ref` 上传与结构化 refs、mask/inpaint；`/v1/videos` 支持 JSON/multipart 的 `input_reference`、结构化 `refs[]`、`shots`、preview、mask |
| 上游源码 `native/apps/tela/serve/routes.cpp` | JSON 字段明确支持 `refs`/`images`/`videos`/`audios`（对象可为 `data` URI 并带 `size`/`window`/`prompt_only` 修饰）；multipart 文件字段名支持 `image`/`images`/`ref`/`refs`/`video`/`videos`/`audio`/`audios`/`input_reference`；还支持 `options` 数组传 `key=value`；serve 启动参数支持 `--lora` 与 `--allow-local-paths` |
| `D:\tela\probe_results\*` | 早期探测已经拿到 `/v1/models`、`/v1/videos` 创建/轮询/删除、`/v1/images/edits` 400 等结果；400 来自当时字段名/格式不对，不能证明不支持 |

**结论（仅源码/文档层）**：serve 本身具备 reference image / reference voice / reference video 的 API 能力；此前“serve 不支持 refs，所以必须 oneshot”的假设需要以真实本机 smoke 复核。尚未改动 `router.Route()` 与 serve client，因为真实 GPU smoke 没做。

### 15.3 已经准备的专项探测

- 新增 `internal/engine/serve/probe_serve_api_test.go`：`TELA_PROBE_SERVE=1` 时启动真实本地 serve（127.0.0.1:18769，不提交渲染任务），依次请求 `/openapi.json`、`/docs`、`/api-docs`，把响应保存到 `D:\tela\outputs\_agent_serve_probe*`，并打印路径与 schema 字段。
- 默认运行不会触发；已完成 `gofmt`/`go vet`。
- 实际运行（2026-12-20，343.15s）：serve 正常启动并就绪，但 `/openapi.json`、`/docs`、`/api-docs` 全部返回 `404`：
  `{"error":{"code":"not_found","message":"no route for GET /openapi.json",...}}`。
  响应已保存到 `D:\tela\outputs\_agent_serve_probe*`。结论：**本机 0.5.25 serve 没有 OpenAPI 文档**，只能以上游源码/文档作为 schema 依据，并用真实任务探测字段是否可用。
- 新增 `internal/engine/serve/smoke_serve_refs_test.go`（opt-in，`TELA_SMOKE_SERVE_IREF/AREF/VREF`），绕过 GUI 路由直接向真实 serve 提交参考图/参考语音/参考视频任务；已 `gofmt`/`go vet`，默认 `go test` 不触发。

### 15.4 下一步（按顺序，低压力）

1. ~~本机无渲染任务时单独运行 Probe~~ 已完成，结论见上。
2. ~~检查 `/openapi.json` 等~~ 均已 404；改为逐个真实任务 smoke 验证具体字段。
3. 真实低压力 smoke（320x192 / 22 帧 / 4–8 步，一次只跑一个）：
   - ✅ 参考图：`TELA_SMOKE_SERVE_IREF=1 go test ./internal/engine/serve -run TestSmokeServeReferenceImage -count=1 -v`，378.97s PASS。multipart `image` 上传被 `/v1/images/edits` 接受，输出 `D:\tela\outputs\_agent_serve_iref.png`（75,277 B）；日志确认 FL2VA + 8-step LoRA + `--steps 8 --shift 6/3` 正常渲染。
   - ✅ 参考语音：`TELA_SMOKE_SERVE_AREF=1 go test ./internal/engine/serve -run TestSmokeServeReferenceVoice -count=1 -v`，368.77s PASS。multipart `audios` + `options=["audio=generate"]` 被 `/v1/videos` 接受，日志 `audio_refs count=1 mode=generate ref_t=36`，输出 `D:\tela\outputs\_agent_serve_aref.mp4`（203,004 B）。
   - ✅ 参考视频：`TELA_SMOKE_SERVE_VREF=1 go test ./internal/engine/serve -run TestSmokeServeReferenceVideo -count=1 -v`，353.89s PASS。multipart `videos` 上传被 `/v1/videos` 接受，输出 `D:\tela\outputs\_agent_serve_vref.mp4`（31,776 B）。
4. **实测结论**：serve 确实支持三类 refs（image/audio/video），旧的“只能 model/prompt/size/frames/seed”假设已作废。但当前生产代码仍未改：是否把 Ref2V/Img/LoRA 改走 serve 涉及 schema/client/router/队列会话设计，留作下一步实现任务。
5. **暂停项**：用户已开始占用显卡，首尾帧/last-frame 与音轨配音的 serve 真实 smoke 暂不执行；当前只记录已完成的三项结果，等待下一步命令。

### 15.5 构建与人工测试交接（2026-12-20）

- 重新构建并复制到人工测试目录：
  - `D:\tela\Tela-EasyUI.exe`
  - `D:\tela\tela-h3-gui.exe`
- 构建前检查：`go vet ./...` 通过；`go test ./... -count=1` 通过。
- 构建命令：go build -trimpath -ldflags "-H windowsgui -s -w" -o 'D:\tela\release\_manual_build_Tela-EasyUI.exe' .
- 版本验证：`D:\tela\Tela-EasyUI.exe --version` 输出 `Tela-EasyUI 0.1.4`。
- 本轮 serve refs 探测产物已从 `D:\tela\outputs` 归档到 `D:\tela\probe_results\serve_refs_2026-12-20`，并附 `README.txt` 说明；`D:\tela\outputs` 中不再保留 `_agent_serve_probe*` / `_agent_serve_*`。
- 已删除 `D:\tela` 根目录旧的 `serve_probe*` / `serve_up*` 零散探测日志。

### 15.6 三项 smoke 证据汇总

| 能力 | 请求 | 关键证据 | 输出 |
|---|---|---|---|
| 参考图 | `POST /v1/images/edits` multipart `image` | serve 日志 `render · still`；FL2VA + 8-step LoRA，0.06 MP / 21.0s | `_agent_serve_iref.png` 75,277 B |
| 参考语音 | `POST /v1/videos` multipart `audios` + `options=["audio=generate"]` | 日志 `audio_refs count=1 mode=generate ref_t=36` | `_agent_serve_aref.mp4` 203,004 B |
| 参考视频 | `POST /v1/videos` multipart `videos` | 日志正常 render，0.06 MP / 16.5s | `_agent_serve_vref.mp4` 31,776 B |

- 三个测试全部 opt-in，单次只跑一个；默认 `go test ./...` 不触发 GPU/serve。
- 三次 serve 启动均通过 `--lora <file>` 成功加载对应 LoRA，说明 serve 端的 LoRA 负载也是可用的；但这还不是“请求级 lora 参数”支持，路由改动仍需设计。
- 首尾帧（`first-frame`/`last-frame`）与音轨配音（track audio）真实 smoke 已暂停，等待用户下一步命令；不要启动 GPU/serve 任务。

### 15.7 后续恢复顺序

1. 如果首尾帧或音轨配音真实 smoke 证明不支持/字段不兼容，把证据写回本节，继续保守 oneshot。
2. 如果支持，再按低压力单任务方式补测，并只在真实 smoke 证明后修改 `serve/schema.go`、`client_http.go`、`backend_local.go`、`router.Route()` 与测试。
3. 任何代码改动后重建 `D:\tela\Tela-EasyUI.exe` / `D:\tela\tela-h3-gui.exe`，跑 `go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1`，并提交。

---

## 16. 2026-12-21 第一步：队列/界面可用性修复（未改路由语义）

计划保存在 `UI_FIX_PLAN.md`。本节按人工反馈逐项落地，未运行任何 GPU/serve 真实任务。

### 16.1 图片模式

- 隐藏时长、帧数、按帧计时、音频勾选与音频模式行，而不是仅禁用；内部仍强制单帧/无音频。
- 参考视频/首尾帧/超分/队列模式的控件可见性保持原有语义。

### 16.2 队列模式右侧区域

- 队列页专用按钮移到右侧：开始队列 / 暂停队列 / 结束队列 / 刷新 / 服务器回收；任务页仍保留同名控件，便于两处操作。
- 队列模式隐藏开始生成、停止、查看命令、LoRA 等 oneshot 控件；非队列模式隐藏队列专用按钮与当前任务摘要。
- 选中任务时右侧显示状态、模式、标题与输出文件摘要；任务列表同时显示状态文字前缀、数量统计和 serve PID。

### 16.3 队列执行反馈

- 队列运行/停止中每 1.5 秒刷新一次状态，避免任务状态长期不更新。
- 进度条在队列模式下使用 marquee；阶段文字显示当前任务编号、状态前缀、模式、标题和已用时间，不再残留上一次的 100%。
- 调度器日志覆盖开始/暂停/结束、任务提交/开始/成功/失败/中断、serve 启动/复用/关闭/回收；router 与 serve 日志沿用 `[router]` / `[serve]` 前缀。

### 16.4 任务编辑/更新

- 队列页新增“编辑”：仅等待中的任务可编辑，参数载回对应功能页；右侧出现“更新任务”。
- “更新任务”把当前页面参数写回原任务，保留预留输出编号/版本，允许修改前缀与提示词、参考素材、LoRA、时长/帧数、种子、音频模式等。
- `Service.EditTask` 新增输出槽位校验：目录/编号/版本/扩展名保持不变时允许前缀与文件名更新，否则保留原输出。
- 新增 `TestEditTaskRoundTripAndPrefix` 覆盖字段往返、前缀改名、持久化与非法改编号。

### 16.5 验证

- `gofmt` / `go vet ./...`：通过。
- `go test ./... -count=1`：通过。
- `go test -race ./... -count=1`：通过。
- 截至本节未重建人工测试 exe；首尾帧/音轨配音 smoke 见第 17 节。

---

## 17. 2026-12-21 第三步：首尾帧 / 音轨配音 serve 真实 smoke（均通过）

按 `UI_FIX_PLAN.md`  Step 3 执行。新增 `internal/engine/serve/smoke_serve_fl_track_test.go`，两个测试默认跳过，只有显式设置 `TELA_SMOKE_SERVE_FIRSTFRAME=1` / `TELA_SMOKE_SERVE_TRACKAUDIO=1` 才提交真实任务；两项严格串行、单 GPU 任务、低压力 320x192 / 22 帧，没有并发渲染。生产路由和 serve schema 在本节期间未改动。

### 17.1 首尾帧（PASS）

- 环境：`minimax_h3_fl2va_pruned_int8_convrot` + `minimax_h3_fl2v_turbo_8step_v1.0`，serve 启动参数 `--shift 6/3 --knots <8-step> --steps 8`。
- 请求：`POST /v1/videos` multipart；`model/prompt/size/frames/seed/options=["audio=none"]`；文件字段 `ref`、`first-frame`、`last-frame`。
- 结果：`D:\tela\outputs\_agent_serve_firstlast.mp4`，102,187 B；serve 日志含 `keyframes=miss`，说明首尾帧字段被接收并参与渲染。
- 首次尝试把 `audio=none` 写成顶层 `audio` 文本字段，0.5.25 返回 400 `local file paths are not allowed over HTTP for 'audio'`；音频模式必须放进 `options`。

### 17.2 音轨配音（PASS）

- 环境：`minimax_h3_ref2va_pruned_int8_convrot` + `minimax_h3_ref2v_turbo_4step_v0.1`，serve 启动参数 `--shift 12/3 --steps 4`。
- 请求：`POST /v1/videos` multipart；`model/prompt/size/frames/seed/options=["audio=forced"]`；文件字段 `ref`、`audios`（`D:\tela\outputs\_agent_test_tone.wav`）。
- 结果：`D:\tela\outputs\_agent_serve_track.mp4`，82,639 B；serve 日志含 `audio_refs count=1 mode=forced ref_t=36`；`ffmpeg -i` 确认输出含 Audio stream。
- 关键结论：0.5.25 不接受 `options=["audio=<本地路径>"]`（400 `must be one of forced generate none`），也不接受顶层 `audio=<本地路径>`；track 必须是 `audios` 文件字段 + `audio=forced`。音色参考模式仍是 `audios` + `audio=generate`。

### 17.3 证据与校验

- 证据目录：`D:\tela\probe_results\serve_fl_audio_2026-12-21`（`README.txt`、两次通过日志、两次 400 失败日志、两个输出 mp4、输入 wav）。
- 静态/单元校验：`gofmt`、`go vet ./...`、`go test ./... -count=1` 均通过；新测试默认跳过，不影响 CI。
- 结论：serve API 已证明支持 refs、first/last frame、LoRA 加载与三种音频模式（generate/voiceRef 音色参考、track forced 音轨）。下一步才允许进入 Step 4 修改 schema/client/backend/router；本轮仍未改生产路由，未重建 exe。

---

## 18. 2026-12-21 第四步：按 smoke 证据扩展 serve 路由与请求映射

本节把第 17 节已经真实证明的能力接进生产代码；没有再启动 GPU/serve 任务，也没有写 `D:\Comfy-Desktop\ComfyUI-Shared`。生产代码保持层次解耦：UI 只构造 `engine.Request`，router 决定 serve/oneshot，serve backend 负责把请求翻译成 0.5.25 的 multipart API。

### 18.1 serve client / backend

- `internal/engine/serve/client_http.go`：新增 `CreateVideoMultipart` / `CreateImageEditMultipart` / `EncodeMultipartParts` 与 `MultipartFile`。字段按 key 排序、文件按 slice 顺序写入，因此 `ref`、`audios` 等可重复字段不会互相覆盖；原 `EncodeMultipart` 保留供 opt-in smoke 使用。
- `internal/engine/serve/backend_local.go`：
  - 视频统一走 multipart：`model/prompt/size/frames/seed/options`，文件字段 `ref`、`video`、`audios`，FL2VA 额外上传 `first-frame` / `last-frame`。
  - 音频模式由 `options` 表达：`none` → `audio=none` 且不上传 `audios`；`generate`/legacy `Audio` → `audio=generate`；`voiceRef` → 上传 `audios` + `audio=generate`；`track` → 上传首个 `audios` + `audio=forced`（无文件时回退 `audio=generate`）。
  - 图片有参考图时走 `/v1/images/edits`：首图用 `image`，其余用 `ref`；无参考图仍走原 `/v1/images/generations` JSON。
  - 删除 Phase 0 的 refs/frames/audio/LoRA 硬拦截；仅保留超分/视频路径拒绝，因为 serve 没有超分端点。
  - `Options` 增加 LoRA 字段，`Start()` 通过 `ExtraArgs` 一次性加载 `--lora`、`--spark on`、`--sampler`、`--cfg`、`--shift` 与 `--knots`/`--steps`；无 LoRA 时不添加任何额外参数。

### 18.2 router / session

- `internal/engine/router/router.go`：
  - `Route()` 按已证明能力放宽：视频 refs、FL2VA 首尾帧、完整 LoRA schedule、`generate`/`voiceRef`/`track` 音频均可走 serve；`voiceRef`/`track` 必须带音频文件，否则降级 oneshot。
  - 保守限制保留：超分永远 oneshot；image+LoRA 未证明，仍 oneshot；图片只接受图片参考（video/audio 输入 oneshot）；首尾帧只在 FL2VA 放行；LoRA 必须同时有 shift 与 knots/steps，否则 oneshot；音频文件配 `audio=none` 时仍走 oneshot，避免把 oneshot 的 `--ref <audio>` 语义误改成 serve 的 `audios`。
  - `SessionKey` 纳入 LoRA 文件、权重、sampler、shift、knots、steps。切换这些字段会关闭旧 serve 并启动新进程，避免沿用错误采样计划。
  - `Options` 新增 `ServeForSession(SessionKey)` 工厂并优先使用；旧 `Serve(checkpoint)` 保留兼容。
- `queue_page.go`：队列工厂改为 `ServeForSession`，把请求中的 LoRA schedule 传入 serve backend；`buildQueueSpec` 在任务有 LoRA 选择时用 `resolveLora` 把 schedule 填入 `engine.Request`。空选择保持为空，不会被 `resolveLora` 的推荐项意外激活。

### 18.3 测试与验证

- 新增 `internal/engine/serve/request_map_test.go`：验证 multipart 字段/文件映射、track 只取首个音频、voiceRef→`audio=generate`、track→`audio=forced`、LoRA 启动参数。
- 扩充 `client_http_test.go`：用 httptest 验证重复 `ref` 文件与 `options` 字段真实编码到 multipart。
- 更新 `router_test.go` / `ui_workflow_test.go`：覆盖 refs/首尾帧/track/LoRA 的 serve 路由、session key、oneshot 降级时的完整 plan，以及 image+LoRA、image+video/audio 的保守回退。
- 校验全部通过：`gofmt`、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1`。真实 smoke 测试仍默认跳过，只在显式环境变量下才会提交 GPU 任务。
- 本节未重建 `D:\tela\Tela-EasyUI.exe` / `D:\tela\tela-h3-gui.exe`；需要在人工 GUI 中验证 Step 4 路由时再按需重建。

---

## 19. 2026-12-21 第五步：提示词向导重建（11 步 + 六段式输出）

按 `问题汇总.txt` 的向导反馈（旧 7 步向导“生成的提示词大概率没法用”）重建参考生视频/首尾帧两种模式的提示词向导。分三个提交完成；全程未启动 GPU/serve 任务（用户占用显卡，GPU 相关验证只记录不执行），未写 `D:\Comfy-Desktop\ComfyUI-Shared`。

### 19.1 数据模型与六段式生成器（commit `f4488f3`）

- 新增 `prompt_wizard_data.go`（不依赖 walk，可单测）：
  - `wiz2Data` 承载 11 步全部输入：作品类型/风格、S1–S4 角色（启用、名称、参考图 A/B、参考音频、语音用途、描述）、场景 1/2（参考图 + 参考视频）、摄影/动画风格、每角色动作与微表情、台词（说话人/语种/文本）、环境声/配乐/补充。
  - `dialogueTiming()` 按用户要求以 5 字/秒估算时长，>15 秒只提醒不拦截。
  - `buildVideoWizardPrompt()` 输出官方六段式：`subject_definitions` / `summary` / `retention_analysis` / `detailed_description` / `overall_soundscape` / `non_diegetic_music`；每步生成的文字之间用两个回车（`\n\n`）分隔便于阅读；跳过的角色/场景自动省略；首尾帧模式额外写入“与首尾帧保持一致”并改用 `[keyframe generation]` 标签。
- 新增 `prompt_wizard_data_test.go`：覆盖 5 字/秒计时（含 75 字=15 秒临界、76 字超时）、11 步顺序与跳过留空、六段式标签顺序与空行、FL 关键帧一致性注记、多说话人前缀解析（`S2:` / `S1：`）。

### 19.2 向导 UI 接线（commit `0d321ff`）

- 新增 `prompt_wizard_video.go`：`buildVideoWizard()` 按 11 步建页——第 1 步作品类型/风格；第 2–5 步 S1–S4（默认仅 S1 启用，其余默认“跳过”）；第 6–7 步场景（默认仅场景 1 启用）；第 8 步实拍摄影参数或动画风格（线描/涂色/色彩/补充）；第 9 步每角色动作参考 `<Picture N>` + 动作选项 + 文本 + 微表情；第 10 步台词（说话人、语种、文本框，实时字数与“预计 X 秒（按 5 字/秒）”，超 15 秒红字提醒但仍可生成）；第 11 步环境声/配乐/补充。
- “跳过”按钮按当前页清空对应角色/场景/台词；生成前沿用原有的“替换非空提示词需确认”流程。
- `prompt_wizard.go` 的 `showPromptWizard` 分发改为：`wizardImg` 仍走旧图片向导，ref/FL 统一走新 `buildVideoWizard`。

### 19.3 清理旧向导死代码（commit `b2ae1d3`）

- 删除 `prompt_wizard.go` 中已被取代且不再被调用的 `buildRefWizard` / `buildFLWizard` / `buildRefWizardPrompt` / `buildFLWizardPrompt` / `fmtSubjectLine` / `fmtAudioLine` / `fmtDialogueBlock`（共 590 行）；`buildImgWizard` 与共用小控件保留。

### 19.4 验证

- `gofmt`、`go vet ./...`、`go build ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 全部通过；真实 GPU smoke 仍默认跳过。
- 过程记录：写 `prompt_wizard_video.go` 时一度用 PowerShell here-string 落盘导致编码/赋值混乱，`go build` 连续报 `assignment mismatch`；根因是手写代码里 `_, _ = a, b, c` 这类左右数量不等赋值（本身非法）叠加编码问题。改用 write 工具直接落盘、控件统一挂到标签行内后一次通过。教训：UI 文件优先用 write 工具写，编译错误先核对赋值两侧数量。

### 19.5 待办（需要显卡或人工的部分，先记录后做）

1. 重建 `D:\tela\Tela-EasyUI.exe` / `D:\tela\tela-h3-gui.exe` 后，人工 GUI smoke 新向导：跳过行为、参考图/音频下拉、台词字数与超时提醒、生成文本落入提示词框（不占 GPU）。
2. 可选低负载端到端 smoke：用向导生成的提示词跑单任务 320x192 / ~22 帧，需用户释放显卡后串行执行。
3. Step 4 路由变化的人工 GUI 验证（第 18 节遗留）仍待重建后补做。

### 19.6 关机前收尾整理（同日补充）

- 按用户要求再次检查 Step 5 向导（不 push；继续收尾；显卡可用但本次改动为向导文本/结构，无需占用 GPU 做渲染 smoke）。
- 修复提示词语言：`prompt_wizard_data.go` 现在按 UI 语言生成模板文案；中文界面输出中文六段式模板（作品类型/主体/动作/整体音效/台词/补充细节等），英文界面保持英文模板；台词内容语言仍由 Step 10 的“语种”选择决定。新增 `TestBuildVideoWizardPromptChineseUIUsesChineseTemplate`。
- 修复向导结构：原 Step 9 把 S1-S4 拆成 4 页导致实际 14 页、与“11 步”不一致；现收敛为单页 Step 9（S1-S4 动作/参考图/微表情各一行），总页数恢复为 11。Step 9 的“跳过”会清空动作/微表情输入。
- 修复 UI 文案/默认值：镜头/景别/机位/动作/微表情选项改为按语言显示；Step 11 环境声默认值按语言显示；图片向导在中文界面输出中文段落标签。`wizardVoiceUseOptions` 去掉中英混排标签。
- 修复测试数据损坏：`prompt_wizard_data_test.go` 中中文样例此前出现乱码（替换字符），已恢复为正常 UTF-8 文本。
- 验证：`gofmt`、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 全通过；`go build` 通过（临时产物已删除）。未重建发布 exe；未运行真实 GPU smoke（本次为向导逻辑/UI 文案修复，自动化已覆盖；如需可后续做单任务低负载端到端 smoke）。
- 未提交/不应提交的本地运行产物：`go project/telah3-queue.json`（运行时队列状态）。

### 19.7 exe 复制与低负载 GPU smoke（同日补充）

- 已将最新构建复制到手工测试目录：`D:\tela\Tela-EasyUI.exe`、`D:\tela\tela-h3-gui.exe`（2026-12-21 23:36 本地构建，含 19.6/19.7 修复）。
- 向导可读性/格式补丁：`summary` 将动作块与作品类型/风格块分成两个空行段落；`detailed_description` 按步骤片段分段（镜头/动作/台词/补充细节之间空行）；Step 6/7 的“跳过”现同时覆盖场景 1/2（此前只清空场景 2）。
- 低负载真实 smoke（单任务串行，GPU 空闲时执行）：
  - `TELA_SMOKE_QUEUE_IMAGE=1 go test -run TestSmokeQueueImage -count=1 -v .` PASS（505s）。输出 `D:\tela\outputs\_agent_smoke_queue_image.png`，170214 bytes。覆盖 queue + router + local serve image 路径。
  - `TELA_SMOKE_AUDIO=1 go test -run TestSmokeUIPlanGenerateSpeech -count=1 -v .` PASS（240s）。输出 `D:\tela\outputs\_agent_smoke_generate.mp4`，160662 bytes，640x384/22 帧，`--audio generate`。
  - `TELA_SMOKE_FIRSTFRAME=1 go test -run TestSmokeUIPlanFirstFrame -count=1 -v .` PASS（250s）。输出 `D:\tela\outputs\_agent_smoke_firstframe.mp4`，68980 bytes，640x384/22 帧，首帧参考。
  - `TELA_SMOKE_VOICEREF=1 go test -run TestSmokeUIPlanVoiceRef -count=1 -v .` PASS（226s）。输出 `D:\tela\outputs\_agent_smoke_voiceref.mp4`，129532 bytes，640x384/22 帧，voiceRef 走 `--ref <wav> --audio generate`。
- 未跑/跳过（有原因）：
  - `TestSmokeUIPlanUpscale` / `TestSmokeQueueUpscale`：本机缺少 `relayvsr-x2.safetensors`、`relay_vae_x2.safetensors`（跳过）。
  - `internal/engine/serve` 下 `TestSmokeServeReferenceImage/Voice/Video`、`TestSmokeLocalServeVideo`、`TestSmokeServeFLFirstLastFrame`、`TestSmokeServeTrackAudio`：真实 GPU serve smoke，前序 Step 3/4 已有证据；本次未重复跑以控制显存/时长（需要时可单独逐个跑）。
  - 人工 GUI smoke（向导交互、按钮、实际页面观感）仍待你手工测。

## 20. 2026-12-22 第二轮问题汇总（P0/P1/P2）修复与双根目录 serve 验证

按 `D:\tela\问题汇总第二版.txt` 与已确认的修复计划逐项落地；除一次 opt-in 低负载单任务 serve smoke 外，未启动其他 GPU/渲染任务，未写入 `D:\Comfy-Desktop\ComfyUI-Shared`，未 push。

### 20.1 解释项与用户决策

- “not proven via serve”：`internal/engine/router/router.go` 的保守路由回退说明，不是 serve 报错。当前 image+LoRA 尚无真实 serve 证明，因此继续 oneshot；用户已确认解释。
- “Finish / Finish queue”：`queueSvc.Finish()` 原意是停止接收新任务并让当前任务跑完。用户认为队列跑完即结束、该按钮多余，已按要求全部移除（服务层方法保留给测试/API）。

### 20.2 P0：serve 双根目录、任务更新、语言切换

- `internal/engine/serve/backend_local.go`：`Start()` 用新的 `resolveServeModelPath(settings, modelsDir, subdir, name)` 解析 checkpoint 与 LoRA。若文件在 `--models` 根内，保留裸文件名以匹配 serve 原生查找；否则按 oneshot 同样的双根目录（`Settings.ModelsDir()` 与 `ComfyModelsDir`）回退，返回绝对路径。同步更新 `b.opt.Checkpoint` / `b.opt.LoraFile`，使 serve 启动参数与 `/v1/images/generations`、`/v1/images/edits`、`/v1/videos` 提交时的 `model` 字段一致。
- 新增 `backend_local_test.go` 单测覆盖“共享根保留裸名 / 便携根返回绝对路径 / 缺失保持原名”。
- 新增 opt-in 真实 smoke `smoke_serve_workdir_lora_test.go`（`TELA_SMOKE_SERVE_WORKDIR_LORA=1`，单任务 320x192）：PASS（370s）。serve 日志确认 `model lora=D:\tela\models\loras\minimax_h3_fl2v_turbo_4step_v1.0_768p_comfyui_bf16.safetensors [path]` 与 `LoRAs ... 1.0 fold`，输出 `D:\tela\outputs\_agent_smoke_workdir_lora.png`。这正是用户 4 步 LoRA 队列失败的根因与修复证据。
- `queue_page.go`：`updateCurrentQueueTask()` 成功后改为 `a.switchMode(modeQueue)` 自动回到队列页；新增 `cancelEditTask()`，右侧新增“取消更新”按钮，随时退出编辑态并隐藏两个按钮。
- `settings_dialog.go`：新增 `hasActiveWork()`；语言切换且存在执行中渲染/队列任务时，保存前弹确认框，明确告知会重启并停止所有任务，默认取消。

### 20.3 P1：队列交互与稳定性

- `main.go`：移除右侧 Finish queue 按钮；`queueAddBtn` 仅在队列页隐藏（功能页保留，否则无法入队）；输出目录行在队列页隐藏（Reserved output 决定实际输出路径，该输入框不起作用）。
- `queue_page.go`：删除顶部重复的 开始/暂停/结束/刷新/服务器回收 工具栏；底部动作行新增“清空队列”与 Yes/No 确认；`onRerun()` 改为后台 goroutine 执行并回到 UI 线程刷新/报错，避免大输出目录扫描卡住窗口。
- `internal/queue/queue_service.go`：新增 `ClearTasks()`（保留 `activeID` 与 submitting/queued/running 任务并持久化）；`RerunTask()` 将 `NextOutputVersion` / `ReserveOutputVersion` 输出目录扫描移出 `s.mu`，用 `rerunMu` 串行化重跑，锁内仅做轻量重 reservation 防止并发 Add 撞号。
- `OnLog`：任务开始输出 `\r\n===== [queue] task start: ... =====` 醒目行并更新状态栏；成功/失败同步状态栏状态（问题 19：任务切换无日志变化）。
- 队列列表滚动条：`github.com/lxn/walk` 的 `ListBox` 创建时带 `WS_VSCROLL`，`listRow` 在 VBox 中 stretch=1，超出一屏自动出现纵向滚动条。

### 20.4 P2：超分 LoRA、向导排版与第 8 步

- `main.go`：`applyModeControls()` 在 `oneshotRows` 之后应用新 `upscaleHiddenRows`，修复原先 `h3Only` 隐藏、`oneshotRows` 又重新显示导致的超分页加速 LoRA 下拉框残留；队列模式同样隐藏。
- `prompt_wizard.go`：图片向导步骤块间由三换行收敛为单个空行，并抽出 `buildImgWizardText()` 便于单测（`prompt_wizard_data_test.go` 新增 `TestBuildImgWizardTextSeparatesStepsWithBlankLine`）。
- `prompt_wizard_video.go`：第 8 步 Mode 切换同步启用 Light 或 Anime/Extra 输入族及子控件（而非全部可改但只有一半生效），输入宽度 110/100 → 180 并加 HSpacer，减少误以为不可编辑的观感；提示文案同步说明。

### 20.5 验证与交付

- 新增单测：`TestResolveServeModelPathPrefersModelsRootAndFallsBackToWorkdir`、`TestClearTasksKeepsOnlyActiveTask`、`TestBuildImgWizardTextSeparatesStepsWithBlankLine`。
- `gofmt`（改动文件）、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 全通过；先前四项低负载 GPU smoke 证据保留。
- 重建并复制 `D:\tela\Tela-EasyUI.exe`、`D:\tela\tela-h3-gui.exe`（2026-12-22 15:09 本地构建，15,684,608 B）；启动 4 秒无崩溃。
- 待用户人工 GUI 验证：队列编辑/取消更新/清空确认、语言切换警告、超分页无 LoRA、图片与视频向导第 8 步输入、长列表滚动条。

---

## 21. 2026-12-23：时长/关键帧手输、台词窗口、运镜方式、深色双语帮助与推送前整理

本节为 push 前收尾；全部改动仅本地提交，未 push，未写入 `D:\Comfy-Desktop\ComfyUI-Shared`，未额外占用 GPU。

### 21.1 手工时长/关键帧与向导文本修复
- `main.go`、`queue_page.go`、`run.go`、`internal/core/config.go`：时长（秒）与关键帧改为 `LineEdit` 手工输入（默认 5 秒 / 121 帧），移除下拉框，双向联动换算；队列快照/编辑与渲染路径同步改用 `a.durEdit` / `a.framesEdit`。
- `prompt_wizard_data.go`：台词多行输入时按窗口切分并以 `\n||\n` 分隔，每段包含完整描述与当前台词，按 5 中文字符/秒估算 `[Shot N: X秒]`；单同样带时间标注。
- `prompt_wizard.go`、`prompt_wizard_video.go`：向导生成文本统一规范化为 CRLF 后再写入 `TextEdit`，步骤块之间保留 `\n\n` 空行，解决步骤连在一起的问题。

### 21.2 第 8 步相机/运镜与模式联动
- `wiz2Camera` 新增 `Movement`，中英文实拍相机描述加入运镜方式；`prompt_wizard_video.go` 新增“运镜方式”可编辑下拉框（11 种预设 + 手输），景别/机位/高度/镜头/景深/运镜均改为可编辑下拉框。
- `syncCameraMode()` 恢复按“实拍摄影 / 动画风格”联动启用/禁用灯光行与动画行；字段一旦启用即可自由编辑。

### 21.3 深色双语内置帮助
- 新增 `help.go` / `help_test.go`：右上角“打开输出目录”左侧新增“帮助 / Help”按钮，按 `appLang` 显示对应按钮文字与中/英文完整帮助内容（9 节，含概述、生成图片、参考生成视频、首尾帧视频、超分、提示词、队列、设置与模型、常见问题）。
- 帮助窗口采用与软件一致的深色配色；左侧目录为 `LBS_OWNERDRAWFIXED` 自绘 `ListBox`，在 `StyleItem` 中自行填充深灰底 `#27292e`、绘制浅色文字 `#e5e7eb`、选中项深蓝 `#365287`，点击目录可跳转章节；右侧为带滚动条只读 `TextEdit`。
- 实机 UI 自动化验证：中文/英文按钮与帮助内容正常；索引区像素采样主色 `39,41,46`、选中 `54,82,135`，无白底白字。
- 手工测试目录同步深色 HTML 文档：`D:\tela\帮助.html`、`help.html`、`help_en.html`（不入库）。

### 21.4 验证与推送前整理
- `gofmt`、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 全通过；新构建已复制到 `D:\tela\Tela-EasyUI.exe` 与 `D:\tela\tela-h3-gui.exe`（10,874,880 B，2026-12-23 17:35:09）。
- 新增根目录 `CHANGELOG.md` 汇总 v0.1.4 以来全部更新；`.gitignore` 忽略 `go project/telah3-queue.json`（运行时队列状态）与 `go project/HANDOFF_2026-12-22.md`（过时临时交接稿），两者保留在本地不删除。
- 22 个未推送提交整合为 3 个按功能划分的提交：帮助功能、核心功能与修复、文档与忽略规则。

### 21.5 2026-12-23 绿色发布版 v0.1.5
- 版本定为 `0.1.5`：`go project/envcheck.go` 的 `appVersion`、`README.md`、`README.zh-CN.md`、`CHANGELOG.md` 与 `go project/release.ps1` 默认版本同步更新。
- `release.ps1` 新增 `-RuntimeRoot` 参数，运行时资源（含 `bin/tela.exe`、`bin/tela.dll`、CUDA/FFmpeg 运行库、`presets`、`assets`、`include`、`lib`、帮助 HTML）优先取自 `D:\tela`，避免误打包工作副本中的旧 `0.5.22` 引擎；同时把 `CHANGELOG.md` 与独立帮助 HTML 一并放入发布包 `docs\help\`。
- 打包命令：`powershell -ExecutionPolicy Bypass -File "go project\release.ps1" -RuntimeRoot "D:\tela" -Version 0.1.5 -Zip`；产物 `D:\tela\release\Tela-EasyUI-0.1.5-win64.zip`，内置 `sfumato tela 0.5.26 (abi v5)`，不含模型权重、用户配置与渲染输出，解压即用。

---

## 22. 2026-12-30 v0.1.6 发布收尾：引擎升级 tela 0.6.3 修复 ledger gate 渲染失败

### 22.1 故障定位（`D:\tela\error render task.txt`）
- 现象：队列 `mode=ref2v` 连续失败，报错 `serve video job failed: ... cannot upgrade shared ledger gate`，失败环境引擎为 `tela 0.6.1`。
- 上游根因：tela `0.6.1` 的 serve `GateGuard` 在同线程持有共享 ledger 门闩时请求独占升级（`native/src/core/admission.cpp`）。上游 issue `#562`/`#567`/`#586`/`#591` 已确认；PR `#595` 在 `v0.6.2` 修复，并包含于 `v0.6.3`（commit `2fad9cd`，2026-12-30 发布）。一次性 `tela render`（one-shot）不受该 serve 缺陷影响。
- 本机驱动 `610.88`（CUDA UMD `13.3`），符合上游 `cu134` 包要求（驱动 CUDA 13.0+ / R580+；`install.ps1` 在驱动主版本 >=13 时同样选 `cu134`）。本机 `D:\tela\bin` 原本已带 `cublasLt64_13.dll`/`cudart64_13.dll`。

### 22.2 引擎升级与备份
- 官方包：`https://github.com/sfumato-ai/tela/releases/download/v0.6.3/tela-windows-x86_64-cu134.zip`（486,208,847 B）。
- SHA256：`c66bb825d6725f7fbb15f4c2f16b22d0a1adbc18f2d5c96681eafb74e1dc0f89`（与官方 `SHA256SUMS.txt` 一致）。
- 安装方式：先把 `D:\tela` 中被覆盖的旧 `0.6.1` 文件完整备份到 `D:\tela\backups\runtime-0.6.1-20261230-115602`，再解压覆盖（未写 `D:\Comfy-Desktop\ComfyUI-Shared`）。升级后 `D:\tela\bin\tela.exe --version` 输出 `sfumato tela 0.6.3 (abi v5)`（`abi v5` 与 GUI 兼容，`engine.h`/`recipes.json` 对比无破坏性变更）。

### 22.3 GUI 与路由兜底（`go project`）
- 队列路由 `internal/engine/router/router.go` 新增 `cannot upgrade shared ledger gate` 专项兜底：
  - `Submit` 同步报错或 `Wait` 异步报错（serve 视频任务主要在 `Wait` 才返回该错误）均识别；
  - 先 `closeServeLocked` 关闭并等待 serve 进程退出以释放显存，再用 `Oneshot` 后端以原 `spec`（`spec.Plan` 由 `buildQueueSpec` 完整生成）重跑当前任务；
  - 当前 `Router` 实例后续任务直接走 one-shot，不再反复重启坏掉的 serve；新一次队列运行会新建 `Router` 并重新尝试 serve（用户升级引擎后自动恢复 serve）；
  - `ctx` 已取消或 router 已关闭时不触发重跑；释放 `r.mu` 后再执行 one-shot，避免阻塞 UI 状态查询。附 `router_test.go` 单元测试覆盖上述分支；
  - **惰性补齐 one-shot Plan**：路由到 serve 的队列任务 `spec.Plan` 只有 `OutPath`/`Mode`（`Exe`/`Args` 为空），直接交给 `oneshot.Backend.Submit` 会报 `empty execution plan`。因此 `router.Options` 新增 `BuildOneshotPlan` 回调（生产接线为 `App.buildOneshotPlanFromRequest`，由 `engine.Request` 重建完整 `buildPlan` 命令行，保留 refs/LoRA 调度/音频参数），仅在真正需要 one-shot 兜底且 `Plan.Exe` 为空时才调用。
- 同步修复 `release.ps1`：`README.md`/`README.zh-CN.md` 优先取仓库根目录 `$Root`（此前误取 `go project\` 下的 `0.1.4` 旧副本），并同步 `go project\README*.md` 副本。

### 22.4 本地约束
- 仅本地提交、不 push；`开发规范.md` 保持忽略/不提交；不写 `D:\Comfy-Desktop\ComfyUI-Shared`。
- 本机 GPU 为 `RTX 3080 Ti 12GB`，渲染 smoke 需避开本机常驻推理服务占显存时段，串行低负载执行。

### 22.5 实测验证（2026-12-30，RTX 3080 Ti 12GB，tela 0.6.3）
- 静态与单元测试：`gofmt`（本次改动文件）、`go vet ./...`、`go test ./... -count=1` 全部通过（含路由 Submit/Wait 兜底、取消不触发重跑、惰性 `BuildOneshotPlan` 及 `buildOneshotPlanFromRequest` 保留 refs/LoRA 调度的单测）。
- 真实 GPU 串行 smoke：用户手动退出 Magnitude 释放显存（空闲约 11 GB）后单独执行
  `TELA_SMOKE_QUEUE_REF2V=1 go test -run TestSmokeQueueRef2VServe -count=1 -v -timeout 30m .`
  - 模型只读来自 `D:\tela\models`（含 int4 文本编码器与 `minimax_h3_ref2v_turbo_4step` LoRA），未读写 `D:\Comfy-Desktop\ComfyUI-Shared`；参考图 `D:\tela\outputs\_agent_smoke_first.png`（`<Picture 1>` 提示词、`640x384`、22 帧、`audio=none`），完整走生产同款 `queue -> router(ServeForSession/Oneshot/BuildOneshotPlan) -> serve` 链路。
  - 结果：连续 2 个 `mode=ref2v` 任务均 `succeeded`（`_agent_smoke_queue_ref2v_1.mp4` 78,556 B、`_agent_smoke_queue_ref2v_2.mp4` 72,997 B），总耗时 643.36 s（含权重加载）；日志无 `cannot upgrade shared ledger gate`、未发生 one-shot 兜底，且仅启动 1 次 serve 会话（复用正常）。
- 打包：`powershell -ExecutionPolicy Bypass -File "go project\release.ps1" -RuntimeRoot "D:\tela" -Version 0.1.6 -Zip` → `D:\tela\release\Tela-EasyUI-0.1.6-win64.zip`（内置 `sfumato tela 0.6.3 (abi v5)`，不含权重/用户配置/渲染输出）。

---

## 23. 2026-12-30 跨盘/多 ComfyUI 模型复用全链路统一（扫描 = 下载检查 = render = serve）

### 23.1 背景与问题
- 本机存在多个 ComfyUI 安装与跨盘权重（例如权重在 `D:\tela\models`，GUI 工作目录或 ComfyUI 模型目录在 C 盘或其他盘，目录嵌套杂乱、同名/不同精度文件混杂）。
- v0.1.6 初版递归扫描只把同盘文件硬链接到 `<WorkDir>/models`；跨盘只把路径记到 `ModelPaths`，但：
  1. `buildPlan`（one-shot）与 `serve` 仍主要靠 `--models <dir>` 让引擎自行按固定子目录找组件，跨盘/非标准子目录下的文本编码器、VAE、LoRA 等会找不到或找错同名文件；
  2. serve 启动参数里没有 `--audio-vae` 时 `/v1/models` 的 `capabilities` 不含音频能力，导致带音频链路异常；
  3. `LoraFile == ""` 时未传 `--lora` 会加载 `D:\tela\presets\default.txt` 预设 LoRA，污染基础模型会话；
  4. serve 未加 `--offline` 时可能联网尝试拉取 `taeh3_decoder` 等缓存；扫描结果在未点“保存”直接关设置窗口时可能丢失。

### 23.2 单一确定性模型解析器与扫描落盘
- 新增 `internal/core/model_resolve.go`（`internal/core` 保持无 Walk 依赖）：
  - `FindModelFile` / 组件解析：在 `Settings.ModelPaths`（key 为规范模型标识/文件名，含目录与具体文件两种形式兼容）、`<WorkDir>/models` 各子目录、`ComfyModelsDir` 及标准 ComfyUI 子目录（`diffusion_models`/`unet`/`text_encoders`/`clip`/`vae`/`loras` 等）中查找；
  - 精度感知排序：读取 safetensors 头（小文件头部读取，不加载权重）识别 dtype（如 INT4/AWQ/NVFP4、INT8 convrot、BF16/FP16），按请求精度排序，深度浅、字典序稳定者优先，避免选到同名 FP16 大文件或错误量化版本；
  - `BuildComponentArgs` 生成显式绝对路径参数：`--checkpoint`、`--text-encoder`、`--video-vae`（编码）、`--video-vae-decode`（解码）、`--audio-vae`（`NeedAudio` 或 serve 强制需要时）、可选 `--image-vae`、`--tokenizer`（`FindTokenizerDir` 查找含 `vocab.json`+`merges.txt` 的分词器目录）、`--quant`（`dit=bf16|int8|w4a4|w4a8|nvfp4|nvfp4a8`、`vae-video-enc=int8|fp16`、`vae-video-dec=int8|int8:bf16|int4|fp16`；规范 int8 DiT + int8 VAE 不额外输出 `--quant`；INT4 或 `.q_weight` checkpoint 输出 `dit=w4a8`）；
  - `ComponentFingerprint` 输出组件解析结果指纹供路由会话签名使用。
- `internal/core/models.go`：`ModelPresent`、`MissingAssets`、`ModelDoctorVisible`、`DoctorUnrecognizedAssets` 统一走该解析器。凡 `MissingAssets` 判定不缺失的模型，render 与 serve 都能解析出同一绝对路径（不变量）。仅当组件无法通过 `ModelDoctorVisible` 的标准根目录/硬链接被 `tela doctor` 看到、但绝对路径可解析时，`DoctorUnrecognizedAssets` 非空，`downloader.go` 显示双语非阻塞提示（不影响直接生成）。
- `internal/core/model_scan.go`：`ScanModelRoots` 递归扫描（跳过 reparse point/符号链接目录防止 junction 循环、跳过 cache 等无关目录，严格按 H3 文件名/精度识别，排除 RelayVSR/SeedVR2 等非 H3 同名干扰）；`MergeModelPaths` 去重合并并剔除已不存在的旧路径；`LinkDiscoveredModels` 只对同卷且精度匹配的模型在 `<WorkDir>/models` 对应子目录下 `os.Link` 硬链接，跨卷或失败绝不回退复制、绝不写 `ComfyUI-Shared` 或被扫描目录。
- `settings_dialog.go`：扫描完成立即 `MergeModelPaths` + `saveConfig(a.cfgPath, a.cfg)` 持久化 `ModelPaths`（无需等用户点保存）；`closed` 原子标志防止对话框关闭后回调访问已释放控件。

### 23.3 one-shot 与 serve 参数、路由会话隔离
- `run.go` `buildPlan`：追加 `--offline`，checkpoint 与 LoRA 使用解析后的绝对路径，组件参数由 `core.BuildComponentArgs` 统一给出（音频按 `NeedAudio` 决定）。
- `internal/engine/serve/backend_local.go`：
  - `buildServeExtraArgs` 固定传 `--start-free --offline` 与 `NeedAudio: true` 的全套显式组件参数（保证 `/v1/models` capabilities 含音频所需组件，且不预加载权重、不联网下载）；
  - `serveLoraArgs`：基础模型 `LoraFile == ""` 时传 `--lora none` 抑制 `presets/default.txt`；有 LoRA 时传解析后的 `--lora <abs>:<weight>`、`--spark on`、`--sampler`、`--cfg 1.0`、`--shift` 及 `--knots` 或 `--steps <LoraSteps>`（one-shot `lora.go` 保留原 `--steps` 调度）；
  - `resolveServeModelPath` 解析绝对 checkpoint 路径，`checkpointModelID` 返回裸文件名作为 HTTP multipart `model`（实测 tela serve 对绝对路径 `model` 返回 400 `'model' must be a bare checkpoint name...`，对不在 `/v1/models` 中的名字返回 404）；
  - `LocalBackend.Start` 计算 serve 专用 `--models` 视图目录并通过 `core.SetEnv` 同步 `TELA_MODELS`；`SessionKey` 保持裸 checkpoint 名用于 catalog 匹配，`ComponentSig` 变化时 router 自动关闭旧 serve 并以新组件参数重启。
- 新增 `internal/engine/serve/models_view.go`（纯标准库实现）：
  - 探针发现：`tela serve --start-free` 首个任务会忽略 `--checkpoint` 目录与 `ModelPaths`，只在 `<--models>/diffusion_models/<裸 model 名>`（`[explicit]`）解析主 checkpoint（其余组件按 `--text-encoder`/`--video-vae` 等显式 `[path]` 参数加载），且 `/v1/models` 列出 `<--models>/diffusion_models` 下全部 checkpoint（`data[0]` 不一定是当前模型）。
  - `serveModelsDirForCheckpoint`：若 `<preferredModelsDir>/diffusion_models/<base>` 与解析出的 checkpoint `os.SameFile` 相同，直接复用 `preferredModelsDir`；否则在 `<WorkDir>/.serve_models/<sha256(lower(dir))[:16]>/` 下创建指向 `filepath.Dir(checkpoint)` 的 `diffusion_models` NTFS 目录联接（junction）作为 `--models` 视图。创建 junction 使用纯 Go `syscall` `CreateFile` + `DeviceIoControl(FSCTL_SET_REPARSE_POINT)`（无需 `cmd.exe`、无需管理员、跨盘、零字节复制；不支持 reparse 的环境回退 `os.Symlink`）。
  - 同名 decoy 防护：即使 `<WorkDir>/models/diffusion_models` 下已有同名旧文件或硬链接，只要与目标 checkpoint 不是同一文件（`!os.SameFile`），就走独立 hash 的 junction 视图指向目标 checkpoint 所在真实目录，保证 serve 懒加载的就是扫描选定的那份权重。
  - 清理安全：绝不 `os.RemoveAll` junction；需要替换时只对链接本身 `os.Remove`（不会删除目标目录内容），从不修改 ComfyUI 目录。

### 23.4 验证结果
- 静态检查与单元测试：`gofmt`、`go vet ./...`、`go test -count=1 ./...` 全部通过。新增/更新测试：
  - `internal/core/model_resolve_test.go`：精度排序、safetensors 头识别、quant 规则、`BuildComponentArgs`、tokenizer 查找；
  - `internal/core/model_scan_test.go`（更新）：扫描精度过滤、跳过 symlink/junction、`MergeModelPaths` 去重清理；
  - `plan_components_test.go`：`buildPlan` 跨盘绝对路径组件、`NeedAudio`、`--offline`、立即 `saveConfig` 后重读配置 `MissingAssets` 为空且各主模式 plan 可解析；
  - `internal/engine/serve/serve_components_test.go`、`backend_local_test.go`（更新）：`BuildServeExtraArgs`（`--start-free --offline`、显式 `--audio-vae`、`--tokenizer`）、`serveLoraArgs`（`--lora none` 与 LoRA 调度参数）、`checkpointModelID`；
  - `internal/engine/serve/models_view_test.go`：junction 创建/复用/同名 decoy 隔离/C 盘视图指向 D 盘真实目录跨盘只读验证、安全 `os.Remove` 不删除源文件；
  - `internal/engine/router/router_test.go`（更新）：`ComponentSig` 变化触发 serve 重建、ledger gate 回退保持正常。
- 跨盘隔离真实 GPU smoke（`TELA_SMOKE_XDRIVE=1`，RTX 3080 Ti 12GB，tela 0.6.3，总耗时 865.21 s，通过后临时测试文件已删除）：
  - 环境：C 盘临时目录作为 `WorkDir`，C 盘空目录作为 `ComfyModelsDir`，本地 `models/` 为空；全部真实权重只在 `D:\tela\models`（INT8 Ref2VA/FL2VA、int4/nvfp4 TE、int8 视频 VAE、fp32 音频 VAE、turbo LoRA），分词器在 `D:\tela\assets\qwen2-tokenizer`，通过 `ModelPaths` 跨盘引用。
  - 检查：`MissingAssets` 为空，所有必需组件 `ModelPresent` 为 true。
  - serve：`--start-free --offline` 2 秒 ready，`vram_loaded:false`（空闲显存约 9736 MiB 未下降，确认未预加载权重）；`/v1/models` 含裸 `ref2va` 模型 id；junction `--models` 视图下首个懒加载任务成功读取 D 盘 checkpoint 并输出 `.mp4`（8520 B）；`b.Close()` 后进程退出、显存释放；剩余空闲显存约 9986 MiB。
  - one-shot：`--offline` 日志确认全部 7 个组件均以 `[path]` 从 D 盘绝对路径加载，成功输出 `.mp4`（9183 B）。
  - 收尾：无残留 `tela` 进程，smoke 后空闲显存约 10058 MiB；C 盘临时 `models` 目录仍为空（无跨盘复制）、D 盘权重只读未改动；探针临时脚本与 `%TEMP%\tela_serve_*` 临时目录已清理。
- 本地约束保持：仅本地 Git 提交、不 push；不提交 `开发规范.md`；不覆盖 `D:\tela\Tela-EasyUI.exe`（0.1.5）与 `D:\tela\telah3-config.json`。
