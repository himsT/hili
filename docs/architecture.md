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
3. `requireAuth` 解析 Bearer 令牌，加载账号，检查 `disabled_at` 与 `token_version`，并调用 `auth_session_valid` 确认 `sid` 对应的登录设备没有被撤销。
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
- 内置推荐服务直接以 `profile_id` 作为推荐身份，所有信号在画像 RLS 事务中读取；Gorse 的 `user_id` 映射也按同一身份设计，但当前未接入外部 Gorse。

## 数据模型

| 表 | 粒度 | RLS | 说明 |
| --- | --- | --- | --- |
| accounts | 账号 | 无 | uid 单独序列，从 1 开始 |
| profiles | 画像 | 按账号 | 默认画像唯一，软删除，上限 20 |
| profile_events | 画像 | 按画像 | like/favorite/coin/share/watch/not_interested/follow |
| interaction_groups | 画像 | 按画像 | 收藏、关注、粉丝分组 |
| fan_group_members | 画像 | 按画像 | 空间主人给当前粉丝的分组归属 |
| profile_comments | 画像 | 读公开、写按画像 | 本平台评论 |
| danmaku | 画像 | 读公开、写按画像 | 本平台弹幕 |
| trigger_rules | 画像 | 按画像 | CEL 条件与动作 |
| audit_logs | 画像 | 按画像 | 与业务写入同事务 |
| videos | 平台 | 无 | 覆盖值、标签数组在行上，源值在快照 |
| source_snapshots | 平台 | 无 | JSON 原样保留，统计缺失为 null |
| video_streams | 平台 | 无 | 指向本站代理，不指向源站 |
| video_stats_daily | 平台 | 无 | 稿件统计的按天汇总 |
| emojis | 画像/平台 | 公开读、写按画像 | 外链，公开/私有 |
| reports | 账号/平台 | 写入本人、读取自己 | 稿件、评论、弹幕、空间举报 |
| video_sources | 平台 | 无 | 同一稿件的备用源 |
| conversations / direct_messages | 账号 | 按参与者 | 一对一私信，未读与通知 |
| account_sessions / account_tokens | 账号 | 无 | 登录设备、邮箱验证和重置令牌 |
| site_settings | 平台 | 无 | `hili_app` 只读 |

`videos` 同时保存覆盖字段和源字段：`title`/`cover_url`/`description`/`author_name` 是可覆盖的展示值，`source_*` 是解析时的原值。详情页两边都展示，避免用户改了封面就看不到源站原来是什么。

`source_stats` 用 JSONB，键缺失就是源站没给。Go 侧映射成 `*int64`，前端渲染灰色 `--`，不让一个缺字段拖垮整张卡。

## 鉴权

两条路：

- 浏览器：JWT。载荷只有账号 ID、UID、令牌版本、会话 ID、签发/过期时间。每个请求校验 `account_sessions` 未撤销；前端把多个账号的令牌存在 localStorage，切换账号只是换令牌和 `X-Profile-Id`。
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

## 推荐服务

当前推荐服务在数据库内按画像计算，默认不需要额外进程：

- 正向信号来自 `profile_events` 的收藏、点赞、投币、转发、评论和观看，14 天半衰期衰减，只看最近 180 天；评论和回复都会写一条 `comment` 事件。
- 正向亲和度分别汇总作者、源平台和内容类型，作者上限 30，平台上限 20 乘 0.35，内容类型上限 20 乘 0.25；关注作者固定 +10；站内互动热度按对数最多 +6；当前画像已观看同一稿件 -6。
- 负向权重继续存 `profile_interest_weights`（同稿件 -50、同作者 -10、同源平台 -2、同内容类型 -1），清除不感兴趣只删除这些负权重，不清除正向历史。
- 首页只有登录且开启个性化、且不是搜索请求时使用推荐分；匿名、空间、搜索和关闭个性化分别保留时间、空间、相关度和热门逻辑。
- 相关推荐 `GET /api/videos/:id/related` 在相似度（同作者 12、同平台 5、同类型 2.5）上叠加同一套画像亲和度和黑名单，且排除当前稿件。
- 所有查询在画像事务内执行，RLS 保证一个画像的互动、关注、观看历史和“不感兴趣”不会影响其他账号或同一账号的其他画像。

外部 Gorse 仍是后续可选方向；当前没有引入独立推荐库，避免单机部署多一个服务依赖。

## 解析层

已经落在 `internal/source`：

- `ParseDump` 把 yt-dlp 的 JSON 映射成平台字段，统计缺失保留 `nil`，序列化成显式 `null`。
- `selectStreams` 按 `vcodec`/`acodec` 分成视频轨、音频轨、合轨；DASH 视频配最佳音频，合轨走 direct。
- 只保留 `User-Agent`、`Referer`、`Origin`、`Accept`、`Accept-Language` 五个请求头，丢弃 Cookie 与 Authorization。
- `BuildMPD` 生成静态 MPD，`BaseURL` 指向本站代理路径，XML 转义 `&`。
- `ValidateSourceURL` 拒绝非 http/https、带凭据、回环、私有网段、链路本地和 `.local`/`.internal` 主机。
- `YTDLP.Resolve` 用 go-ytdlp 调 `-j`，信号量默认 5，总超时 20 秒，socket 超时 15 秒，失败不重试。

已经接上：

- 解析结果写入 `videos`、`source_snapshots`、`video_streams`；解析预览在内存缓存 10 分钟并绑定账号，发布时在一个事务里写入。
- `/api/stream/...` 代理支持 Range，只注入白名单请求头；流失败返回 502/503，403/410 计入受阻统计。
- 5 分钟内 2 次 403/410 且距上次刷新超过 20 分钟时，用原 `source_url` 重新解析并在事务里替换流地址；`last_refreshed` 原子推进作为刷新租约。
- HLS 清单改写为同源 HMAC 签名子地址；同一稿件可以合并多个平台的备用源。
- YouTube 等无 init/index Range 的流生成单段 SegmentList；B 站 DASH 生成 SegmentBase init/index。
- B 站公开评论和弹幕 XML 读取后缓存 10 分钟，显示在播放页评论区和弹幕层。
- 部署级 B 站 Cookie 只用于 B 站 API 请求；可选 GeoIP 数据库在登录时补 IP 属地。

播放器使用 Video.js 10 的 React preset：直链用 `<Video>`，DASH 用 `<DashVideo>`，HLS 用 hls.js（Safari 走原生 HLS），HLS 动态加载单独 chunk。弹幕层是播放器根节点的兄弟 Canvas，监听 video 时间轴绘制；全屏时拦截 Video.js 内层容器全屏，改为让 `.hili-player` 整体进入全屏，Canvas 和控件一起铺满。清晰度菜单由 preset 的 quality 功能提供，直链/HLS 在侧栏切换。

## 已知取舍

- 搜索排序仍以 `ILIKE` 分层为主（标题完全、前缀、包含、作者、简介），同时用 `videos.search_vec @@ plainto_tsquery('simple', 规范化查询)` 做 token 召回，并用 `ts_rank_cd` 作为同层排序；`videos.search_vec`、标题/简介/作者 trigram 索引都已使用。中文没有分词词典时仍依赖字面包含和 trigram，装了 zhparser 后可继续换实现不动接口。
- 限流在单进程内存里。多实例部署要换成 Redis，接口形状已经按“按 key 计数”写好。
- HTTP 写超时全局 90 秒，只有流和清单请求在请求内清除写期限，避免慢客户端长期占用连接，同时不影响长视频代理。
- 静态前端由 Go 直接服务。CDN 部署时把 `server.static_dir` 指到空目录，前面挂反向代理即可。
- 审计日志默认永久保存；保留天数在 `site_settings` 里，调度器每 6 小时清理一次，后台也能手动触发。
- 解析预览缓存和流刷新去重都是单进程内存状态；多实例部署时解析预览需要外部存储，流刷新仍由数据库租约兜底。
