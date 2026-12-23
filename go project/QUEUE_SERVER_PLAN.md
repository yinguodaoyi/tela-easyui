# Tela-EasyUI 队列 / Server 执行开发计划

> 状态文档：按阶段推进。*每个阶段完成并验证通过后，再进入下一阶段。*

## 0. 文档状态

- 当前阶段：`Step 5 提示词向导重建完成`（代码+自动化通过）；待办：重建 exe 后做人工 GUI smoke（不占 GPU），可选低负载端到端 smoke（需用户释放显卡）
- 目标版本：`v0.2.0`（建议）
- 最后更新：2026-12-21
- 关联基线：`v0.1.4`（commit `a184d9e`，已含便携路径修复 / 向导空行 / 首次默认值）
- 关联记录：`UI_FIX_PLAN.md` Step 1–5；`DEVELOPMENT_LOG.md` 第 16–19 节

### 进展总览

- [x] Phase 0：serve API 探测定稿
- [x] Phase 1：队列领域模型 + 持久化（纯 core，已完成）
- [x] Phase 2：engine 接口 + oneshot 适配（自动化通过；GUI 手工 smoke 待确认）
- [x] Phase 3：local serve 后端（最小能力可跑通；真实 smoke 已通过：同会话 2 个 image 任务）
- [x] Phase 4：队列调度器（fake backend 测试通过）
- [x] Phase 5：GUI 接入与持久化恢复（队列页+控制+oneshot门禁+关闭停服；自动化通过）
- [x] Phase 5.5：队列智能路由（实现完成；自动化+race 通过；手工 smoke 待确认）
- [ ] Phase 6：收尾、边界处理与发布

---

## 1. 鑳屾櫙涓庣洰鏍?

褰撳墠 GUI 姣忔鐢熸垚閮介€氳繃 `tela.exe render ...` one-shot 瀛愯繘绋嬫墽琛岋細鐐瑰嚮鐢熸垚 -> 鍚姩杩涚▼ -> 鍔犺浇妯″瀷 -> 娓叉煋 -> 杩涚▼閫€鍑恒€? 
杩欏鑷达細

- 姣忎釜浠诲姟閮芥湁妯″瀷鍔犺浇鏃堕棿锛?- 鐢ㄦ埛闇€瑕佸湪灞忓箷鍓嶇瓑寰呭崟浠诲姟瀹屾垚锛屼笉鑳藉厛鎺掗槦锛?- 浠诲姟鍙傛暟娌℃湁鍙仮澶嶇殑鈥滀换鍔″揩鐓р€濓紝涓嶅埄浜庨噸璺?寰皟銆?
  鐩爣锛?- 澧炲姞**浠诲姟闃熷垪**锛堝彲缂栬緫銆佸彲閲嶈窇鐗堟湰銆佸彲鎸佷箙鍖栨仮澶嶏級銆?- 闃熷垪鎵ц浣跨敤 **`tela serve` 甯搁┗鏈嶅姟**锛屽鐢ㄥ悓涓€鏈嶅姟浼氳瘽锛屽噺灏戦噸澶嶅姞杞斤紙鍚岄厤缃换鍔★級銆?- 鏀寔**鏆傚仠鍚庡叧闂蒋浠讹紝涓嬫缁х画**锛涙敮鎸?*寮傚父鍏虫満/鏂數鍚庢仮澶嶉槦鍒?*銆?- 涓烘湭鏉?*缃戠粶娓叉煋**棰勭暀鏉捐€﹀悎缁撴瀯锛堟湰鐗堟湰涓嶅疄鐜扮綉缁滄覆鏌擄級銆?

---

## 2. 宸茬‘璁ょ殑 tela 鑳藉姏锛堟湰鏈哄疄娴嬶級

瀹炴祴鐜锛歚D:\tela\bin\tela.exe` / `D:\tela\bin\tela.dll` / `D:\tela\include\tela\engine.h`  
鐗堟湰锛歚sfumato tela 0.5.22 (abi v5)`

### 2.1 CLI

- `tela render ...`锛氬崟娆℃覆鏌擄紙鐜版湁 GUI 浣跨敤鏂瑰紡锛夈€俹ne-shot锛岃繘绋嬮€€鍑哄悗妯″瀷涓嶉┗鐣欍€?- `tela serve ...`锛氬父椹绘湇鍔★紙閫傚悎闃熷垪锛夈€?  - CLI锛歚tela serve [--models <dir>] [--checkpoint <file> | --preset <file>] [--port 8765 | --listen 127.0.0.1:8765] [--api-key <key> | --api-key-file <path>] [--crf <0..51>] [--pix-fmt yuv420p|yuv444p] [--key value ...]`
- 浜岃繘鍒朵腑瑙傚療鍒扮殑绔偣/鐘舵€佺嚎绱紙**瀛楁缁嗚妭寰?Phase 0 鎺㈡祴纭**锛夛細
  - 绔偣锛歚/v1/videos`銆乣/v1/videos/`銆乣/v1/images/generations`銆乣/v1/images/edits`锛坢ultipart锛夈€乣/v1/models/`銆乣/v1/refmods`銆乣/render`锛坉eprecated锛宍--allow-legacy-render`锛?  - 鐘舵€?闃熷垪锛歚queued`銆乣jobs_queued`銆乣jobs_in_progress`銆乣max-queue`銆乣job-ttl-s`銆乣video job queue is full`銆乣cancelled`銆乣server is shutting down`銆乣server is still loading weights`

### 2.2 C API锛堝閫夎兘鍔涳紝涓嶄綔涓烘湰鐗堟湰瀹炵幇璺緞锛?

`include/tela/engine.h` 鎻愪緵甯搁┗寮曟搸鑳藉姏锛?- `tela_open / tela_open_ex`

- `tela_render`锛堝彲閲嶅璋冪敤锛?- `tela_set`锛堟浛鎹㈤€夐」锛沜heckpoint/fold LoRA/weight format 鍙樺寲鏃舵寜闇€閲嶈浇锛?- `tela_free_vram / tela_cancel / tela_close`

缁撹锛欳 API 鑳藉姏鏇村己锛屼絾 Go/Walk 闆嗘垚鎴愭湰鏇撮珮銆傛湰鐗堟湰閫?**`tela serve`**锛汣 API 浣滀负鏈潵澶囬€夈€?

### 2.3 缁撹

- 鏈夆€滀竴娆″姞杞藉娆℃墽琛屸€濈殑鍙鏂规锛歚tela serve`锛堟帹鑽愶紝鏈増鏈噰鐢級銆?- 褰撳墠 `render` CLI 娌℃湁鐪嬪埌澶氫换鍔℃壒閲忔墽琛屽叆鍙ｏ紱`--request request.safetensors` 浠呮槸鍗曡姹傝緭鍏ュ舰鎬併€?- 鏈増鏈槦鍒楁ā寮忎笉浣跨敤 oneshot锛沷neshot 淇濈暀缁欓潪闃熷垪鎵嬪姩鎵ц銆?

---

## 3. 宸茬‘璁や骇鍝佽鍒?

1. **闃熷垪妯″紡鍙蛋 server**锛氶槦鍒楁墽琛屾椂锛屼换鍔℃彁浜?杞/鍙栫粨鏋滈€氳繃 `tela serve`銆?2. **闃熷垪鎵ц涓姝?oneshot**锛氶槦鍒楄繍琛屾椂锛岀鐢ㄢ€滃紑濮嬬敓鎴?寮€濮嬭秴鍒嗏€濈瓑 oneshot 鎿嶄綔銆?3. **鏆傚仠/缁撴潫闃熷垪 = 鍋滄 server**锛氭殏鍋滈槦鍒楁垨缁撴潫闃熷垪鏃讹紝搴曞眰鍋滄 `tela serve` 杩涚▼锛堥噴鏀句細璇?鏄惧瓨鍗犵敤锛夈€?4. **鍙湁鏆傚仠闃熷垪鎴栫粨鏉熼槦鍒楀悗鎵嶅厑璁?oneshot**銆?5. **鏆傚仠鍚庡彲鍏抽棴杞欢锛屼笅娆＄户缁?*锛氭殏鍋滅姸鎬佹寔涔呭寲锛涢噸鍚悗鎭㈠涓?paused锛岀敤鎴风偣鍑烩€滅户缁槦鍒椻€濆悗鍐嶅惎鍔?server 骞剁户缁€?6. **鍏虫満/鏂數鍙仮澶?*锛氶槦鍒椾笌浠诲姟蹇収鎸佷箙鍖栵紱寮傚父涓柇浠诲姟鍥炲埌 pending锛堝畨鍏ㄦ仮澶嶏級锛屼笉涓㈤槦鍒椼€?7. **鏈潵缃戠粶娓叉煋棰勭暀**锛氭湰鐗堟湰涓嶅疄鐜扮綉缁滄覆鏌擄紝浣嗕唬鐮佺粨鏋勫繀椤绘澗鑰﹀悎銆?
   琛ュ厖瑙勫垯锛堝疄鐜伴粯璁ゅ€硷級锛?- 鈥滅粨鏉熼槦鍒椻€? 鍋滄湇 + 闃熷垪鐘舵€?idle锛堜换鍔′繚鐣欙紝涓嶆竻绌猴級銆?- 鈥滄殏鍋滈槦鍒椻€? 鍋滄湇 + 闃熷垪鐘舵€?paused锛堜换鍔′繚鐣欙級銆?- 闃熷垪杩愯涓嚜鍔?N 娆￠噸鍚?server 灞炰簬鍙楁帶鍥炴敹锛氶槦鍒椾粛瑙嗕负 running锛宱neshot 浠嶇鐢ㄣ€?

---

## 4. 鏉捐€﹀悎鏋舵瀯锛堝繀椤婚伒瀹堬級

### 4.1 鍒嗗眰

```text
UI (main/pages/run)
  -> QueueService / QueueManager (core/queue)
    -> engine.Backend (interface)
      <- oneshot backend        (鐜版湁鍗曟鎵ц锛岄潪闃熷垪)
      <- local-serve backend    (鏈増鏈槦鍒楁墽琛?
      <- remote backend         (鏈潵缃戠粶娓叉煋锛屼笉瀹炵幇)
```

渚濊禆鏂瑰悜锛歚UI -> core -> engine鎺ュ彛 <- 鍏蜂綋瀹炵幇`銆? 
绂佹锛歎I 鐩存帴鎷?serve HTTP 瀛楁锛涢槦鍒楄皟搴﹀櫒鐩存帴渚濊禆 tela serve JSON 瀛楁銆?

### 4.2 鐩綍瑙勫垝

```text
go project/
  internal/core/
    queue_model.go
    queue_store.go
    queue_naming.go
    queue_service.go        (鎴?internal/queue/manager.go)
  internal/engine/
    types.go
    backend.go
    oneshot/
      backend.go
    serve/
      backend.go
      lifecycle_local.go
      client_http.go
      adapter_tela_v0522.go
      schema.go
      assets_local.go
    fake/
      backend.go            (娴嬭瘯鐢?
```

### 4.3 鏍稿績鎺ュ彛锛堣崏妗堬級

```go
type Backend interface {
    Kind() string
    Capabilities(ctx context.Context) (Capabilities, error)
    Start(ctx context.Context, profile ServiceProfile) error
    Stop(ctx context.Context) error
    Submit(ctx context.Context, job JobSpec) (JobRef, error)
    Poll(ctx context.Context, ref JobRef) (JobStatus, error)
    Cancel(ctx context.Context, ref JobRef) error
    FetchResult(ctx context.Context, ref JobRef, dst OutputTarget) (Result, error)
    Health(ctx context.Context) error
}
```

serve 鍐呴儴鍒嗗眰锛堜负缃戠粶娓叉煋棰勭暀锛夛細

```go
type Lifecycle interface { EnsureStarted(...)(Endpoint,error); Stop(...); Endpoint() }
type API interface { Health(...); ListModels(...); CreateImage(...); CreateVideo(...); GetJob(...); CancelJob(...); FetchResult(...) }
type AssetResolver interface { Resolve(...); Cleanup(...) }
```

褰撳墠瀹炵幇锛?- `LocalServeLifecycle`锛氭湰鍦板惎鍔?鍋滄 `tela.exe serve`

- `HTTPAPI`锛氳皟鐢ㄦ湰鍦?鏈潵杩滅 HTTP锛堝彲澶嶇敤锛?- `LocalAssetResolver`锛氭牎楠屾湰鍦拌矾寰?
  鏈潵缃戠粶娓叉煋锛堜笉瀹炵幇锛夛細
- `RemoteEndpointLifecycle`锛氶厤缃繙绔?URL/APIKey
- `UploadingAssetResolver`锛氫笂浼犳湰鍦扮礌鏉愬苟杩斿洖杩滅寮曠敤

---

## 5. 鏁版嵁妯″瀷锛堣崏妗堬級

### 5.1 闃熷垪鏂囦欢

璺緞锛歟xe 鍚岀洰褰?`telah3-queue.json`锛堜究鎼猴紝闅忕▼搴忕洰褰曠Щ鍔級銆? 
鍐欏叆锛氬師瀛愬啓锛坄.tmp` -> flush/close -> rename锛夈€?

```json
{
  "version": 1,
  "queueState": "idle|running|paused|stopping",
  "pauseReason": "",
  "settings": { "recycleAfterN": 10, "autoResumeOnStartup": false },
  "server": { "listen": "127.0.0.1:8765", "pid": 0, "runCountSinceBoot": 0 },
  "tasks": []
}
```

### 5.2 浠诲姟蹇収 TaskRecord锛堣崏妗堬級

```json
{
  "id": "tsk_...",
  "createdAt": "...",
  "sourceTaskId": "",
  "status": "pending|submitting|queued|running|succeeded|failed|canceled|interrupted",
  "mode": "image|ref2v|fl2va|upscale",
  "prompt": "...",
  "params": {
    "size": "640x384",
    "orientation": "auto",
    "vram": "auto",
    "frames": 121,
    "seconds": "5",
    "byFrames": false,
    "seed": -1,
    "audio": true,
    "refLora": "",
    "flLora": "",
    "upscaleMode": ""
  },
  "inputs": {
    "images": [],
    "videos": [],
    "audios": [],
    "firstFrame": "",
    "lastFrame": "",
    "upscaleInput": ""
  },
  "output": {
    "dir": "...",
    "prefix": "tela-easyui-",
    "baseNum": 1,
    "version": 1,
    "fileName": "tela-easyui_0001.mp4",
    "path": "..."
  },
  "runtime": {
    "attemptCount": 0,
    "serverJobId": "",
    "startedAt": "",
    "finishedAt": "",
    "exitCode": null,
    "error": "",
    "logPath": ""
  }
}
```

璇存槑锛?- 淇濆瓨鍏ラ槦鏃跺弬鏁板揩鐓э紱鎵ц鏃跺啀鍋氭枃浠跺瓨鍦ㄦ€ф牎楠屻€?- `seed=-1` 鍘熸牱淇濈暀銆傝嫢 serve 杩斿洖瀹為檯 seed锛屽彲鍚庣画鍔?`actualSeed`銆?- 杈撳嚭璺緞鍦ㄤ换鍔″紑濮嬫墽琛屾椂纭畾骞惰惤鐩樸€?
---

## 6. 鍛藉悕涓庣増鏈鍒?

鍏煎鐜版湁瑙勫垯锛歚<prefix>_0001.ext`锛? 浣嶆暟瀛楋級銆?

- 鏂板熀鍑嗕换鍔★細`tela-easyui_0001.mp4` / `.png`
- 鍚屼竴鍩哄噯閲嶈窇锛堟柊鐗堟湰锛夛細`tela-easyui_0001_v002.mp4`锛坄v001` 瑙嗕负鍘熷鐗堬紝涓嶉噸鍛藉悕鏃ф枃浠讹級
- 瑙ｆ瀽闇€鍏煎锛歚_0001.ext`銆乣_0001_v002.ext`锛堝瀹炵幇閫夋嫨锛屼篃鍙吋瀹?`_0001-v002.ext`锛屼絾鐢熸垚瑙勫垯蹇呴』缁熶竴锛?- 鐗堟湰鍙峰垎閰嶏細鎵弿杈撳嚭鐩綍 + 闃熷垪涓凡鍒嗛厤璁板綍锛屽彇鍚?base 鏈€澶х増鏈?+ 1
- 涓存椂鏂囦欢涓嶄綔涓烘渶缁堟垚鏋滐紱鎴愬姛鍚庢墠钀芥寮忔枃浠?
  
  > 娉細鑱婂ぉ涓嚭鐜拌繃 `-v002` 绀轰緥锛涘疄鐜版椂缁熶竴涓轰竴绉嶆牸寮忥紙鎺ㄨ崘 `_v002`锛屼笌鐜版湁涓嬪垝绾块鏍间竴鑷达級锛屽苟鍐欐祴璇曞浐瀹氥€?

---

## 7. 鐘舵€佹満涓庢仮澶嶈鍒?

### 7.1 闃熷垪鐘舵€?

- `idle`锛氭湭杩愯锛宻erver 宸插仠姝紝鍏佽 oneshot
- `running`锛氳繍琛屼腑锛宻erver 杩愯/鍙敤锛岀姝?oneshot
- `paused`锛氬凡鏆傚仠锛宻erver 宸插仠姝紝鍏佽 oneshot锛屽彲缁х画
- `stopping`锛氳繃娓℃€侊紙鍋滄湇/娓呯悊涓級

### 7.2 浠诲姟鐘舵€?

- `pending` / `submitting` / `queued` / `running` / `succeeded` / `failed` / `canceled` / `interrupted`

### 7.3 鍏抽敭瑙勫垯

- 寮€濮?缁х画闃熷垪锛歚idle|paused -> running`锛屽惎鍔?server銆?- 鏆傚仠闃熷垪锛氬仠姝㈡淳鍙戞柊浠诲姟锛涘仠姝?server锛涘綋鍓嶆湭瀹屾垚浠诲姟鏍囪 `interrupted` 骞跺洖 `pending`锛堟垨鎸夌瓥鐣ラ噸璇曪級锛涢槦鍒?`paused`銆?- 缁撴潫闃熷垪锛氬仠姝?server锛涢槦鍒?`idle`锛涗换鍔′繚鐣欍€?- 姝ｅ父瀹屾垚锛氭棤 pending 鍚庡仠姝?server锛涢槦鍒?`idle`銆?- 寮傚父閫€鍑?鏂數鎭㈠锛氬惎鍔ㄦ椂鑻ュ彂鐜?`running/stopping` 鎴栦换鍔″浜?`running/submitting/queued`锛屽皢鍏舵爣璁?`interrupted` 骞跺洖 `pending`锛岄槦鍒楃疆 `paused`锛宍pauseReason=crash_recovery`锛?*涓嶈嚜鍔ㄥ惎鍔?server**锛堝畨鍏ㄩ粯璁わ級銆俇I 鎻愮ず鐢ㄦ埛鐐瑰嚮鈥滅户缁槦鍒椻€濄€?
  
  ### 7.4 姣?N 娆￠噸鍚紙绋冲畾鎬т繚闄╋級

- 璁剧疆锛歚recycleAfterN` 榛樿 `10`锛堣寖鍥?1-50锛?=涓嶈嚜鍔ㄩ噸鍚級

- 璁℃暟锛氬悓涓€ server 浼氳瘽瀹屾垚鐨勪换鍔℃暟

- 杈惧埌闃堝€硷細褰撳墠浠诲姟瀹屾垚鍚庯紝鑻ラ槦鍒椾粛 running 涓旀湁 pending锛屽垯 `Stop server -> Start server -> 缁х画`

- 鐩殑锛氱紦瑙ｉ暱浼氳瘽娼滃湪鐘舵€?鏄惧瓨绱Н闂

---

## 8. serve 鍙傛暟鏄犲皠锛圥hase 0 鎺㈡祴鍚庡畾绋匡級

> 涓嬭〃鏄璁＄銆?*瀛楁鍚?浼犲弬鏂瑰紡浠?Phase 0 鎺㈡祴缁撴灉涓哄噯**锛屾渶缁堝啓鍏?`internal/engine/serve/schema.go`銆?
> | GUI/鍐呴儴鍙傛暟 | oneshot (鐜版湁) | serve (鑽夋) | 澶囨敞 |
> |---|---|---|---|
> | prompt | `--prompt @file` | `prompt` | 蹇呭～ |
> | negative prompt | `--prompt-neg` | `negative_prompt` / `prompt_neg` | 寰呯‘璁?|
> | model/checkpoint | `--checkpoint ...` | `model` 鎴?`checkpoint` | 寰呯‘璁わ紱鍙兘涔熷彈鍚姩鍙傛暟褰卞搷 |
> | size | `--size 640x384` | `size` | 鐢?GUI 棰勫厛瑙ｆ瀽 orientation |
> | frames | `--frames 121` | `frames` | 涓?seconds 浜岄€変竴寰呯‘璁?|
> | seconds | UI 鍊?| `seconds` | 寰呯‘璁?|
> | seed | `--seed -1` | `seed` | 淇濈暀 -1 |
> | audio | `--audio generate/none` | `audio` / `no_audio` | 寰呯‘璁?|
> | lora | `--lora file:1.0` | `lora` / `loras[]` | 寰呯‘璁?|
> | sampler | `--sampler euler` | `sampler` | 寰呯‘璁?|
> | steps | `--steps 4` | `steps` | 寰呯‘璁?|
> | cfg | `--cfg 1.0` | `cfg` | 寰呯‘璁?|
> | shift | `--shift 6/3` | `shift` | 寰呯‘璁?|
> | knots | `--knots ...` | `knots` | 寰呯‘璁?|
> | vram | `--vram-budget` | `vram_budget` / 鍚姩鍙傛暟 | 寰呯‘璁?|
> | ref images | `--ref <img>` | `input_reference[]` / `images[]` / multipart | 寰呯‘璁?|
> | ref videos | `--ref <video>` | `videos[]` / multipart | 寰呯‘璁?|
> | ref audios | `--ref <audio>` | `audios[]` / multipart | 寰呯‘璁?|
> | first frame | `--first-frame` | `first_frame` / multipart | 寰呯‘璁?|
> | last frame | `--last-frame` | `last_frame` / multipart | 寰呯‘璁?|
> | output | `-o` | 鐢?GUI 涓嬭浇/钀界洏鍒颁换鍔¤緭鍑鸿矾寰?| GUI 鎺у埗鏈€缁堝懡鍚?|

### 8.1 璇锋眰/鍝嶅簲璁捐锛堥€傞厤鍣ㄧ洰鏍囷級

- `CreateImage(JobSpec)` -> `POST /v1/images/generations`锛圝SON 浼樺厛锛涘繀瑕佹椂 multipart锛?- `CreateVideo(JobSpec)` -> `POST /v1/videos`锛坢ultipart 浼樺厛锛屽洜鍙兘甯︽枃浠讹級
- `GetJob` -> `GET /v1/videos/{id}` / 瀵瑰簲 image 鏌ヨ绔偣锛堝緟纭锛?- `CancelJob` -> `DELETE /v1/videos/{id}`锛堣嫢鏀寔锛涗笉鏀寔鍒欏仠鏈嶅彇娑堬級
- `FetchResult` -> 瑙ｆ瀽 b64/url/file锛孏UI 鍘熷瓙钀界洏鍒?`output.path`

### 8.2 鑳藉姏鏍￠獙

Phase 0 鍚庡缓绔?`Capabilities/UnsupportedParam`锛?- serve 涓嶆敮鎸佺殑鍙傛暟缁勫悎锛氬叆闃熷墠闃绘锛屾垨鎵ц鏃舵槑纭け璐ワ紙**涓嶅洖閫€ oneshot**锛屽洜涓洪槦鍒楄繍琛屼腑绂佺敤 oneshot锛夈€?- `upscale` 鑻?serve 涓嶆敮鎸侊細v1 闃熷垪榛樿涓嶆帴鍏?upscale锛堜粛璧?oneshot锛夛紱UI 缁欏嚭鏄庣‘鎻愮ず銆?
---

## 9. 鍒嗛樁娈靛疄鏂戒笌楠屾敹

## Phase 0 - serve API 鎺㈡祴瀹氱锛堜笉鏀逛笟鍔′唬鐮侊級

**鐩爣**锛氱‘璁?serve 鐪熷疄鎺ュ彛銆佸瓧娈点€佷笂浼犳柟寮忋€佺姸鎬佹祦杞€佸彇娑?缁撴灉鑾峰彇鏂瑰紡銆?

- [ ] 鍚姩鏈湴 serve锛?27.0.0.1锛屼粎鏈満锛夊苟璁板綍鍚姩鍙傛暟
- [ ] 鎺㈡祴 `GET /v1/models`
- [ ] 鎺㈡祴鏈€灏?image 鐢熸垚璇锋眰/鍝嶅簲
- [ ] 鎺㈡祴鏈€灏?video 鐢熸垚璇锋眰/鍝嶅簲锛坮ef2v/fl2va锛?- [ ] 鎺㈡祴鐘舵€佹煡璇€佺粨鏋滆幏鍙栥€佸彇娑堬紙鑻ユ湁锛?- [ ] 纭瀛楁鏀寔鐭╅樀锛堝惈棣栧熬甯?鍙傝€冨浘瑙嗛闊抽/lora/knots/shift/vram锛?- [ ] 杈撳嚭 schema 瀹氱娓呭崟锛堜緵 Phase 3 浣跨敤锛?
  **楠岃瘉/閫氳繃鏍囧噯**
- [ ] 鏈夊彲澶嶇幇鐨勮姹?鍝嶅簲鏍蜂緥锛坕mage + video 鍚勮嚦灏?1 涓級
- [ ] 鏄庣‘涓嶆敮鎸佸弬鏁版竻鍗?- [ ] 鏄庣‘鈥滄槸鍚︽敮鎸?upscale / 鍙栨秷 / 鏈湴璺緞寮曠敤鈥濈粨璁?
  
  ## Phase 1 - 队列领域模型 + 持久化（纯 core）

**目标**：完成任务快照、队列状态、原子持久化、崩溃恢复、版本命名。

已落地：

- [x] `internal/core/queue_model.go`：队列/任务数据结构、默认值、规范化、崩溃恢复（`RecoverQueueAfterCrash`）
- [x] `internal/core/queue_store.go`：`QueuePath/LoadQueue/SaveQueue/SaveQueueAtomic`（原子写 `.tmp -> rename`）
- [x] `internal/core/queue_naming.go`：输出命名解析/版本分配（`0001` + `_v002`），兼容 `NextOutputPath`
- [x] 单测：`internal/core/queue_store_test.go`

验收：

- [x] `go test ./internal/core -count=1` 通过
- [x] `go vet ./...`、`go test ./... -count=1` 通过
- [x] 崩溃恢复：`running/submitting/queued/interrupted -> pending`，队列置 `paused`（`crash_recovery`）
- [x] `0001` 重跑生成 `0001_v002`；已有 `v002` 时生成 `v003`；不覆盖已有文件
- [x] 原子写失败不损坏原 JSON（测试：强制 tmp 写入失败后原文件内容不变）

## Phase 2 - engine 接口 + oneshot 适配（行为不变）

**目标**：引入统一 `Backend` 接口并封装现有 oneshot。

已落地：

- [x] `internal/engine/types.go`：`Backend/Job/JobSpec/Result/Request/Capabilities` 最小接口（与 serve 解耦，不绑定 tela JSON schema）
- [x] `internal/engine/oneshot/backend.go`：封装现有 one-process-per-task 执行（stdout/stderr 管线、取消/taskkill、结果返回）
- [x] `internal/engine/oneshot/backend_test.go`：fake command 成功/取消测试（Windows）
- [x] `run.go` 最小接入：`startRender` 通过 oneshot backend 提交/等待；停止走 job cancel；原 UI 日志/进度/完成/GUI-test 逻辑保持不变

验收：

- [x] `go vet ./...`
- [x] `go test ./... -count=1`（含 `internal/engine/oneshot`）
- [ ] 手工：oneshot 生成（图/短视频）正常（本环境未做 GUI 交互 smoke，待你确认）

**通过标准**

- [x] 现有 oneshot 自动化构建/测试无回归（代码路径已切到 backend；GUI 手工 smoke 待确认）

## Phase 3 - local serve 后端（独立可跑通，最小能力）

**目标**：本地 serve 全链路跑通（启动/探活/提交/轮询/取结果/停止）。

已落地（最小可用，按 Phase 0 已确认 schema）：

- [x] `internal/engine/serve/schema.go`：最小 schema（health/models/image generations b64_json / video create+get+content+delete）
- [x] `internal/engine/serve/lifecycle_local.go`：本地 `tela.exe serve` 启动/等待 ready/停止（taskkill）
- [x] `internal/engine/serve/client_http.go`：最小 HTTP client（JSON + video content 下载）
- [x] `internal/engine/serve/backend_local.go`：`engine.Backend` 实现（image 同步 b64 落盘；video 提交/轮询/下载；不支持能力显式报错）
- [x] `internal/engine/serve/client_http_test.go`：httptest 覆盖 health/models/image/video/delete 流程
- [x] `internal/engine/serve/smoke_local_test.go`：真实本地 serve smoke（默认跳过；`TELA_SMOKE=1` 才运行）

能力边界（按 Phase 0 实测）：

- [x] 支持：`/health`、`/v1/models`、`/v1/images/generations`（`response_format=b64_json`）、`/v1/videos` 创建/轮询/下载/删除
- [x] 明确不支持（返回错误，不猜参数）：refs/first-last/audio/lora/seconds/额外视频参数、`/v1/images/edits`、serve upscale（RelayVSR/SeedVR2 不能作为 serve checkpoint，且无 upscale API）

验收：

- [x] `go vet ./...`
- [x] `go test ./... -count=1`
- [x] 冒烟（真实环境）：`TELA_SMOKE=1 go test ./internal/engine/serve -run SmokeLocalServeTwoImages -count=1 -timeout 40m` 通过（613s，启动/ready/2 个 image 任务/停止）

**通过标准（当前）**

- [x] 代码层可稳定启动/停止 serve、探活、提交最小任务、取结果（mock 覆盖）
- [x] 同一 server 会话连续完成 2 个 image 任务（真实 smoke 通过）

## Phase 4 - 队列调度器（fake backend 测试）

**目标**：状态机/恢复/回收策略正确，不依赖 GUI。

已落地：

- [x] `internal/queue/queue_service.go`：开始/暂停/继续/结束、单任务串行执行、取消当前任务、编辑/删除/排序、重跑 v002、recycle 后重建 backend
- [x] `internal/engine/fake/backend.go`：确定性 fake backend（串行约束、Close 计数、失败注入、server info）
- [x] `internal/queue/queue_service_test.go`：7 个调度测试（含崩溃恢复重启、暂停/结束停服、recycle 保 running、取消后回 pending 并排到队尾）
- [x] `internal/engine/serve/backend_local.go` / `lifecycle_local.go`：实现可选 `ServerInfoProvider`，持久化 listen/PID

验收：

- [x] `go vet ./...`
- [x] `go test ./... -count=1`
- [x] `go test -race ./internal/queue -count=1`

**通过标准**

- [x] 暂停/结束触发 `Close()`（local serve 即 Stop 进程）
- [x] `recycleAfterN` 到阈值后重建 backend（队列仍 running）
- [x] 中断任务回 `pending`（暂停/崩溃恢复测试）
- [x] 队列 running 时暴露“需要暂停 oneshot”状态（`Status.OneshotAllowed=false`）

## Phase 5 - GUI 接入与持久化恢复

**目标**：用户可在 GUI 中使用队列；满足暂停/关机恢复要求。

已落地：
- [x] `queue_page.go`：队列页（任务列表 + 加入队列/开始/暂停/结束/刷新/重跑 v002/删除/上移/下移）
- [x] 队列服务接线：`initQueueService` 使用 local serve backend factory + `BuildSpec` 任务快照转 `engine.JobSpec`
- [x] oneshot 联动禁用：`startRender` 检查 `queueSvc.Status().OneshotAllowed`，队列运行时禁止 oneshot
- [x] 关闭停服：`mw.Closing` 调用 `shutdownQueue()`（running → paused + 停 serve 进程）
- [x] 崩溃恢复：`queue.New` 启动时 `RecoverQueueAfterCrash`，中断任务回 pending，状态 paused
- [x] 第 5 个导航标签「任务队列」加入 `workflowModes`；`switchMode`/`applyModeControls`/`refreshRunHint` 适配

验证：
- [x] `go vet ./...`
- [x] `go test ./... -count=1`（全部通过）
- [ ] 手工 smoke：加入任务→运行；暂停后关闭重开仍 paused；继续完成；0001 重跑出 v002

**通过标准**
- [x] 无任务丢失（持久化 + 崩溃恢复测试覆盖）
- [x] 队列运行中无法 oneshot（`startRender` 门禁）
- [x] 暂停/结束后 server 停止，oneshot 可用

## Phase 5.5 - 队列智能路由（设计定稿 2026-12-19）

> 状态：**实现完成**（自动化 + race 通过；手工 smoke 待确认）。Phase 5 首版（按钮在队列页工具栏 + serve-only 路由）已被本节取代。

### 背景

Phase 5 首版队列只支持 serve 可跑的任务（图片/纯文本视频），「加入队列」按钮放在队列页工具栏。
用户评审后确认新规则：**队列支持全部四种功能，serve 跑不了的自动用 oneshot 兜底**，
队列内部仍串行执行（不抢显卡），用户免人工值守。

### 执行规则（用户确认版）

| # | 场景 | 行为 |
|---|---|---|
| 1 | 相邻任务同类型且 serve 支持 | 复用同一 serve 会话，免重载权重；连续完成 N 个任务后重启服务器一次（N 由下拉框选择，默认 10） |
| 2 | 相邻任务类型不一致（image↔video、ref2va↔fl2va checkpoint），但都支持 serve | 关闭旧 serve → 按新类型重启 serve 加载对应模型 |
| 3 | 遇到不支持 serve 的任务（超分/带参考素材/带首尾帧/带 LoRA） | 先关闭 serve 让出显存 → oneshot 串行执行 → 下一个 serve 任务再冷启动 serve |
| 4 | 队列结束/暂停/关机 | 停止 serve 释放显卡；运行中的 oneshot 子进程被终止，任务回 pending |

补充规则：
- serve **惰性启动**：纯 oneshot 队列全程不启动 serve 进程。
- 手动「开始生成」在队列 running 时仍然禁用（避免人与队列抢显卡）；队列内部 oneshot 是串行的，不违反。
- 「每 N 个任务重启服务器」按队列完成任务总数计数（不区分 oneshot/serve）；纯同类型队列下正好等于"10 个相同任务清除一次"。
- ref2v 模式但无参考素材：按 ref2va checkpoint 走 serve（当纯文生视频跑），不强制 oneshot。
- 回收下拉框选项：1 / 2 / 5 / 10 / 20 / 不重启，默认 10，持久化到队列文件（复用 `RecycleAfterN`）。

### 路由决策（纯函数，可单测）

| 任务类型 | 执行方式 | 原因 |
|---|---|---|
| 图片（无参考图） | serve（image 端点） | Phase 0 已确认 |
| 纯文本视频（无参考/无首尾帧/无 LoRA） | serve（video 端点，fl2va checkpoint） | 复用会话免重复加载 |
| ref2v 无参考素材 | serve（video 端点，ref2va checkpoint） | 按模式选 checkpoint |
| 带参考图/视频/音频 | oneshot | Phase 0：serve 无 refs |
| 带首帧/尾帧 | oneshot | Phase 0：serve 无 frames 输入 |
| 带加速 LoRA | oneshot（本阶段） | Phase 0 未确认 serve 支持 LoRA，见下方补测项 |
| 超分 | oneshot | Phase 0：serve 无 upscale |

### 实现拆解

1. [x] **新包 `internal/engine/router`**：路由 backend（实现 `engine.Backend`）
   - [x] 路由决策纯函数 `Route()` + 会话管理（会话键 = checkpoint + image/video）
   - [x] 同型复用 / 异型重启 / oneshot 前先关 serve / `Close()` 关当前会话
   - [x] `ServeInfo()` 委托给当前会话 backend（listen/PID 持久化）
2. [x] **`buildPlan` 支持固定输出路径**（run.go / upscale.go / core）
   - [x] `planInput.outPath` + `UpscaleRequest.OutPath`；入队预留 `0001` / `0001_v002`，执行不重新编号
3. [x] **GUI 调整**
   - [x] 右侧操作行：`[开始生成] [停止] [查看命令] [加入队列]`，四个功能页共用，队列页禁用
   - [x] 队列页工具栏移除「加入队列」，保留开始/暂停/结束/刷新
   - [x] 队列页加下拉框「服务器回收：每 N 个任务 / 不重启」，持久化到 `RecycleAfterN`
   - [x] 状态栏显示 serve PID
   - [x] `startRender` 队列页拦截（队列页无可生成任务）
4. [x] **测试**
   - [x] 路由决策纯函数单测（12 种模式 × 素材组合）
   - [x] 路由 backend fake 单测（6 个：同型复用/异型重启/不支持先关服/Close 关会话/纯 oneshot 不启动 serve/ServeInfo 委托）
   - [x] 全量 `go vet` / `go test ./...` / `go test -race ./...` 通过
   - [x] 重建 exe 验证启动（pid responding=True）
   - [x] 修复 race 时序：queue 测试等 `ServerRunning` 后再断言

### 待补测项：serve 是否支持加载 LoRA（本阶段完成后专项）

- 背景：用户了解 `tela serve` 可能支持加载 LoRA，Phase 0 未深测
- 测法：启动 serve 后探测 `/v1/videos`、`/v1/images/generations` 请求体是否接受 lora 字段（或 serve 启动参数是否支持 `--lora`）
- 若支持：路由决策"带 LoRA → oneshot"改回"带 LoRA → serve"，LoRA 参数进 serve 请求体
- 改动点：路由决策纯函数 + serve client 请求结构，改动量小

## Phase 6 - 鏀跺熬銆佽竟鐣屽鐞嗕笌鍙戝竷

**鐩爣**锛氳ˉ榻愰檺鍒躲€佹枃妗ｄ笌鍙戝竷鐗┿€?

- [ ] 涓嶆敮鎸佸弬鏁?涓嶆敮鎸佹ā寮忥紙濡?upscale锛夋彁绀轰笌闄愬埗
- [ ] 閰嶇疆椤逛笌榛樿鍊硷紙recycleAfterN/绔彛/鑷姩缁х画寮€鍏筹級
- [ ] 鏃ュ織涓庨敊璇俊鎭畬鍠?- [ ] 鏇存柊 `DEVELOPMENT_LOG.md` / `ARCHITECTURE.md` / README锛堢敤鎴峰彲瑙佸彉鍖栵級
- [ ] 鐗堟湰鍙枫€佹瀯寤恒€佹墦鍖?
  **楠岃瘉**
- [ ] `go vet ./... && go test ./... -count=1`
- [ ] 鏋勫缓 + 鎵撳寘 smoke

**閫氳繃鏍囧噯**

- [ ] 鏂囨。涓庤涓轰竴鑷?- [ ] 鍙彂甯冨寘鍙敤

---

## 10. 椋庨櫓涓庡緟纭椤?

- [ ] **serve API 瀛楁/涓婁紶鏂瑰紡鏈畾绋?*锛氬繀椤诲厛鍋?Phase 0锛堟渶楂樹紭鍏堢骇锛夈€?- [ ] serve 鏄惁鏀寔鍏ㄩ儴 GUI 鍙傛暟锛坮ef/first-last/last-frame/audio/lora/knots/shift/vram-budget锛夊緟纭銆?- [ ] serve 鏄惁鏀寔 upscale 寰呯‘璁わ紱鑻ヤ笉鏀寔锛寁1 闃熷垪涓嶅惈 upscale銆?- [ ] serve 鍙栨秷鎺ュ彛鏄惁鍙潬寰呯‘璁わ紱涓嶅彲闈犲垯浠モ€滃仠鏈嶅彇娑堚€濅綔涓轰繚搴曪紙绗﹀悎鏆傚仠/缁撴潫璇箟锛夈€?- [ ] 鏈湴鏂囦欢璺緞鏄惁鍏佽鐩存帴浼犵粰 serve 寰呯‘璁わ紱涓嶅厑璁稿垯鐢?multipart 涓婁紶锛堢敱 `AssetResolver` 閫傞厤锛夈€?- [ ] 闀夸細璇濆搧璐ㄤ笅闄嶉棶棰橈細褰撳墠 one-shot 涓嶄細绱Н锛泂erve 澶嶇敤鍚庣敤 `recycleAfterN` 淇濋櫓銆?- [ ] 鏂數鎭㈠鍙兘鎭㈠鍒扳€滀换鍔＄骇缁х画鈥濓紝涓嶈兘鎭㈠鍒版ā鍨嬫帹鐞嗕腑闂村抚銆?

---

## 11. 寮€鍙戠害瀹?

- 涓嶄慨鏀?`D:\Comfy-Desktop\ComfyUI-Shared`銆?- 渚挎惡/缁胯壊鐗堜紭鍏堬細闃熷垪鏂囦欢銆佹棩蹇椼€佽緭鍑洪粯璁ゆ斁鍦ㄧ▼搴忕洰褰曪紙鎴栫幇鏈?WorkDir/OutputDir 瑙勫垯鍐咃級銆?- 涓嶅湪闃熷垪杩愯涓Е鍙?oneshot銆?- 姣忛樁娈电粨鏉熻褰曪細鏀瑰姩鏂囦欢銆佹祴璇曞懡浠ゃ€佺粨鏋溿€侀仐鐣欓棶棰橈紙鏇存柊鏈枃妗ｇ姸鎬侊級銆?

---

## 12. 鎵ц璁板綍锛堟粴鍔ㄦ洿鏂帮級

| 鏃ユ湡        | 闃舵 | 缁撴灉                | 澶囨敞                 |
| ---------- | --- | ------------------ | ------------------- |
| 2026-12-17 | 璁″垝 | 宸插畬鎴愭柟妗堣璁′笌鏂囨。钀界洏 | 寰呬粠 Phase 0 寮€濮嬪疄鏂? |

| 2026-12-18 | Phase 4（完成-自动化） | 队列调度器 fake 测试通过 | 新增 `internal/queue/queue_service.go` + `internal/engine/fake/backend.go` + 7 个测试；暂停/结束停服、recycle 重建 backend、中断回 pending、oneshot 门禁均验证；`go vet ./...`、`go test ./... -count=1`、`go test -race ./internal/queue` 通过。 |
| 2026-12-19 | Phase 5（完成-自动化） | 队列 GUI 接入完成 | 新增 `queue_page.go`（队列页 UI + 服务接线 + spec 构建）；`main.go` 加第 5 导航标签/队列服务字段/关闭停服；`run.go` startRender 加 oneshot 门禁；`go vet`/`go test ./...` 全部通过。手工 smoke 待用户确认。 |
| 2026-12-19 | Phase 5.5（设计定稿） | 队列智能路由方案确认 | 用户评审确认：队列支持全部四种功能，serve 跑不了的自动 oneshot 兜底（超分/参考素材/首尾帧/LoRA）；同型复用 serve 会话、异型重启、不支持先关服、队列结束停服；「加入队列」移到右侧操作行；回收阈值下拉框（默认 10）；LoRA serve 支持性留专项补测。 |
| 2026-12-19 | Phase 5.5（完成-自动化） | 队列智能路由实现完成 | 新增 `internal/engine/router`（路由决策+会话管理，18 个测试）；`buildPlan`/`BuildUpscalePlan` 支持固定输出路径；GUI 按钮移位+回收下拉框+队列页拦截；`go vet`/`go test`/`go test -race` 全通过。GUITEST 因桌面显存被占满（11.2/12GB）tela 拒绝启动，属环境问题非代码 bug。 |

| 2026-12-20 | Phase 5.5 音频改造+烟测（部分） | 4模式音频 + 实测记录 | 音频模式改为 none/generate/voiceRef/track（config/queue/engine/router/run/main）；track 路由 oneshot；新增 7 个 buildPlan 音频测试 + 3 个路由测试；`go vet`/`go test ./... -count=1`(56 pass)/`go test -race ./... -count=1` 通过。真实 tela 0.5.25 烟测：T2V none 成功（_agent_test_t2v_none.mp4 87163B），T2V track(--audio wav) 成功（_agent_test_t2v_track.mp4 90114B）。serve smoke：render风格参数启动报 unknown option 'size'；最小 serve 可加载模型但 /docs 未就绪前已停机（显存/时间风险）。GUI 手工 smoke / GUITEST 真实渲染 / serve 真实 schema smoke 待用户空闲显卡后测。 |
| 2026-12-20 | Phase 5.5 真实 smoke 全覆盖 | 四功能页 + 队列/serve/oneshot 全链路串行通过 | 新增 `ui_workflow_test.go`（4 页模拟 + serve API 参数 + 队列音频重建）、`smoke_plan_test.go`（generate/voiceRef/首帧/超分）、`smoke_queue_test.go`（队列超分/队列图片）、serve 视频 smoke。修复：Router.ServerInfo 供队列持久化；generate/voiceRef/track 全部 oneshot；队列重建保留 audioMode；队列 finalizer 做超分 24 fps；oneshot 兜底日志。真实结果：serve 图片 510.56s、serve 视频 383.10s、generate 375.18s、voiceRef 356.40s、首帧 483.45s、超分 47.32s、队列超分 46.69s、队列图片 374.17s，全部输出非空。`go vet`/`go test ./...`/`go test -race ./...` 全通过。 |

---

## 13. 2026-12-20 收尾状态（队列/路由）

### 13.1 本轮状态更新

- [x] Phase 0：serve `/health`、`/v1/models`、`/v1/images/generations`、`/v1/videos` 创建/轮询/内容/删除均真实通过。
- [x] Phase 5.5 路由：image/video 会话复用；refs/首尾帧/LoRA/audio generate/voiceRef/track/upscale 一律 oneshot。
- [x] 队列执行：serve 与 oneshot 两条真实路径均单任务跑通；超分队列任务在 `ResultFinalizer` 中完成 24 fps 归一化。
- [x] 队列文件：Router 实现 `ServerInfo()`，serve listen/PID 可持久化；队列结束后清空。

### 13.2 待人工/后续

- [ ] GUI 手工 smoke：拖放、音频下拉、加入队列、暂停/继续/重跑编号、预览/日志观感。
- [ ] 提示词向导自动生成说话人 + `<d>[Language] ...</d>`。
- [x] serve LoRA / refs / 首尾帧 / 音频支持已由真实 smoke 证明；Step 4 已按证据保守放宽路由，超分与未证明组合仍 oneshot。
- [ ] `||` + `--window-frames`、`--shots`、`--first-frame :prompt`、局部锁定 UI。

### 13.3 新增 opt-in smoke 命令（默认不会触发真实 GPU）

```powershell
$env:TELA_SMOKE_VIDEO='1';      go test ./internal/engine/serve -run TestSmokeLocalServeVideo -count=1 -v .
$env:TELA_SMOKE_AUDIO='1';      go test . -run TestSmokeUIPlanGenerateSpeech -count=1 -v .
$env:TELA_SMOKE_VOICEREF='1';   go test . -run TestSmokeUIPlanVoiceRef -count=1 -v .
$env:TELA_SMOKE_FIRSTFRAME='1'; go test . -run TestSmokeUIPlanFirstFrame -count=1 -v .
$env:TELA_SMOKE_UPSCALE='1';    go test . -run TestSmokeUIPlanUpscale -count=1 -v .
$env:TELA_SMOKE_QUEUE='1';      go test . -run TestSmokeQueueUpscale -count=1 -v .
$env:TELA_SMOKE_QUEUE_IMAGE='1';go test . -run TestSmokeQueueImage -count=1 -v .
```

### 13.4 2026-12-20 serve refs 能力复核（进行中）

- 当前 HEAD：`c3c215b`；未跟踪 `internal/engine/serve/probe_serve_api_test.go`。
- 旧结论“serve 不支持 refs/audio，一律 oneshot”来自早期 Phase 0 探测，现已被上游 0.5.25 文档和源码推翻（至少 API 层支持）：
  - `/v1/images/edits`：multipart 或 JSON refs、mask/inpaint；
  - `/v1/videos`：`input_reference`、`refs[]`/`images`/`videos`/`audios`、shots、preview、mask；
  - serve 启动参数含 `--lora`、`--allow-local-paths`。
- 决策保持不变：**真实 smoke 证明之前不改 `Router.Route()` / serve schema**；LoRA/refs/audio 仍保守走 oneshot。
- `TELA_PROBE_SERVE=1 go test ./internal/engine/serve -run TestProbeServeOpenAPI -count=1 -v` 已执行（343.15s）：serve 就绪，但 `/openapi.json`、`/docs`、`/api-docs` 全部 404；本机 0.5.25 没有 OpenAPI 文档，只能用真实任务 smoke 验证字段。
- 新增 opt-in `internal/engine/serve/smoke_serve_refs_test.go`：`TELA_SMOKE_SERVE_IREF/AREF/VREF` 分别提交参考图/参考语音/参考视频单任务，绕过 GUI 路由直接测 serve API。
- 复核完成（逐项串行、低压力 320x192 / 22 帧 / 4–8 步）：参考图 ✅ 378.97s（`_agent_serve_iref.png` 75,277 B，`/v1/images/edits` multipart `image` 可用）；参考语音 ✅ 368.77s（`_agent_serve_aref.mp4` 203,004 B，`audios` + `audio=generate`，日志 `audio_refs count=1 mode=generate`）；参考视频 ✅ 353.89s（`_agent_serve_vref.mp4` 31,776 B，multipart `videos` 可用）。
- 结论：**serve 支持 refs/LoRA 加载**；旧路由约束不成立。此处记录的是当时状态（生产代码暂未改）；后续字段接入与路由调整已在 13.5 / `DEVELOPMENT_LOG.md` 第 18 节完成。
- 2026-12-21 续测完成（低压力、单项串行）：首尾帧 ✅ 438.36s（`_agent_serve_firstlast.mp4` 102,187 B，multipart `first-frame`/`last-frame` + `options=["audio=none"]`，日志 `keyframes=miss`）；音轨配音 ✅ 399.86s（`_agent_serve_track.mp4` 82,639 B，multipart `audios` + `options=["audio=forced"]`，日志 `audio_refs count=1 mode=forced ref_t=36`，ffmpeg 确认音频流）。
- 错误尝试已归档：`audio=none` 顶层文本字段 → 400 `local file paths are not allowed over HTTP for 'audio'`；`options=["audio=<本地路径>"]` → 400 `must be one of forced generate none`。正确语义是音频模式放 `options`，音频文件走 `audios` 上传。
- 证据：`D:\tela\probe_results\serve_fl_audio_2026-12-21\README.txt`；完整记录见 `DEVELOPMENT_LOG.md` 第 17 节、`UI_FIX_PLAN.md` Step 3。
- 决策更新：三项 API 能力均已由真实 smoke 证明（refs/LoRA 加载、first/last frame、generate/voiceRef/track 音频）。**仅有超分仍确定无法走 serve；其余保守 oneshot 限制可在 Step 4 逐项放宽并配套单测。** 生产代码在本节仍未改。

### 13.5 2026-12-21 Step 4：路由/serve 改造已完成（自动化通过）

- `client_http.go`：新增 multipart 创建接口与 `MultipartFile`；重复字段按 slice 顺序上传，文本字段排序后写入。
- `backend_local.go`：视频/图片请求按 0.5.25 真实语义映射：`ref`/`video`/`audios`/`first-frame`/`last-frame` 走文件，`options` 只接受 `audio=none|generate|forced`；`voiceRef` 用 `audios`+`audio=generate`，`track` 用首个 `audios`+`audio=forced`。LoRA 通过 serve 启动参数一次性加载。
- `router.go` / `queue_page.go`：视频 refs、FL2VA 首尾帧、完整 LoRA schedule、音频模式按条件走 serve；LoRA 文件/权重/sampler/shift/knots/steps 进入 `SessionKey`，变化即重启会话。UI 队列工厂改用 `ServeForSession` 传递这些字段；`buildQueueSpec` 把已解析的 LoRA schedule 写入请求。
- 仍需 oneshot：超分；image+LoRA；图片模式带 video/audio 输入；非 FL2VA 首尾帧；LoRA schedule 不完整；`voiceRef`/`track` 缺少音频文件；音频文件配 `audio=none`（保留 oneshot 的 `--ref <audio>` 语义）。
- 校验：`gofmt`、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 全通过；opt-in GPU smoke 仍默认跳过。完整记录见 `DEVELOPMENT_LOG.md` 第 18 节。
- 尚未执行：人工 GUI smoke（拖放、音频下拉、队列暂停/继续/重跑编号、预览/日志观感）与按需重建 `Tela-EasyUI.exe`。
