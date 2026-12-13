# 架构

## 一句话

一个 Go 进程提供 API、解析调度和静态前端；PostgreSQL 存账号、画像、稿件和互动；媒体文件始终留在源站，本站只保存解析出的播放地址。

## 进程结构

```
浏览器
  │  /api/*            ┌──────────────────────────────┐
  ├───────────────────▶│ Gin                          │
  │  /assets, /        │  RequestID → CORS → 限流     │
  │                    │  → JWT / 双密钥 → 画像事务   │
  │                    │  → handler                    │
  │                    └───────┬──────────────┬───────┘
  │                            │              │
  │                     hili_app 池      hili_admin 池
  │                     (无 BYPASS)      (BYPASSRLS)
  │                            │              │
  │                     ┌──────▼──────────────▼──────┐
  └────────────────────▶│ PostgreSQL 18              │
                        │ 业务表 + RLS + site_settings │
                        └────────────────────────────┘
```

`hili_admin` 只服务三件事：迁移、`/setup`、`/admin` 写入。常规请求只碰 `hili_app`。

## 请求生命周期

以 `PATCH /api/me/settings` 为例：

1. `requestID` 补一个请求 ID，安全头写回。
2. `cors` 判断来源是否在白名单。
3. `requireAuth` 解析 Bearer 令牌，加载账号，检查 `disabled_at` 与 `token_version`。
4. `profileScope` 读 `X-Profile-Id`，没有就用默认画像；用账号 ID 校验归属。
5. 开事务，执行：

   ```sql
   SELECT set_config('app.current_account_id', $1, true),
          set_config('app.current_profile_id', $2, true);
   ```

6. 把 `pgx.Tx` 放进 `context`，处理器只通过 `requestTx(c)` 取连接。
7. 处理器读 `accounts`、写 `audit_logs`，两者在同一事务里。
8. 响应状态小于 400 就提交，否则回滚。panic 由 defer 回滚。
9. 连接回到池里时，两个设置已经随事务结束消失。

第三参数必须是 `true`。普通的 `SET` 会把值留在服务器连接上；事务模式的连接池把这个连接交给下一个客户端时，RLS 会拿上一个用户的 ID 去过滤。

## 为什么账号和画像分开

账号是登录单位，画像是个性化单位。

- 一个账号可以有多个人用。孩子拿家长的账号看，数据会混进同一个画像，推荐越来越偏。
- 一个人也可以有多个画像。想离开信息茧房时新建一个，从零积累，不用换账号。

所以：

- `accounts` 存用户名、密码、UID、双密钥、全局设置、位置。无 RLS。
- `profiles` 存画像名、是否默认、软删除。按 `account_id` 做 RLS。
- 其余互动表只存 `profile_id`，按画像做 RLS。
- Gorse 的 `user_id` 直接用 `profile_id`。切画像等于切推荐模型。

## 数据模型

| 表 | 粒度 | RLS | 说明 |
| --- | --- | --- | --- |
| accounts | 账号 | 无 | uid 单独序列，从 1 开始 |
| profiles | 画像 | 按账号 | 默认画像唯一，软删除，上限 20 |
| profile_events | 画像 | 按画像 | like/favorite/coin/share/watch/not_interested/follow |
| interaction_groups | 画像 | 按画像 | 收藏、关注、粉丝分组 |
| profile_comments | 画像 | 读公开、写按画像 | 本平台评论 |
| danmaku | 画像 | 读公开、写按画像 | 本平台弹幕 |
| trigger_rules | 画像 | 按画像 | CEL 条件与动作 |
| audit_logs | 画像 | 按画像 | 与业务写入同事务 |
| videos | 平台 | 无 | 覆盖值在行上，源值在快照 |
| source_snapshots | 平台 | 无 | JSON 原样保留，统计缺失为 null |
| video_streams | 平台 | 无 | 指向本站代理，不指向源站 |
| video_stats_daily | 平台 | 无 | 稿件统计的按天汇总 |
| emojis | 平台 | 无 | 外链，公开/私有 |
| site_settings | 平台 | 无 | `hili_app` 只读 |

`videos` 同时保存覆盖字段和源字段：`title`/`cover_url`/`description`/`author_name` 是可覆盖的展示值，`source_*` 是解析时的原值。详情页两边都展示，避免用户改了封面就看不到源站原来是什么。

`source_stats` 用 JSONB，键缺失就是源站没给。Go 侧映射成 `*int64`，前端渲染灰色 `--`，不让一个缺字段拖垮整张卡。

## 鉴权

两条路：

- 浏览器：JWT。载荷只有账号 ID、UID、令牌版本、签发/过期时间。前端把多个账号的令牌存在 localStorage，切换账号只是换令牌和 `X-Profile-Id`。
- 程序调用：`X-Uid` + `X-Api-Key` + `X-Api-Key2`。两把都必须对。

密钥是 32 字节随机数，前缀 `hk1_`，argon2id 哈希后入库。生成响应是唯一一次明文出现。删除立即失效，没有宽限期。

代价：每次 API 调用要跑两次 argon2id，约 100ms。首期接受这个代价，换取“数据库泄露也拿不到可用密钥”。如果后续 P95 超标，可以改成 HMAC-SHA256（密钥本身是高熵随机串，不需要慢哈希），但那要改安全模型，先记录在这里。

## 建站引导

`/api/setup/status` 查两件事：`accounts` 是否为空、`setup_completed` 是否为 true。任一条不满足就不允许再建站。

`POST /api/setup` 用 `hili_admin` 连接，拿事务级 advisory lock，再查一次 `accounts`，防止两个请求同时建站。写入顺序：账号（`is_admin=true`）→ 默认画像 → `site_name` 与 `setup_completed` → 审计。任何一步失败整笔回滚。

站名只存 `site_settings.site_name`。前端从 `/api/site` 读，代码里没有默认站名参与展示。

## 前端

- React 19 + Vite，路由用 React Router。
- 会话状态在一个 Context 里：多账号数组、当前 UID、每个账号选中的画像。
- 令牌与选中画像存 localStorage；刷新时用 `/api/me` 校验一次，401 就丢掉这个账号。
- 样式是手写 CSS，令牌集中在 `tokens.css`，组件样式在 `base.css`，页面布局在 `app.css`。没有引入 UI 框架，避免默认外观和体积。
- 图标全部 Lucide SVG，不用 emoji。

## 解析层

已经落在 `internal/source`：

- `ParseDump` 把 yt-dlp 的 JSON 映射成平台字段，统计缺失保留 `nil`，序列化成显式 `null`。
- `selectStreams` 按 `vcodec`/`acodec` 分成视频轨、音频轨、合轨；DASH 视频配最佳音频，合轨走 direct。
- 只保留 `User-Agent`、`Referer`、`Origin`、`Accept`、`Accept-Language` 五个请求头，丢弃 Cookie 与 Authorization。
- `BuildMPD` 生成静态 MPD，`BaseURL` 指向本站代理路径，XML 转义 `&`。
- `ValidateSourceURL` 拒绝非 http/https、带凭据、回环、私有网段、链路本地和 `.local`/`.internal` 主机。
- `YTDLP.Resolve` 用 go-ytdlp 调 `-j`，信号量默认 5，总超时 20 秒，socket 超时 15 秒，失败不重试。

还没接上：

- 解析结果写入 `videos`、`source_snapshots`、`video_streams` 的流程。
- `/api/stream/...` 代理与头部注入。
- 403 或过期计数，5 分钟内至少 2 次且距上次刷新 20 分钟才刷新，避免把源站打成筛子。

播放器已经接到 Video.js 10 的 React preset：直链用 `<Video>`，DASH 用 `<DashVideo>`，两者共用 Neutral 皮肤。MPD 里的 Representation 带 `codecs`，dash.js 才能建 SourceBuffer。清晰度菜单由 preset 的 quality 功能提供。弹幕还没做；计划是播放器的兄弟组件 Canvas，不写成播放器插件，避免版本升级时被插件 API 绑死。

## 已知取舍

- 中文全文检索不依赖 zhparser。`tsvector` 用 `simple` 字典，中文靠 pg_trgm 的 `ILIKE` 兜底。装了 zhparser 后可以加一列，不动现有接口。
- 限流在单进程内存里。多实例部署要换成 Redis，接口形状已经按“按 key 计数”写好。
- 静态前端由 Go 直接服务。CDN 部署时把 `server.static_dir` 指到空目录，前面挂反向代理即可。
- 审计日志默认永久保存。保留天数已经在 `site_settings` 里，清理任务待做。
