# ihub-plugin-music

纯 Go 实现的 ihub Music 独立外部插件（`CGO_ENABLED=0`），对接 Music Assistant (MA) 2.x，完整保留原 Python 插件的面板、信息桌面墙卡（`music.player`）与「本机播放」能力。
A pure-Go standalone external ihub plugin (`CGO_ENABLED=0`) for Music Assistant (MA) 2.x, preserving the original panel, Information Wall card (`music.player`), and local playback experience.

## 构建与安装 / Build & Install

```sh
make build   # 生成 dist/music/（music 二进制 + manifest.json + panel/）
make vet     # CGO_ENABLED=0 go vet ./...
make test    # CGO_ENABLED=0 go test -race -count=1 ./...
make install # 构建并执行 $(IHUB_BIN) plugin install --force $(CURDIR)/dist/music
```

## 功能 / Features

- **Music Assistant 2.x RPC**：HTTP `POST {server_url}/api` JSON 信封、Bearer Token 鉴权、`auth/login` + `auth/token/create` 长期令牌升级及 REST `/auth/login` 兜底、300s `/info` 与 `auth/me` 缓存。
- **完整 HTTP 接口**：实现全部 16 个路径（21 组 method+path）的 `/api/music/*` 业务接口，以及 `/api/music/assets/{style.css,app.js}`、`/api/settings`、`/api/health`、`/health`、`/tile/cells`。
- **媒体与队列归一化**：`normalize_media_item`（15 键）、`normalize_player`（16 键）、队列项（17 键），键名与原 Python 基线完全一致。
- **图片代理与防 SSRF**：内存 `ImageRegistry`（sha256 前 16 hex ref、800 refs LRU、120 条 ≤512 KiB 字节缓存 TTL 30 分钟）。仅当上游 host:port 与 MA 服务一致时附带 `Bearer` Token，重定向跨域自动去 Authorization。
- **音频流代理**：`/api/music/stream` 解析 `music/tracks/preview` 后流式透传（`io.Copy`），支持 `Range` 请求头与 `Content-Range`/`Content-Length`/`Accept-Ranges` 响应头透传，跨域不泄露 MA Token。
- **墙卡 `music.player`**：内嵌原 `wall_card.html`（`//go:embed`，34,903 字节原样），返回完整 `embed.data`（11 键，含 23 个 `labels` 与精简歌单/播放器列表），ID 固定 `music.player` 保持墙面布局不变。

## 本机播放与双模切换 / Local Playback Modes

「本机播放」动态映射两种 provider：

1. **`provider: "sendspin"`（优先，原生无损流）**
   - 插件作为 Sendspin responder 连接 `{ma}/sendspin` WebSocket（`ws://` / `wss://`），使用 Noise KKpsk2（`25519_ChaChaPoly_SHA256`）握手与加密二进制控制帧。
   - 身份私钥持久化在 `<config>/data/music/sendspin_identity.json`（`{"sk": base64url}`，权限 `0600`），`client_id` 为公钥 base64url（43 字符）。
   - MA 自动分配 `pl...` 播放器 ID，插件匹配 `provider=="sendspin"` 且名称 `ihub (Mac)` 或 `state.json` 的 `sendspin_player_id` 项后映射为本机项（`kind:"local"`，`player_id` 保持 `pl...`），队列与进度归属 MA 服务器队列。
   - 收到 `stream/start` 按格式启动 `ffplay -nodisp -autoexit -loglevel error -f s16le -ar <sr> -ch_layout stereo -i pipe:0`，将 `mtype=4` 帧（跳过 9 字节头）经感知音量曲线 `(vol/100)^1.8` 缩放（16-bit LE 向零截断）后写入 ffplay stdin；支持 450 块有界队列满则丢最旧、`stream/clear` 重启清空缓冲、`stream/end` 停止进程、分片帧（`mtype==1`）重组、`client/time` 15s 周期同步与音量/静音双向同步。
2. **`provider: "local_ffplay"`（回退，`player_id: "local:mac"`）**
   - 当 Sendspin 本机音箱未注册/不可用/无 ffplay 时回退到插件内存队列播放器。
   - 通过 `music/tracks/preview` 获取流地址并启动 `ffplay`（播放中调音量/seek 用 `-ss` 重启进程），墙钟累计进度，支持自动连播、`repeat`（`off`/`all`/`one`）与 `shuffle`。

`state.json` 键名与旧版兼容：`active_player`、`sendspin_player_id`、`local_volume`、`local_muted`、`local_shuffle`、`local_repeat`。

## 播放保活 `busy` 规则与进程清理 / Idle Keepalive & Cleanup

宿主空闲回收时会请求 `GET /health`；只有 `busy: true` 才续期进程。本插件 `busy` 为以下条件的或：

1. **本地 `local:mac` ffplay 播放中**：内部状态为 `playing` 且子进程句柄仍存活（暂停、停止、崩溃退出均为 `false`）。
2. **本机 Sendspin 正在输出声音**：`stream/start` 后本地 ffplay 子进程存活，且**最近 2 秒内持续有 PCM 数据实际写入 ffplay stdin**（MA 暂停时停止推流，约 2 秒内自动转为不活跃；`stream/end`、主动停止或 ffplay 退出立即变为 `false`）。MA 远端音箱播放不计入本机 `busy`。
3. **浏览器流式播放**：`/api/music/stream` 有正在进行的音频流式拉取请求（由面板 `<audio>` 或浏览器消费）。若流未在拉取则不计入。

安全与生命周期：
- `kit.Run` 监听 `IHUB_LISTEN`（unix socket 0600 或 TCP 回环并输出 `{"addr":...}`），校验 `X-IHub-Token`，支持优雅停机与父进程退出看门狗。
- 收到 `SIGINT`/`SIGTERM` 或父进程消失时立即关闭 PCM stdin、SIGTERM（超时后 SIGKILL）所有 `ffplay` 子进程、发送 `client/goodbye` 并关闭 Sendspin WebSocket，不留孤儿进程。
- 修复了旧 Python 版登出后 `SendspinBridge` 单例 `_started` 不复位导致重新登录无法重连的问题：`shutdown()` 完全停止后台循环并复位状态，`ensure_started` 可随时重启。

## 配置与凭据 / Configuration & Credentials

目录遵循 `<cfg>`（`IHUB_CONFIG_DIR` 优先，默认 `~/.ihub`）：

- `<cfg>/.env`：`IHUB_MUSIC_URL`、`IHUB_MUSIC_TOKEN`（`0600` 原子写入，保留注释与其它键；空 token 删除该行；进程环境变量优先于 `.env`）。
- `<cfg>/settings.json`：`plugins.music` 支持 `server_url`、`default_player`（默认 `"local:mac"`）、`local_audio_enabled`（默认 `true`）、`search_limit`（5–50，默认 20）、`wall_playlist_limit`（4–30，默认 12）。
- `<cfg>/data/music/state.json` 与 `sendspin_identity.json`：与旧插件共用，无损沿用「本机播放」身份与偏好。
- 可选环境变量 `IHUB_MUSIC_FFPLAY_BIN`：指定自定义 `ffplay` 可执行文件路径（默认先查 `PATH`，再查 `/opt/homebrew/bin/ffplay` 等标准路径）。

## 目录结构 / Layout

- `main.go` / `kit/kit.go`：入口、监听、信号与父进程看门狗、Token 鉴权
- `config.go`：凭据 `.env`、插件配置、`state.json`、通用工具
- `ma.go`：MA HTTP JSON-RPC、认证登录、查询与播控、图片/音频流拉取
- `normalize.go` / `images.go`：媒体与播放器归一化、图片 URL 解析与 LRU 缓存
- `sendspin.go` / `pcm_sink.go`：Noise KKpsk2 responder、`/sendspin` 协议状态机、PCM 缩放与 ffplay 管道
- `local_player.go`：本机 `local_ffplay` 队列播放器
- `coordinator.go` / `server.go`：双模设备解析与播控协调、HTTP 路由、墙卡与面板资源嵌入
- `panel/` / `locales/` / `wall_card.html`：原样复制的 UI 与多语言资源

## License

MIT（沿用原 `music` 插件许可证，见 `LICENSE`）。
