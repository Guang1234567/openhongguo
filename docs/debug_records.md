
## 修复完成：`ohg: anonymous response was empty`

### 根因
ohg 旧的播放主路径是 V5 手机端 gzip **POST**（`/novel/player/multi_video_model/v1/`），请求上挂着 `x-medusa / x-gorgon / x-helios` 目录信封，且 Argus/Ladon 只是时间戳占位。上游收紧后，这类请求被**软拦截成 HTTP 200 + 0 字节空体**，于是报 `anonymous response was empty`。

> 说明：novel-sound 仓库的 Rust 核心是私仓预编译 `fqapi_core.dll`，本地没有 `.rs` 源码；对照的是同仓库族里可读的 Go 参考（`provider_hongguo_videotab.go`、`sign_playback.go`）与 Kotlin/Java 实现（`MobilePlayerV5.kt`、`Signer.kt`），并用真实抓包逐条实测了四条候选链路。

### 对照结论与改动
2026-11 起真正生效的取源链路是 **video_tab 无正文 GET**：
- 路径：`/reading/bookapi/video_tab/multi_video_model/v1/`，业务参数放 query；
- 签名只带**真实 551 Argus + Ladon**，**去掉** medusa/gorgon/helios；
- UA 与 query 版本对齐 73932（Redmi 25053RT47C / Android 16 Cronet）。

落地的产品改动：

| 文件 | 改动 |
|---|---|
| `sdk/media.go` | `ResolvePlayback` 改为先打 video_tab GET（新增 `fetchPlaybackTab`）；空体/路由不可用时再按原顺序回退 V5 gzip POST、legacy video_model POST |
| `internal/protocol/sign/playback.go` | 新增 `SignPlaybackGET`：真实 Argus/Ladon，删除 medusa/gorgon/helios 信封 |
| `internal/protocol/playback_v5.go` | 新增 `PlaybackTabPairs`（设备画像 + video_id 等业务参数）与 `PlaybackTabUserAgent` |
| `internal/protocol/parse.go` | 解析器先解一层 `data.video_model_data`，再兼容 `1004` 分组与扁平结构 |
| `internal/protocol/app.go` | 新增 `PathVideoTab` 路径常量与备用主机记录 |

测试侧同步更新了 contract 录制路径识别与 sdk fixture 断言（`contract/run.go`、`contract_test.go`、`sdk/catalog_test.go`）。临时诊断探针文件已删除。