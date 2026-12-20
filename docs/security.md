# 安全

这份文档写清楚什么东西在保护什么，以及哪些地方还是空的。没写完的部分不会用漂亮话盖过去。

## 隔离的核心：RLS

画像级表全部：

```sql
ALTER TABLE profile_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE profile_events FORCE ROW LEVEL SECURITY;
CREATE POLICY ... TO hili_app
  USING (profile_id = NULLIF(current_setting('app.current_profile_id', true), '')::uuid)
  WITH CHECK (profile_id = NULLIF(current_setting('app.current_profile_id', true), '')::uuid);
```

三个条件同时成立才算数：

1. **`set_config` 第三参数是 `true`。**
   普通 `SET` 会把值留在服务器连接上。连接池把这个连接交给下一个请求时，RLS 会拿上一个用户的画像 ID 过滤新请求。`true` 表示事务级，事务结束自动失效。

2. **`FORCE ROW LEVEL SECURITY` 已开。**
   表 owner 默认绕过策略。迁移由 `hili_admin` 执行，它也是表 owner。不开 FORCE，应用账号只要恰好是 owner 就等于没开 RLS。

3. **策略表达式用 `NULLIF(current_setting(..., true), '')::uuid`。**
   从未设置时返回 `NULL`，设置过又被 `RESET` 后返回空字符串。直接 `::uuid` 会在第二种情况报错，`NULLIF` 让两种状态都变成“不匹配任何行”。失败时收紧，不放开。

`hili_app` 没有 `BYPASSRLS`，也不拥有任何表。`hili_admin` 有 `BYPASSRLS`，只被迁移、`/setup`、`/admin` 和后台定时任务使用。常规请求拿不到这个池；用户解析失败记录也改走 App 池的账号级 RLS 事务。

### 例外

`profile_comments` 和 `danmaku` 的 `SELECT` 策略是 `true`：评论和弹幕是公开内容，未登录用户也要能看。写入、更新、删除仍按画像隔离。

粉丝分组归属存于 `fan_group_members`，同样开启 `ENABLE`/`FORCE ROW LEVEL SECURITY`，只能由当前画像读写；跨画像读取关注关系、计数和归属由受限制的 `SECURITY DEFINER` 函数完成，且函数强制只返回 `app_current_profile()` 下的数据。

推荐服务读取 `profile_events`、`profile_interest_weights`、关注和观看进度时始终在画像 RLS 事务内，正向亲和度在请求内按画像即时计算；不同账号或同一账号的不同画像不会共享推荐信号。相关推荐接口同样套账号黑名单和公开可见性检查。

公开统计（点赞数、评论数、收藏、投币、播放等）通过 `SECURITY DEFINER` 聚合函数和视图读取，不给 `profile_events` 开全表可读。

## 认证

### 密码

- argon2id，m=64MiB，t=3，p=2，16 字节盐，32 字节输出。
- PHC 格式入库，参数随哈希保存，后续调参不需要迁移旧密码；读取 PHC 时校验内存/时间/并行度/盐/输出长度范围，避免异常哈希造成内存或 CPU 放大。
- 校验用 `subtle.ConstantTimeCompare`。
- 用户名不存在时也跑一次同等参数的哈希，避免响应时间泄漏账号是否存在。
- 密码长度 8 到 128 字节。

### JWT

- HS256，`iss=hili`，必须有过期时间；令牌长度超过 4096 字符直接拒绝。
- 载荷只有账号 ID、UID、`token_version`、会话 ID、签发/过期时间。不放用户名、邮箱、权限。
- 每个请求回表加载账号，检查 `disabled_at` 与 `token_version`，并用 definer 函数校验 `account_sessions` 中该 `sid` 未撤销。改密会递增版本并撤销旧会话，旧令牌立即失效。
- 令牌存 localStorage。代价是 XSS 能读走；对策是 CSP、Markdown 过滤、用户 CSS 沙盒，登录态不放 Cookie；所有 JSON 写接口强制 `application/json` 以阻止跨站简单请求（CSRF 纵深防御）。
- 退出当前账号会尝试撤销服务端 `account_sessions` 行；改密撤销全部旧会话并签发新会话；管理员封禁同时递增 `token_version` 并撤销全部未撤销会话；忘记密码重置先便宜校验令牌和账号启用状态再做 argon2，消费令牌后校验账号更新行数，除撤销全部会话外还会清空两把 API Key（普通改密保留 API Key，需用户主动轮换）。
- 验证/重置令牌只存 SHA-256 哈希；重新签发同账号同用途令牌会作废之前未使用的旧令牌。改邮箱清空全部未用令牌，改密作废未用重置令牌，单个/批量封禁也清空未用令牌；重置令牌在预检查和消费事务都绑定账号当前邮箱（大小写不敏感）。忘记密码发信失败只记服务端日志、不返回差异状态，且清理该未发送令牌；未知邮箱仍返回相同成功响应。

### API 密钥

- 32 字节随机数，前缀 `hk1_`，base64url。
- 两把独立哈希，两把都必须通过；超过 512 字符的输入按无效密钥拒绝，避免异常大输入进入哈希。
- 失败返回同一个 `Unauthorized`，不说明哪一把错、UID 是否存在、账号是否被禁用。
- 明文只在生成响应里出现一次，数据库没有明文字段，也没有读取接口。
- 删除立即生效，没有宽限期。签发/替换密钥需要已验证邮箱的登录会话，按账号限制 10 次/分钟。
- 每次调用两次 argon2id，约 100ms。这是用 CPU 换“库泄露后密钥不可用”。账号 API 按账号限制 120 次/分钟，失败另按 IP 限制 20 次/分钟。如果后续压测不过，改成 HMAC-SHA256 并同步改文档与威胁模型。

### 限流

- 登录/注册：10 次/分钟/IP；邮箱验证/找回/重置：5 次/分钟/IP。
- 公开 API：3 次/分钟/IP，后台可调；源评论/源弹幕各 60 次/分钟/IP。后台账号写操作另有 60 次/分钟兜底，审计导出 10 次/分钟，审计清理 5 次/分钟。
- 账号 API：不走 IP 限流，按账号 UID 120 次/分钟；密钥失败请求按 IP 计数，1 分钟 20 次失败后直接返回 429，不再进入 argon2。
- 单进程内存滑动窗口，最多保留 10000 个 key，source 缓存严格上限 256，多实例需要 Redis。
- 失败请求同样计数，避免用失败重试绕过；默认不信任任何代理转发头，`server.trusted_proxies` / `HILI_TRUSTED_PROXIES` 显式配置后才采用 `X-Forwarded-For`/`X-Real-IP`，防止伪造 IP 绕过限流和污染审计/会话 IP。
- 登录后高成本/写接口按账号 UID 限流（后台管理接口同样按账号限流）：解析/备用源解析 10/分钟、API Key 签发 10/分钟、触发规则写 30/分钟、关注 30/分钟、表情创建 30/分钟、视频/文字发布 20/分钟、正文预览 30/分钟、评论/弹幕/私信 30/分钟、举报 20/分钟、互动 120/分钟、观看进度 120/分钟；所有登录组非 GET/HEAD/OPTIONS 写方法另有账号 UID 300 次/分钟总闸。
- 每个画像最多 50 条触发规则（创建时锁画像行防并发绕过）；事件评估的 CEL 程序设置成本上限 10000，避免无限规则或昂贵表达式拖慢互动。
- 部署者可在后台关闭源解析（`site_settings.parsing_enabled=false`）。关闭后解析、视频发布、备用源添加和播放失败后的直链刷新直接拒绝，已保存流仍可播放，作为内容合规的紧急开关。

## 建站引导

- `accounts` 为空且 `setup_completed=false` 才允许写入；已完成站点在计算密码哈希前快速返回 `409`。
- 事务级 advisory lock 加二次检查，避免并发建站。
- 成功后写 `site_name`、`setup_completed=true`、管理员账号、默认画像、审计，全部在一个事务里。
- 之后 `/api/setup` 返回 `409`。

## 输出与前端

### 已落地

- 普通用户文本按 React 文本节点渲染，默认转义。通知列表只返回仍公开且已发布视频的标题/封面/ID；视频转私有或删除后保留通知但隐藏其元数据。
- 稿件正文（文字稿/图文稿）由 goldmark 在服务端渲染，经 bluemonday 白名单过滤后输出：原始 HTML 丢弃，只放行安全标签、属性和 http/https 图片，外链加 `nofollow`。
- 空间自定义 CSS 在 iframe 中渲染，`sandbox` 不加 `allow-same-origin`，父页面 CSP 不渗透；背景只接受颜色或 http/https 图片（拒绝 `;`、`{}`、反斜杠），拒绝 `javascript:`、`data:` 和 CSS 注入。空间设置从数据库读出时重新清洗，旧非法值不会进入 API 或页面。空间外链资源在访客浏览器加载，响应与 iframe 带 `no-referrer`，但自定义 CSS 仍可引用外部图片/字体，这是自建空间的表现能力与隐私取舍。
- 安全响应头：`X-Content-Type-Options: nosniff`、`Referrer-Policy: strict-origin-when-cross-origin`、`X-Frame-Options: DENY`、`X-Permitted-Cross-Domain-Policies: none`，HTTPS/TLS 时加 `Strict-Transport-Security`，以及 CSP（默认同源，图片/媒体按白名单放行，禁止 object/base 和表单外跳）。`Vary` 使用合并去重，gzip/CORS/登录态维度不会互相覆盖；带 `Origin` 的请求始终声明 `Vary: Origin`，即使该来源不被允许。
- 带可选登录态的评论和表情接口，匿名响应缓存 10 秒并带 `Vary: Authorization, X-Profile-Id`，登录响应 `private, no-store`，避免代理缓存混用个性化字段。
- 令牌和密钥明文不写进 URL，不放日志；访问日志不记录查询串并清洗路径里的控制字符/换行，`X-Request-Id` 只接受安全字符否则生成 UUID；自定义 panic recovery 不 dump 请求头/查询串；`release` 模式禁止 `mail.mode=log`。错误响应不回传 SQL、堆栈或内部路径。
- 未配置 `server.base_url` 的调试部署会校验 `Request.Host` 形态，异常 Host 回退 `localhost`；Vite manifest 注入的静态资源路径拒绝 `//`、`..`、反斜杠、冒号、查询片段和控制字符；视频编辑草稿对旧封面 URL 再次过滤。
- 封面和头像外链只渲染为 `img`，失败时回退占位；服务端不抓取外链图片，避免引入图片代理 SSRF。源平台返回的封面/头像/音乐 URL 统一经 `SafeExternalURL` 只保留绝对 http(s) 并截断文本字段长度；`PublicVideo`、备用源、OG meta、视频草稿、公共头像输出和前端 Watch 都对外部链接再做白名单兜底。
- 媒体流 `/api/stream` 不让上游决定 `Content-Type`，只接受白名单音视频类型（防止同源 HTML/SVG）；B 站 curl 兜底禁用重定向，Cookie 走 stdin 不进入进程参数列表；CSV 导出转义前导空白后的公式字符。
- JSON 请求体限制 64KB、未知字段拒绝、只允许单个 JSON 值并拒绝字符串中的 NUL；删评论显式带当前 `profile_id`；评论点赞和举报评论/弹幕/稿件都校验目标稿件公开且已发布。公开/建议/收藏搜索关键词截断到 100 字符，来源 URL 限制 4096 字节。稿件标签在写入前转小写、去重、去掉开头 `#`，每个 1 到 24 字、最多 10 个，拒绝空白和控制字符；筛选只接受规范化后的单个标签。

### 仍需注意

- CSP 目前允许内联样式（`style-src 'unsafe-inline'`），JWT 仍在 localStorage；后续如需进一步收紧要配合改造前端样式和会话存储。

## 解析层

已落地的硬约束：

- 参数以 `--` 结束，URL 作为位置参数。防止 URL 被当成命令行选项。
- 不启用任何向外部进程传参的选项。`DownloaderArgs` 这类能把任意参数传给 ffmpeg 的开关，官方文档明确说不可信输入下不要用。
- 并发信号量 5，解析总超时 20 秒，socket 超时 15 秒。
- 解析失败不重试，避免放大请求。
- 代理只允许 `video_streams` 里登记过的目标，不接收任意 URL。
- 注入的请求头只来自 `video_streams.headers`，并且只放行 `User-Agent`、`Referer`、`Origin`、`Accept`、`Accept-Language`。Cookie 和 Authorization 一律丢弃；头值去控制字符并限制 1024 字符，清晰度标签/codec/range 也裁剪限长。
- 建连时先解析、校验、再拨号到已校验的 IP，避免第二次 DNS 解析换入内网地址。回环、私有、CGNAT、链路本地、文档/保留/benchmark、组播、NAT64/6to4、ORCHID/ORCHIDv2、文档 3fff::/20、废弃 site-local 与 IPv4-mapped 内网地址全部拒绝。yt-dlp 子进程通过本地 `guardProxy`（`--proxy` + 最小环境）强制所有 CONNECT/HTTP 请求走 `SafeDialContext`，阻断 DNS rebinding 与重定向绕过。
- 重定向最多 3 次，每一次都重新校验目标。
- 源站 403/410 计一次 `blocked_count`，返回 503；5 分钟内 2 次且距上次刷新超过 20 分钟时后台重解析直链，用 `last_refreshed` 租约避免并发重复刷新。
- HLS 子清单、分片和密钥地址都带 HMAC 签名，签名绑定稿件、清晰度、类型和目标 URL（字段长度前缀编码，避免分隔符歧义），篡改直接拒绝；payload 上限 4096 字节，清单读取上限 4MB，无法解析为允许 http(s) 且不超长的 URI 不保留在清单里。HLS 签名密钥由 JWT Secret 域分隔派生（`sha256("hili-hls-signing-v1:"+secret)`），不在两种协议间直接复用。
- B 站 Cookie 只放在对 B 站公开 API 的请求头里，不落库、不打日志；重定向到其他域名时不带 Cookie；B 站解析函数入口再次校验域名；curl 兜底和 Go 回落都按 8MB 上限读取响应，超限终止，避免超大响应先占满内存；源评论解析最多 200 条，源缓存同时限制 256 项和 16MB 字节预算。

## 审计

- `audit_logs` 与业务写入同事务。动作回滚，日志也回滚，不会出现“日志说改了，数据没改”。
- 记录账号 ID、画像 ID、动作、对象、IP、时间、细节。
- 用户只能看当前画像的日志，RLS 过滤。
- 默认永久保存；保留天数可在后台改，调度器每 6 小时清理一次，后台也可手动触发。
- 不记录密码、密钥明文、令牌。

## 已知缺口

- 邮箱验证和找回密码已接 SMTP 发信；令牌只存 SHA-256 哈希，验证 24 小时、重置 30 分钟有效且一次性使用，重发会作废旧令牌。重置密码先校验令牌/启用状态再哈希，递增令牌版本踢掉所有旧登录并清空 API Key。站点开启邮箱验证后，未验证账号不能发布、评论、互动、举报或管理分组。`mail.mode = "log"` 只用于本地开发。
- 管理员封禁/解封已接后台，会递增令牌版本并写审计。
- 每次登录在 `account_sessions` 建一条会话记录，JWT 带 `sid`，中间件每次请求用 definer 函数校验会话未撤销；设置页可查看 UA/IP/最近活动，撤销单个设备或退出其他设备。改密会撤销全部旧会话并签发新会话；密码重置还会清空两把 API Key。账号最多保留 50 个活跃会话（当前会话 + 最近 49 个），旧会话超过 30 天被清理。API Key 写接口要求邮箱已验证。
- 没有 CSRF 令牌，因为不用 Cookie；JSON 接口强制 `application/json` 且只接受单个 JSON 值作为 CSRF 纵深防御。以后如果改 Cookie 会话，必须补真 CSRF 令牌。
- CSP 已上线：默认同源，图片/媒体按源站白名单放行，禁止 object、base 和表单外跳；空间 iframe 单独收紧。
- 限流是单进程内存滑动窗口；多实例部署需换 Redis。
- 依赖漏洞扫描已进 CI：后端跑 `govulncheck`，前端跑生产依赖的 `npm audit --audit-level=high`。本地复跑均 0 漏洞。
- 忘记密码仍是同步发信，响应耗时可能随邮件服务器和账号是否存在出现差异；状态码与返回体已统一。
- API Key 签发/删除只要求已登录会话和已验证邮箱，不要求再次输入密码；密码重置会清空密钥，改密/退出会话不会自动撤销已存在的 API Key。
- HLS 签名算法升级后旧签名链接失效，需要重新加载清单签发；签名本身不带过期时间，但视频转为非公开或删除后 `StreamSource` 会拒绝，源链接变化后旧链接也可能失效。
- 没有 WAF、没有反爬。部署者按自己的暴露面处理。

## 自检清单

每次改到这些地方，重新过一遍：

- 新增画像级表：`ENABLE` + `FORCE` + 策略 + `GRANT`，四样齐全。
- 新增写接口：是否经过 `profileScope`，是否用 `requestTx`，是否写审计。
- 新增错误分支：是否泄漏账号是否存在、密钥哪一把错、SQL 细节。
- 新增外部 URL：是否限制协议、是否防 SSRF、是否经过代理白名单。
- 新增富文本：是否过滤、是否允许原始 HTML。
- 新增密钥或令牌：是否只显示一次、是否可撤销、是否进日志。
- 新增普通请求数据库访问：是否只用 App 池并处于正确的 RLS 事务，是否误用 Admin 池。
- 新增用户可提交字符串：是否有长度上限，是否过滤 NUL/控制字符。
- 新增外部响应缓存或列表解析：是否有条目数和字节预算。
