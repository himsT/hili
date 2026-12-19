# 审计记录

记录每一轮真正查过的东西，不写口号。状态分为“已修”“待办”“接受的风险”。

## 这一轮修掉

- **登录用户点首页卡片被弹回首页。** `App.tsx` 把 `/v/` 加入 `isPublic` 后，又用同一个集合判断“已登录访问登录页要回首页”，导致详情页被误判。拆成 `isAuthPage` 和 `isWatch`。
- **请求事务套事务。** 路由中间件已经开了画像事务，服务层又 `Begin` 一次。改成 `BeginScoped` 检测到已有事务就加入，`Commit`/`Rollback` 置空，由中间件收尾。预览库 PGlite 下会直接死锁，生产环境也会多占一条连接。
- **JSONB 参数编码。** 部分驱动/协议下 `[]byte` 写 JSONB 会变成 bytea。统一改成先 `json.Marshal` 再传字符串。
- **后台读取套画像事务。** `/api/admin` 读接口不再走 `profileScope`，写配置时单独解析画像做审计，避免多开连接。
- **B 站 412。** 视频页对机房 IP 返回 412，改用公开 API；B 站 API 对 Go TLS 指纹也返回 412，增加 curl 兜底。B 站 DASH 的 `segment_base` 初始化/索引范围写进 MPD。
- **HLS 被当直链。** YouTube 的 `hls_playlist` 地址会被过滤，只选可代理的直链格式。
- **音频 Content-Type。** 源站把音频 m4s 标成 `video/mp4`，代理层按 `kind=audio` 强制返回 `audio/mp4`。
- **评论 `is_mine`。** 公开评论列表增加可选认证 + 可选画像事务，登录用户能看到自己的评论并出现删除按钮。
- **CSP。** 页面响应加 `default-src 'self'`，脚本、连接、frame 只允许同源；图片/媒体放行外链，style 允许内联，worker 允许 blob；`object-src 'none'`、`base-uri 'self'`、`form-action 'self'`。空间 iframe 单独用 `frame-ancestors 'self'` 和 `X-Frame-Options: SAMEORIGIN`。
- **邮箱格式。** 注册与建站都走 `mail.ParseAddress`，拒绝显示名形式和空值。
- **重复投稿竞态。** 并发插入命中唯一索引时返回已有稿件 ID，不再是 500。
- **解析输出上限。** yt-dlp stdout 超过 8MB 直接拒绝。
- **关注列表 definer 函数取错账号。** `user_following_public` 原来按 `p.account_id = p_uid` 比较，把 UID 当账号主键用，返回了关注者自己。改成按 `f.target_uid` 关联 `accounts.uid`。预览站实测 fan 关注 preview 后，列表返回 preview 且 `is_following=true`。
- **关注/粉丝页签的旧构建。** 上一轮 CI 产物没有换进预览，`/u/1` 只有投稿列表。换产物后实测三个页签都在，数字与接口一致。
- **Markdown 的 XSS 面。** 文字稿正文先由 goldmark 转 HTML，再走 bluemonday UGC 白名单；`script`、内联事件、`javascript:` 与外链图片的 `data:` 协议都被去掉。测试覆盖原始 HTML、危险链接、表格和图片。
- **文字稿详情没有播放器却仍跑续播。** 进度上报和弹幕条只在 `content_type='video'` 时启用；文字稿走文章版式。
- **空间自定义 CSS 的隔离。** 自定义版放在 `/u/:uid/frame` 独立文档，iframe 加 `sandbox` 但不加 `allow-same-origin`；响应 CSP 为 `default-src 'none'`，不放行脚本和表单。写入时拒绝 `</style`、`@import`、`javascript:`，读时再校验一次，避免旧数据带进来。
- **空间自定义版的内容转义。** 用户名、简介、标题、封面地址交给 `html/template` 转义；测试覆盖 `<script>`、`onerror` 和 `javascript:` 封面。
- **续看列表混入非视频稿件。** `/api/me/continue` 与进度写入只对 `content_type='video'` 生效；文字稿不会产生观看记录。
- **文字稿详情白屏。** `streams` 是 nil 切片时 JSON 输出 `null`，前端 `data.streams.find` 直接抛错。后端初始化为空数组，前端也用 `?? []` 兜底。
- **评论接口在预览库下挂起。** `BlacklistFor` 在已开启请求事务后又从连接池取一条连接，PGlite 下直接等死。改成走 `a.q(ctx)`，复用请求事务；生产环境同样会多占连接。
- **黑名单过滤。** 首页与搜索按账号名和标题/简介关键词过滤；评论按账号名和正文关键词过滤，分页总数同步。关键词用 `position()` 做字面匹配，填 `%` 不会把全站清空。
- **首页请求没带令牌。** 黑名单和“不感兴趣”都按账号/画像生效，但 Home 拉列表时没带 `Authorization`，过滤永远走匿名分支。改为登录后带令牌和画像。
- **不感兴趣按画像降权。** 信号写入 `profile_events`，同时更新 `profile_interest_weights`：同稿件 -50、同作者 -10、同源平台 -2、同内容类型 -1。首页只读当前画像的权重，不删除也不隐藏；测试覆盖两个画像，A 点了之后只有 A 的顺序变化，B 不受影响。设置页可查看条数并清除，清除会同时删掉权重。
- **排行参数类型。** 热度权重是小数，SQL 里 `likes*$1` 会让 Postgres 把参数推断成 bigint，传 `0.1` 直接报错。权重和半衰期参数都显式 `::float8`。
- **排行按单次快照排序。** 一条查询取 300 条候选，再在内存里按两套热度排序，避免两次全表扫描；结果缓存 60 秒。
- **评论点赞计数在 RLS 下会归零。** `comment_likes` 按画像隔离，直接 count 只能看到自己。计数和 `liked` 都走 `SECURITY DEFINER` 函数，翻页总数也用同一层过滤。
- **评论分页和回复的关系。** 只分页顶层评论，每页补拉这些评论的回复；`total` 统计过滤后的全部评论（含回复），“加载更多”按已加载条数判断，不会因为回复多而无限加载。
- **删除顶层评论留下孤儿回复。** 软删除顶层时一并软删除回复，列表和计数都同步。

- **分组计数和删除。** 分组列表的计数子查询在当前画像事务里跑，不会算进别人的收藏或关注；删除分组走 `ON DELETE SET NULL`，内容回到未分组，不连带删收藏。
- **后台受阻统计。** `video_streams.blocked_count` 现在有出口，后台按稿件汇总次数和流数量。
- **来源域名黑名单。** 归一化时去掉协议和路径，只留主机名；首页和搜索按 `source_url` 的主机名过滤，空间和匿名请求不受影响。

- **审计日志保留。** 服务进程每 6 小时按 `audit_log_retention_days` 删除过期日志，后台也有手动入口；设置为 null 或 0 时不动。清理使用 admin 连接，不受 RLS 限制。

- **位置只到城市，且由用户填写。** `accounts.location_city` 手动保存，空间展示；没有 IP 库，评论区属地也没接，避免假装能自动定位。

- **弹幕密度和屏蔽词只在前端过滤。** 拉取接口仍返回全部弹幕，客户端按账号设置筛掉；换设备或清缓存后重新读取账号设置，不影响别人。

- **空间背景图和文字对比。** 背景是图片时加半透明白色渐变遮罩，文字保持深色，避免用户选深图后看不清；纯色背景不加强制遮罩。

- **全屏弹幕。** 播放器加了容器全屏按钮，Canvas 和视频一起进入 `.hili-player`。（后续已用真实视频复测并修复 Video.js 内层全屏，见“全屏弹幕修复”。）

- **空间拉黑复用账号黑名单。** 拉黑按钮把账号名追加到 `blacklist_users`，不新建关系表；首页、搜索和评论立即过滤，空间页本身仍可访问，方便撤销。（举报入口后续已补，见迁移 0020 和后台举报处理。）

- **举报只记录和处理，不自动下架。** 稿件、评论、用户都能举报；同一账号对同一目标只能有一条待处理记录。后台标记已处理或忽略，不会自动删除内容，避免误伤。

- **全站空间模板。** admin 的 `default_profile_template.custom_css` 在用户没有自定义 CSS 时生效；frame 接口和用户 CSS 走同一条 sanitize 与沙盒，不会因为来源不同放宽。
- **空间模板读取又套了一层连接。** `UserSpace` 在画像事务里调用 `SiteSetting`，而设置缓存固定用连接池取新连接，PGlite 下直接卡死，生产也会多占连接。缓存读取改成优先复用 `database.Tx(ctx)`。

- **快捷键帮助。** `?` 在非输入状态下打开列表，输入框聚焦时不拦截；播放器快捷键仍由 Video.js 处理，帮助只负责说明。

- **播放器预取。** 视频卡片第一次悬停或键盘聚焦时动态导入播放器 chunk，只预取一次；文字/图文卡片不预取。

- **统计汇总。** `video_stats_daily` 只写已完成日期，今天仍走实时函数；启动和每 6 小时各跑一次。没有汇总行时回退到实时序列，避免首次部署显示空图。

- **播放失败重试与直链刷新。** 前端监听播放错误后显示提示和重试按钮；后端新增迁移 0025，记录 5 分钟窗口内的 403/410 次数，达到 2 次且距上次刷新超过 20 分钟时原子占用刷新并异步重解析源链接，更新 `video_streams`、标记不再提供的清晰度不可用并刷新源快照。刷新失败保留旧流并在 20 分钟后才再试。测试覆盖窗口计数、20 分钟节流和刷新后直链替换。

- **登录默认画像在 RLS 下查不到。** `defaultProfileID` 用连接池裸查 `profiles`，没有设置 `app.current_account_id`，生产库会返回 404，登录直接失败；本地 PGlite 超级用户绕过 RLS，一直没暴露。改成 `BeginAccountTx` 后再查默认画像。HTTP 端到端测试覆盖了这条链路。

- **观看历史与继续观看分开。** 历史返回所有有进度的稿件，继续观看只留未看完且超过 5 秒的；两者都按画像过滤，RLS 兜底。

- **站点地图。** `/sitemap.xml` 只列公开且已到发布时间的稿件，最多 500 条；`/robots.txt` 禁止抓取后台和 API，指向站点地图。

- **RSS。** `/feed.xml` 输出最新 20 条公开稿件，标题、链接、时间、简介；没有 enclosure，不把源站媒体地址写进订阅。

- **Manifest 图标。** `/manifest.webmanifest` 读站名，`start_url` 和 `scope` 都是 `/`；除 SVG favicon 外新增 192×192 和 512×512 PNG 图标，512 图标标记 `any maskable`，首页补 apple-touch-icon，服务端静态路由直接返回。端到端测试会解析清单确认两个 PNG 尺寸存在。

- **评论草稿按稿件存在 localStorage。** 只保存当前输入内容，成功发送后删除；切换稿件时读取对应键，不会把 A 稿的草稿写进 B 稿。

- **链接预览由服务端注入。** `/v/:id` 和 `/u/:uid` 的 SPA 外壳会带 `og:title`、`og:description`、`og:image`、`og:url`。标题和简介来自用户，全部 HTML 转义；只有公开且已发布的稿件才取标题，找不到时回退到通用页面。封面直接使用源站地址，不经过代理。

- **解析错误码终于分开。** 以前源站超时、无格式、内网链接都被包装成普通校验错误，接口统一 400 `invalid`，前端只能显示同一条英文；解析失败表里也几乎全是 `invalid`。现在 `ValidationError` 带可选 `Code`，`unsafe_url`、`playlist`、`no_formats`、`parse_timeout` 各自返回，无格式是 422、超时是 504；发布页按错误码给中文提示，失败记录也写入真实错误码。

- **文字稿发布后可编辑。** 新增 `GET /api/posts/:id` 和 `PATCH /api/posts/:id`，按 `uploader_uid` 过滤，不是自己的稿件一律 404，不泄露是否存在；源视频走同一接口会被拒绝，避免改掉源站标题却仍挂源链接。标题、正文、封面、简介、定时时间都复用发布时的限制，保存后详情从 `body_md` 重新渲染，不会残留旧 HTML。编辑写一条 `post.update` 审计。

- **依赖漏洞扫描进 CI。** 之前只在文档里写“上线前跑”，没有任何自动检查。现在后端 job 跑 `govulncheck@v1.11.0`，前端 job 对生产依赖跑 `npm audit --audit-level=high`。第一次扫描就发现间接依赖 `quic-go v0.59.0` 的 HTTP/3 QPACK 内存耗尽漏洞（GO-2026-5676），升到 v0.59.1 后清零。

- **CI 的 Go 补丁版本拖后。** 扫描第一次在 CI 失败，不是业务代码，而是 CI 缓存装到了 Go 1.27.4：`net/http` 和 `encoding/json` 的四个漏洞都在 1.27.5 修掉。把两个 job 从 `1.27.x` 固定到 `1.27.5`，`go.mod` 的最低版本也提到 `1.27.5`。顺手修正 Dockerfile：它原来还在用 `golang:1.26`，跟 `go 1.27` 的需求不一致，镜像构建会直接失败。

- **评论分页在相同时间戳下可能重复。** `video_comments_page` 只按 `created_at DESC` 排序，多条评论落在同一时刻时顺序不稳定，翻页可能把同一条显示两次。新增迁移 0021，在时间后加 `v.id DESC` 兜底。测试把 23 条顶层评论时间改成完全相同，再逐页取 10 条，确认 23 条顶层加 1 条回复共 24 条只出现一次。
- **P0 页面走查（WebKitGTK）。** 1440 宽首页、`/v/4`、`/v/5`、`/u/1` 无横向滚动；437px 手机窗口首页、播放页、设置页、空间页无横向滚动，评论框可用；未登录能看 `/v/4` 详情和评论，点赞跳登录；未登录能看 `/u/1`。Chrome、真实 390px 设备和视频画面仍没验。

- **后台举报只有 ID。** 列表原来只显示“稿件 #12”“评论 #34”，管理员还得自己找内容。现在举报查询按目标类型左连稿件、评论和账号，返回目标标题、评论前 80 字或用户名；评论带上所属稿件 ID，前端可跳到 `/v/:id?comment=:id` 定位。同时补上待处理/已处理/已忽略筛选，处理完可以回看。标签由 admin 连接读取，不受 RLS 影响，也不额外暴露举报人之外的信息。

- **互动链路只有服务层测试。** 点赞、收藏、投币、评论以前只测了 `app` 层，HTTP 路由和画像中间件没覆盖。端到端测试补上：点赞后 viewer 立即为真，再点取消；收藏同理；第三次投币返回 400；评论创建后公开列表可见，删除后消失。测试用文字稿，不依赖播放器。
- **本地预览库并发会串语句。** PGlite 的 socket server 在多个连接并发时会出现 `bind message supplies N parameters`、`number of field descriptions` 这类错误，页面请求偶发卡住 30 秒。新增 `HILI_DATABASE_MAX_CONNS` 环境变量，预览可以设成 1 让查询串行；e2e 互动和 WebKit 点赞/收藏/投币/评论已经能跑通。生产 PostgreSQL 不受这个限制，默认仍是 20。
- **WebKit 实测互动。** 在 `/v/19` 点赞、收藏、投币两次、发表评论，接口 viewer 显示 `liked/favorited=true`、`coins=2`，评论能被公开列表找到并删除。刷新页面时预览库又卡住一次，所以“刷新后 UI 状态”仍以接口状态和自动化测试为准。

- **首页骨架比真实卡片矮一截。** 骨架原来只有一条 12px 线和一条 8px 短线，真实卡片是两行标题加元信息，列表加载完成会整体上移。骨架改成 42px 标题区（两行 16px）加 14px 元信息，外边距按 `h3` 对齐。预览库难以稳定停在骨架帧，没做像素对比，但结构与真实卡片一致。
- **图片解码没有约束。** 卡片、排行榜、历史、相关推荐、头像和评论表情都补了 `decoding="async"`；需要懒加载的列表头像和封面保留 `loading="lazy"`。新增 `web/scripts/check-images.mjs`，CI 会扫描全部 TSX，发现 `<img>` 缺异步解码就失败，避免以后新页面漏掉。

- **空间背景和头像回退实测。** 临时账号设置 `overall_bg` 颜色、`upper_bg` 图片、`lower_bg` 颜色后，页面上部是图片、下部是颜色、整体颜色在后，图片区还叠了白色渐变遮罩；1440 宽无横向滚动。头像换成 404 地址后，`img` 消失，首字 `U` 出现，没有破图。
- **头像回退抽成组件。** 空间主头像原来自己维护 `avatarFailed`，关注/粉丝列表只有空值回退，图片加载失败仍会破图。新增 `AvatarImage`，监听 `onError`、源地址变化时重置，空间主头像和关注/粉丝列表共用；列表头像仍懒加载。测试环境没重新构建前端，回退逻辑靠 TypeScript 和后续 CI 产物验证。

- **次要文字对比度不足。** `--ink-3` 在白底只有 3.29:1，`--ink-4` 只有 1.97:1，12px 元信息和小图标看不清；主色 `--accent` 白字只有 3.91:1。调整为 `ink-2 #4d4d55`、`ink-3 #5a5a63`、`ink-4 #6e6e78`、`accent #cf3035`，在白底、`bg-soft`、`bg-inset` 上都达到 4.5:1。新增 `web/scripts/check-contrast.mjs` 进 CI，改色值低于标准会失败。播放器皮肤与白色页面的边界后续已用 Chrome 1440/1024/390 截图走查。

- **邮箱验证和找回密码补齐。** 迁移 0022 新增 `account_tokens`，只存令牌 SHA-256 哈希；验证令牌 24 小时有效，重置令牌 30 分钟有效，全部一次性消费，签发新令牌时清理过期/已用超过一天的旧记录。新增 SMTP 发信配置和 `log` 本地模式；邮件头去掉换行防注入。站点开启 `email_verification_enabled` 后，未验证账号发布、评论、互动、举报、分组操作和生成 API Key 都返回 403 `email_unverified`。改邮箱必须验当前密码；重置密码递增 `token_version`，旧登录全部失效。测试覆盖注册发信、重复使用令牌、过期令牌、旧密码失效、新密码登录、未知邮箱不暴露和不发信。

- **登录设备管理。** 迁移 0023 新增 `account_sessions`，每次注册、登录、改密创建一条会话，JWT 增加 `sid`。中间件在验签和 `token_version` 之后再调 `auth_session_valid` 确认会话未撤销，并把 `last_seen_at` 最多每分钟刷新一次。设置页展示浏览器、IP、最近活动和当前标记，可撤销单个设备或退出其他设备；改密会撤销旧会话并签发新会话，改密响应带新的 `session_id`。撤销当前会话会让本机令牌下一次请求 401。测试覆盖多设备创建、当前标记、撤销、退出其他、改密后旧会话失效和新会话有效。

- **弹幕举报。** 迁移 0024 把 `reports.target_type` 的约束扩到 `danmaku`。举报前检查弹幕所属稿件未删除；后台列表左连 `danmaku` 显示弹幕前 80 字和所属稿件 ID，可直接跳到详情。播放页新增弹幕列表，展示前 200 条，登录用户可逐条举报。测试覆盖弹幕举报创建、后台标签和所属稿件 ID。

- **直链刷新状态机。** `recordStreamBlocked` 在数据库里维护 `blocked_window_start` 和 `blocked_window_count`，先把 `last_refreshed` 原子推进到当前时间作为刷新租约，避免并发重复刷新；`RefreshVideoStreams` 用原 `source_url` 重新解析，按清晰度 upsert 流、停用消失的清晰度、更新源快照并写 admin 审计。后台 goroutine 有进程内 in-flight 去重；多实例时数据库租约仍能限制 20 分钟内只刷一次。

- **触发任务 CEL。** 复用已有的 `trigger_rules` 表，新增 cel-go 条件环境（15 个变量），创建和更新时编译并检查输出为 bool；动作支持 `log` 写 `trigger.fire` 审计和 `notify` 站内通知（迁移 0026 把通知 kind 扩到 `trigger`）。点赞、收藏、投币、转发和评论成功后评估，只有 `active` 为真才执行，同一规则 1 分钟冷却，评估失败不影响用户操作。设置页增加触发规则列表、创建、启停和删除。测试覆盖 CEL 语法/类型错误拒绝、命中去重、cooldown、通知写入、更新和删除。

- **HLS 支持。** 迁移 0027 允许 `video_streams.manifest_mode='hls'`。yt-dlp 解析保留带音视频的 muxed HLS 格式，源站 m3u8 由 `/api/stream/:id/:quality/video` 代理，清单里的变体和子分片/密钥 URI 全部改写成带 HMAC 签名的同源地址（签名绑定稿件、清晰度、类型和目标 URL），子请求再次验签并通过 `netguard` 校验地址；清单不暴露源站地址。前端 `Player` 增加 HLS 分支，用 hls.js（Safari 走原生 HLS）播放，清晰度面板能选 HLS 流。测试覆盖 muxed HLS 解析、签名校验、篡改拒绝和清单改写。

- **B 站登录 Cookie 配置。** `parsing.bilibili_cookie`（或 `HILI_BILIBILI_COOKIE`）只用于部署级请求头，进入 `bilibili.com` 公开 API 的 curl/Go 请求；短链跳转不携带 Cookie，不写入数据库和日志。测试用本地 HTTP 服务确认 Cookie 头正确发送；真实登录 Cookie 是否能拿到更高清晰度还没在线验证。

- **定时发布调度器。** 迁移 0028 给 `videos` 增加 `publish_notified_at`，并给通知 kind 加 `publish`；迁移时把已到点的历史稿件标记为已通知，避免部署后补发一堆旧通知。`DispatchScheduledPublish` 每分钟用 `FOR UPDATE SKIP LOCKED` 锁定最多 20 条到点未通知的公开稿件，在同一事务里写 `publish_notified_at` 并给关注者插入通知，失败回滚后下一轮自动重试；多实例也不会重复。测试覆盖到点通知、未到点不通知、第二次执行幂等。

- **图文图片统计与失效标记。** 渲染后的正文按 `<img>` 统计图片数，`VideoDetail.image_count` 和作者数据页 `video.image_count` 都可读。前端渲染文章后给正文图片统一加 `loading="lazy"`、`decoding="async"`、`no-referrer`；图片加载失败（含已缓存但自然宽度为 0）时加 `image-broken` 类、改写 alt/title 并用虚线占位样式显示“图片加载失败”，不依赖服务端抓外链，避免 SSRF。

- **私信。** 迁移 0029 新增 `conversations`（账号对排序唯一）和 `direct_messages`，两张表都开 FORCE RLS，只有参与者可读写。接口支持对话列表、未读数、打开对话自动标记已读、发送消息；发送要求邮箱验证，写 `message.send` 审计，并通过 `notify_account` 给收件人发 `message` 通知。前端新增 `/messages` 双栏页，空间页和账号菜单有入口，通知点击跳到对应对话。测试覆盖发送、自聊拒绝、超长拒绝、未读计数、打开即已读、回复和通知写入；RLS 由 CI 的 `hili_app` 角色验证。

- **前端组件测试。** 引入 vitest + jsdom + Testing Library，CI 前端 job 增加 `npm test`。测试覆盖视频卡片跳转/元信息/懒加载/文字稿占位/封面加载失败回退、`AvatarImage` 空地址和 404 回退、`CommentText` 已知表情替换和未知 token 保留。HLS 的 hls.js 改为动态导入，只在 HLS 播放时加载单独 chunk，播放器主 chunk 维持约 1.14MB。

- **源评论与弹幕。** B 站解析结果在源快照里保留 `aid`/`cid`；新增 `/api/videos/:id/source-comments` 和 `/source-danmaku`，用公开 API/XML 接口读取，10 分钟内缓存，失败只提示源暂时不可用，不影响本站评论和播放。播放页把源弹幕合并进 Canvas（标记 `source`，不可举报），并在评论下方展示源评论分页。测试覆盖评论 JSON 和弹幕 XML 解析、HTML 实体、颜色和模式映射；非 B 站稿件返回空数组。

- **多源合并。** 迁移 0030 新增 `video_sources`。作者可以给自己的视频添加另一个平台的源链接，解析后流写入 `video_streams`，清晰度标签加平台前缀（如 `bilibili-720p`）避免冲突；详情返回备用源列表，播放器清晰度面板直接能选。删除备用源会同时删除带该平台前缀的流。测试覆盖添加、重复拒绝、非作者 404、流合并、删除后流消失。

- **移动端全屏/横屏。** 播放器监听 fullscreenchange，在小于 900px 的屏幕进入全屏时尝试 `screen.orientation.lock("landscape")`，退出时解锁；补了 `.hili-player:fullscreen` 铺满和横屏去圆角样式。浏览器 API 不支持时静默降级，真实手机横屏行为还没实测。

- **IP 属地自动识别。** 新增可选 `geoip.db_path` / `HILI_GEOIP_DB` 指向 MaxMind GeoLite2 City mmdb；登录时查国家/省/市写入 `accounts.ip_location`（迁移 0031），空间页展示“IP 属地”。未配置数据库或查不到时保持为空，不影响手动城市。测试用假定位器覆盖登录和空间返回；另加可选 `HILI_TEST_GEOIP_DB` 测试，并用 MaxMind GeoIP2 City 测试库实测 `81.2.69.160` 返回“英国 · 英格兰 · 伦敦”、`216.160.83.56` 返回“美国 · 华盛顿州 · Milton”、回环和非法 IP 返回空。

- **评论列表虚拟化。** 评论项加 `content-visibility: auto` 与 `contain-intrinsic-size: auto 120px`，超过一屏的评论由浏览器跳过布局和绘制，避免 200 条以上 DOM 全部参与渲染；不引入 JS 窗口计算，滚动条和回复表单不会因为估算高度而跳动。

- **视觉回归脚本。** 新增 `web/scripts/visual-check.mjs`（`npm run visual`），通过 WebDriver 依次打开首页、播放页、空间页、关于、我的、设置和私信，在 1440×1000、1024×768、390×844 截图并检查 `scrollWidth > clientWidth`；输出 PNG 和 `report.json`。需要本机有 WebDriver（如 WebKitWebDriver），不进 CI；WebKitGTK 已跑出 21 张截图，全部无横向溢出。

- **视觉走查实测。** 用 `npm run visual` 对最新构建跑过：1440、1024 和 437（WebKit 最小窗口宽度，代表 390 档）各 5 个页面，共 15 张截图，`scrollWidth` 全部等于 `clientWidth`，无横向溢出；登录态覆盖设置页和私信页。截图和 `report.json` 在 `/tmp/hili-shots`，真实 390px 设备还需一次实测。

- **就地设置。** 播放页“弹幕设置”面板直接调整开关、透明度（350ms 防抖）、密度和屏蔽词，立即生效并 `PATCH /api/me/settings`，同时更新本地会话账号，不再跳设置页。空间页作者“编辑空间”改为弹窗，直接保存头像、简介、上/下/整体背景和自定义 CSS，保存后重新拉空间并同步会话账号。原设置页保留作为集中入口。

- **自定义空间视图下找不到编辑入口。** 空间默认走自定义 iframe 时，“编辑空间”只在默认视图头部，作者打开自己的空间反而不能直接改背景。现在自定义视图顶部也放编辑按钮，弹窗包含头像、简介、三层背景和自定义 CSS。WebKit 实测播放页弹幕设置面板可展开并保存密度（0.5 写入账号设置），空间编辑弹窗字段齐全、可取消，437 宽无横向溢出。

- **移动端与导航调整。** 底部导航改为 首页/排行/投稿/私信/我的 五项，私信用 `/api/messages` 未读数显示角标；设置入口收进新的 `/me` 页，里面列出个人主页、历史观看、点赞、收藏、私信、通知、发布和账号设置。移动端收紧顶部栏和内容留白，首页卡片改为两列，播放器边距与 12px 内容边距对齐（修掉了 437px 下 2px 横向溢出），弹幕设置面板在窄屏纵向排列。登录页改为极简居中表单，不再显示侧栏。WebKit 实测 1440/1024/437 宽无横向溢出，首页两列，`/me` 9 个入口正常。

- **真实 H.264 播放链路验证。** 本机补装 `gstreamer1.0-libav`、`gstreamer1.0-plugins-bad`、`gstreamer1.0-tools`（只改运行环境，不进仓库）后，WebKitGTK 的 `canPlayType('video/mp4; codecs="avc1..."')` 返回 `probably`。`/v/1`（direct）请求 `/api/stream/1/720p/video` 后 readyState 4、960×540、currentTime 前进并渲染实际画面。`/v/4` 首次请求返回 403/502 触发直链刷新状态机，刷新后 dash.js 请求 `/api/manifest/4.mpd` 和 `/api/stream/4/480p/video` 的 206 Range 分片，readyState 4、853×480、约 12.9 秒起播到 1.07 秒，截图可见源视频画面。`/v/5` 的 dash.js 加载清单并发起 206 Range 探测，播放器拿到 1280×720 元数据；但 googlevideo 当前限速约 90KB/s，720p 单段文件 26MB 下载需约 5 分钟，95 秒内仍停在 readyState 1，起播时间受上游带宽限制待复测。全屏按钮用脚本点击拿不到 WebKit 的 transient activation，仍待真实点击验收。

- **认证页统一极简与手机首页回退。** 注册、忘记密码、重置密码、邮箱验证接入共享 `AuthFrame`，与登录共用居中品牌、柔和背景、进入动画和提示框；去掉原来的大标语侧栏与源平台列表。移动端首页从两列改回单列大封面，封面隐藏源平台标签、播放浮层和“不感兴趣”叉号，不感兴趣改为封面下方轻量文字按钮；桌面仍保留悬停操作。WebKit 实测 437px 宽下登录、注册、忘记密码、重置密码（含无令牌/带令牌）5 个认证页都渲染极简卡片且无横向溢出；登录后首页单列，封面宽约 413px，源标签隐藏，不感兴趣按钮位于封面下方；1440px 下仍为 4 列，不感兴趣保留悬停圆钮。“我的”页按账号中心重做：顶部横幅 + 头像、用户名、UID、IP 属地、加入时间，主按钮直达个人主页；下面五项真实计数（历史、收藏、点赞、私信未读、通知未读）来自现有接口，不用占位数据；最近观看读取 `/api/me/continue?limit=4` 并显示进度；底部拆成创作和账号两块，保留全部九个入口并展示邮箱验证、画像数和注册时间。桌面 5 列指标，窄屏 3+2 网格，移动端按钮整行、最近观看 176px 横向滑动。WebKit 实测 1440 与 437 宽均无横向溢出，计数与继续观看卡片来自预览库真实数据。首页撤回近期移动端改写，恢复原版网格间距（桌面 28/18、小屏 22/14、窄屏 24）、原版卡片字号和继续观看宽度；同时移除视频卡片覆盖在封面上的“不感兴趣”叉号，播放页和设置里的不感兴趣入口保留。

- **私信页重做。** 改为整块聊天布局：左侧会话列表包含搜索框、头像、最后消息、时间和未读角标；右侧按日期分隔消息，对方白底描边气泡、己方品牌色气泡，发送后自动滚到底部。输入框随内容长高，Enter 发送、Shift+Enter 换行，带字数统计、发送中状态和错误提示。窄屏下按路由只显示会话列表或对话，对话头部提供返回按钮，修复了原来两栏上下堆叠和 180px 列表高度的问题。WebKit 实测 1440 与 437 宽无横向溢出，列表/对话切换与返回按钮显示正常；新增组件测试覆盖会话列表未读数和发送消息。下一步做空间可视化编辑。

- **空间编辑可视化。** 编辑弹窗改成 980px 双栏：左侧是带骨架投稿卡片的默认空间实时预览，右侧分 01 头像与简介、02 三层背景、03 自定义 CSS 三段。头像或简介输入时预览即时更新；每层背景有当前色块、6 个预设色、清除按钮和“被整体背景盖住”提示，点击预设后预览背景立刻变化。底部固定错误提示、取消和保存按钮，保存中显示旋转图标。窄屏改为单列，预览在上、表单在下、按钮整行。WebKit 实测 1440 和 437 宽无横向溢出，临时修改简介和上部预设色时预览同步更新，取消后弹窗关闭且未保存。弹窗组件新增 `size="xl"`，其余弹窗宽度保持原样。

- **统一焦点与过渡。** 保留全局 `:focus-visible` 描边，主按钮、消息发送键和空间背景预设的焦点环向外扩 3px；视频卡片不再在整张卡片和外层重复描边，焦点环直接落在封面上。Shell 顶部加入“跳到主要内容”跳转链接，`main` 带 `id="main-content"` 和 `tabIndex={-1}`，主导航当前项补 `aria-current="page"`。内容区用 `.page-stage` 按路径切换做 220ms 淡入上移；基础样式和组件级 `prefers-reduced-motion` 都会关闭动画与过渡。WebKit 实测 1440 和 437 宽无横向溢出，`page-enter` 动画、`aria-current` 和跳转链接均存在。

- **全屏弹幕修复。** 用真实指针点击 Video.js 全屏按钮时发现，原实现只把内层 `.media-container` 放进全屏，外层 `.hili-player` 和弹幕 Canvas 仍是 1152×652，弹幕不会出现在全屏里。现在在播放器根节点捕获全屏按钮点击和 `F` 键，阻止内层全屏并改为让 `.hili-player` 进入全屏；`fullscreenchange` 时同步按钮的 `data-fullscreen` 和 `aria-label`，横屏锁定逻辑保持不变。WebKit 实测全屏后播放器、视频和 Canvas 均为 1440×1000，发布一条“全屏弹幕测试”后截图可见弹幕绘制在画面上；再次点击按钮和按 Esc 均能退出并恢复图标。HLS 原生 video controls 全屏后续改成自定义容器全屏按钮（见下方 HLS 全屏），移动端横屏锁定待真实手机验证。

- **Chrome 与 390 视口实测。** 在 `/tmp` 临时解压 Chrome for Testing（未写入仓库），用 Playwright 跑 1440×1000、1024×768、390×844 三档。首页/`/v/1`/空间/我的/设置/私信 6 个路由共 18 张截图 `scrollWidth` 全部等于 `clientWidth`；390 宽首页单列，封面宽 362px，无封面叉号，底部导航为首页/排行/投稿/私信/我的；登录、注册、忘记密码、重置密码 4 个认证页在 390 宽都是极简居中卡片、无侧栏。Chrome 播放 `/v/1` 3.1 秒元数据就绪（960×540），`/v/4` 11.2 秒就绪（853×480，`readyState` 4，请求 `/api/manifest/4.mpd` 与 360p/480p 视频/音频流），两页全屏后播放器、视频、弹幕 Canvas 均为 1440×1000。

- **触发规则接口路径修正。** Chrome 走设置页时发现前端请求 `/api/me/triggers` 返回 404：后端实际注册在 `/api/triggers`，与 `docs/api.md` 和前端不一致。已把后端路由统一到 `/api/me/triggers`，并在 HTTP 端到端测试里加入登录后读取规则列表的断言。Chrome 复测设置页无 4xx 资源请求。

- **移动触控模拟与播放器边界走查。** Chrome 以 390×844、`isMobile=true`、`hasTouch=true`、DPR 2 打开首页、播放页、空间、我的、设置、私信，`scrollWidth` 均等于 `clientWidth`；底部导航固定，首页单列封面 362px，播放页评论框宽 362px。检查 1440/1024/390 播放页截图，播放器圆角与白色页面边界干净，深色控制条图标和进度条可辨认。YouTube `/v/5` 在临时只保留 144p 后用 Chrome 等待 190 秒，仍因上游限速和提前断流反复重试整段下载，未起播，保留为网络条件待复测。

- **设置页触发规则与空间编辑保存走查。** Chrome 走设置页完成触发规则创建、停用、启用、删除全流程，列表文案和按钮状态同步更新，控制台无报错；此前的 `/api/me/triggers` 404 已由前一轮路由修正解决。空间编辑在 Chrome 中修改简介并点选上部背景预设色，实时预览同步更新，保存后接口返回新值和 `#f8f4ec`，随后用接口恢复预览账号原值。两项交互均已通过真实浏览器表单操作验证。

- **页面走查与表单无障碍名称。** Chrome 对历史、收藏、点赞、通知、发布页、文字稿发布页、稿件数据、后台、全站设置、排行 10 个路由在 1440 和 390 宽走查，均无横向溢出、无 4xx 响应和控制台错误。无障碍扫描发现播放页弹幕输入/评论框、设置页空间与黑名单等 13 个字段、后台搜索框、全站配置输入和开关、排行榜封面链接缺少可访问名称；均已补 `aria-label`。复扫 15 个主要路由，未命名字段、未命名按钮/链接和重复 ID 均为 0。

- **客户端页面标题。** 原来只在站点信息返回时把 `document.title` 设成站名，SPA 内跳转和详情页水合后标题都会变回站名。新增 `useDocumentTitle`，页面加载完把标题设为 `标题 · 站名`，搜索、文字稿筛选、与某人的私信、稿件数据也带具体标题；站点信息只有在标题仍是“正在载入”时才写站名，不再覆盖服务端注入的详情标题。Chrome 实测 16 个登录路由、4 个认证页标题正确，点击底部/侧栏导航从首页跳到排行后标题同步变化。

- **弹窗焦点管理。** 所有弹窗共用 `Modal` 组件。原来只处理 Esc 和背景滚动，打开后焦点仍留在页面，Tab 会跑到遮罩后面。现在打开时把焦点放到弹窗容器（已有 `autoFocus` 字段时不抢焦点），Tab 和 Shift+Tab 在弹窗内可见控件之间循环，Esc 仍关闭弹窗，卸载时把焦点还给触发按钮；`onClose` 改走 ref，避免父组件重渲染时反复抢焦点。Chrome 实测空间编辑弹窗初始焦点在弹窗内，连续 Tab 依次到关闭、头像、简介、背景和预设色，末项 Tab 回到第一项，首项 Shift+Tab 到末项，Esc 关闭后焦点回到“编辑空间”按钮。新增组件测试覆盖焦点循环、Esc 和焦点归还。

- **慢速 SegmentList 不再无限重试。** 排查 YouTube `/v/5` 时发现 dash.js 默认 `fragmentRequestTimeout=20000`，整文件单段超过 20 秒会被主动中断，代理返回 200 但只写出一部分，播放器反复重试永远拿不到完整分片。现在通过 `DashVideo` 的 `source.engine.dashJs` 把 `fragmentRequestTimeout` 设为 0，让慢速整段下载自然完成；Chrome 复测 B 站 `/v/4` 仍在 11.3 秒就绪（853×480，分片请求不变），YouTube `/v/5` 在临时只保留 144p 流、上游限速约 20-30KB/s 的条件下 117.5 秒 `readyState` 到 4、256×144 开始播放并截到画面，随后恢复全部清晰度。默认高清晰度整段文件更大，起播时间仍取决于上游带宽。

- **网站开源声明页。** 原需求要求使用的开源项目同时在文档和网站标明，网站此前没有入口。新增 `/about`（无需登录）：三条原则卡片说明不储存媒体文件、源平台只读和版权合规，下面列出 Go、Gin、pgx、PostgreSQL、golang-migrate、cel-go、yt-dlp、goldmark、bluemonday、React、Vite、Video.js、dash.js、hls.js、Lucide 的用途、许可证和官网链接。认证页底部、`/me` 页底部和账号菜单都加入口；新增组件测试，Chrome 实测 1440 和 390 宽无横向溢出，标题为“关于 · 站名”。

- **私信表情。** 私信页读取 `/api/emojis`，输入框加入与评论共用的表情选择器，点选后插入 `:名称: ` 并把焦点放回输入框；消息气泡改用 `CommentText` 渲染，已发布的表情 token 显示为图片，未知 token 保留原文本。新增组件测试覆盖表情渲染，Chrome 实测桌面选择和插入表情后弹窗收起、输入框恢复焦点，桌面与 390 宽无横向溢出。

- **DASH 失败提示与重试。** 用 Chrome 拦截清单返回 502 或分片返回 503 时，dash.js 不触发 video 的 `error` 事件，页面只显示黑屏没有提示。现在通过 `DashVideo` 的 `mediaRef` 拿到适配器，监听 dash.js 的 `error` 和 `playbackError`，转发到播放器 `onError` 显示“播放失败，源可能暂时不可用。”和重试按钮。Chrome 实测两种失败都会出现提示；恢复清单后点击重试，提示消失并在 45 秒内重新达到 `readyState` 4、853×480。正常 `/v/4` 分片请求和播放不受影响。

- **PWA 图标补齐。** 生成与 favicon 一致的 192×192 和 512×512 PNG（白底、浅描边、红色播放标记），加入 `web/public` 并随 Vite 构建复制到静态根目录；`/manifest.webmanifest` 返回两个 PNG 条目和 SVG，512 标为 `any maskable`，首页增加 `apple-touch-icon`。服务端新增 `/icon-192.png`、`/icon-512.png` 静态路由；curl 确认均返回 200 `image/png`，e2e 测试解码清单检查图标字段。

- **DASH 清晰度记忆。** 原来直链和 HLS 选择会写入 localStorage，DASH 只通过播放器菜单临时切换，刷新后回到自动。现在通过 DashAdapter 的 `videoRenditions` 监听 `addrendition` / `change`：菜单切换时保存当前 rendition id，下次打开先等 rendition 列表出现再选中同一档；选择 Auto（无选中 rendition）会删除本机偏好。Chrome 实测预置 `360p` 打开 `/v/4` 后视频为 640×360，在播放器菜单切到 `480p` 后 localStorage 写入 `480p`，刷新后视频为 853×480，控制台无错误。

- **账号菜单直接切换画像。** 原来画像切换只能在设置页操作，账号菜单只能切账号。现在账号菜单新增“推荐画像”分组，列出 `current.profiles`，当前画像标“当前”，默认画像标“默认”，点击调用 `selectProfile` 并写入本机画像映射；菜单增加视口高度限制和纵向滚动，画像多时不会顶出屏幕。Chrome 实测桌面和 390 触控模拟下均可从账号菜单切到新建的验收画像，本机 `hili.profiles.v1` 映射同步更新，再切回默认画像，控制台无错误；测试后临时画像已删除。

- **表情选择器键盘细节。** 评论和私信共用的 `EmojiPicker` 按钮补 `aria-haspopup="listbox"` 和 `aria-expanded`，面板打开时按 Esc 会收起并把焦点放回“表情”按钮；新增 `EmojiPicker.test.tsx` 覆盖打开状态、点选表情和 Esc 关闭，组件测试增至 13 项。

- **路由滚动位置。** 原来 SPA 内跳转保留上一页滚动位置，从设置页底部点排行会停在半空。Shell 现在按 `location.key` 把滚动位置存进 sessionStorage：PUSH/REPLACE 的页面用 rAF 回到顶部，POP 恢复上次保存值；带 hash 的路由不干预（交给设置页自己的锚点滚动），用 `activeKeyRef` 忽略切换瞬间旧监听器写回的钳制值，恢复期间暂停记录并在内容加载未撑开高度时最多重试 12 次。Chrome 实测设置页滚到 1500 后点排行，排行在滚动 0；浏览器后退回设置页恢复到 1500。

- **HLS 实测与空源统计兜底。** 用临时预览稿件挂 Mux 公开 HLS 测试流走完整代理播放流程时发现两个问题：没有源快照的稿件 `source.stats` 为 null，`StatsColumn` 读取 `views` 会崩溃；hls.js 带 Range 请求 m3u8 时代理把 List 请求 Range 原样透传给支持 206 的源站，随后被“清单必须 200”的判断误报 502。现在播放页类型允许源统计为 null，统计列返回 `--`；HLS 清单请求不再向上游传 Range，并接受 200/206。Chrome 实测 HLS 代理返回签名子清单/分片，播放器 readyState 4、320×184、currentTime 前进并截图确认；测试后临时稿件已删除。

- **评论交互 Chrome 走查。** 在 `/v/1` 用预览账号走完整评论流程：输入并发表评论、点赞（`data-active=true`）、展开回复表单并发表回复、删除顶层评论后回复一起消失，控制台无错误，测试评论已清理。评论框的 `aria-label`、表情选择器和草稿逻辑在真实表单下工作正常。

- **HLS 全屏弹幕。** HLS 播放分支原来直接用原生 video controls，浏览器全屏只放大 video 元素，弹幕 Canvas 会被排除。现在 video 加 `controlsList="nofullscreen"` 隐藏原生全屏按钮，播放器右上角增加 `hls-fullscreen` 按钮，调用与 DASH/直链相同的 `toggleRootFullscreen` 让 `.hili-player` 进入全屏，并根据 `fullscreenchange` 切换 Maximize/Minimize 图标和 aria-label。Chrome 用临时 Mux HLS 流实测：点击后 `fullscreenElement` 为 `.hili-player`，播放器、视频和 Canvas 都是 1440×1000，aria-label 变为“退出全屏”；再次点击退出恢复“全屏”，控制台无错误，临时稿件已删除。

- **账号菜单 ARIA 与焦点。** 账号菜单容器已有 `role="menu"`，但里面的链接和按钮没有菜单项语义，Esc 关闭后焦点也会丢失。现在 11 个菜单项统一补 `role="menuitem"`，账号按钮加 ref，Esc 关闭菜单后把焦点放回账号按钮；保留点击外部关闭。Chrome 390 触控模拟下实测菜单项 11 个、`aria-expanded` 从 true 切到 false、关闭后 `activeElement` 为 `account-btn`，无横向溢出。

- **未读角标自动刷新。** 原来顶栏通知铃铛和底部私信角标只在登录账号、画像或路由变化时请求一次，页面停留久了数字不会更新。现在同一 effect 内提供 `loadUnread`，在窗口 focus、`visibilitychange` 恢复可见以及每 60 秒且页面可见时刷新两个未读接口，离开页面或切换账号时清理监听和定时器。Chrome 用 route 模拟未读数从通知 7/私信 3 变为 9/4，派发 `visibilitychange` 后角标同步变为 9 和 4，私信接口请求次数从 1 增至 2。

- **GeoIP 真实 mmdb 查库。** 下载 MaxMind 公开测试库到 `/tmp`（不写入仓库），新增 `internal/geo/geo_mmdb_test.go`，只有设置 `HILI_TEST_GEOIP_DB` 时才运行，CI 默认跳过。本地运行 `HILI_TEST_GEOIP_DB=/tmp/GeoIP2-City-Test.mmdb go test ./internal/geo` 通过，确认中英文名称选择和“国家 · 省州 · 城市”拼接正常，非法 IP 返回空不报错。

- **搜索框键盘导航。** 顶栏搜索框补 `role="combobox"`、`aria-autocomplete="list"`、`aria-expanded`、`aria-controls` 和 `aria-activedescendant`，建议和最近搜索项放进 `role="listbox"` 的选项里并同步 `aria-selected` 与高亮；ArrowDown/ArrowUp 循环切换，Enter 使用当前高亮项，Esc 关闭。Chrome 实测输入“第”后高亮第一条建议，Enter 跳到对应搜索结果页，标题同步为搜索词；回首页后 ArrowUp 高亮最近搜索、Esc 收起下拉，控制台无错误。

- **分组和黑名单表单 Chrome 走查。** 设置页新建收藏分组、原地改名、删除，分组列表状态和接口一致；隐私区的关键词过滤填入临时词点击“保存黑名单”后 `/api/me` 返回 `["临时验收词"]`，清空再保存恢复为空数组。全程控制台无错误，临时分组已清理。

- **播放器按播放模式分包。** 原来 `Player.tsx` 静态导入 `DashVideo`，整个 1.14MB 播放器 chunk 都包含 dash.js，直链和 HLS 稿件也要下载。现在只保留 `import type`，运行时在 `mode === "dash"` 时动态 import `@videojs/react/media/dash-video`，加载期间显示“正在装载播放器”；DashVideo 的错误转发、清晰度记忆和全屏逻辑不变。构建后 Player 主 chunk 268KB / 76KB gzip，dash-video 独立 chunk 876KB / 260KB gzip；Chrome 实测 `/v/1` 只请求 index + Player 并 960×540 播放，`/v/4` 额外请求 dash-video chunk 后 853×480 播放，控制台无错误。

- **静态资源缓存策略。** 构建产物文件名带哈希，但 Gin 静态目录原来没有 Cache-Control。现在安全头中间件按路径补缓存头：`/assets/*` 一年 immutable，`/favicon.svg`、`/icon-192.png`、`/icon-512.png` 缓存一天，入口 HTML 仍由 NoRoute 设 `no-cache`，API 各自的缓存头不受影响。curl 确认 index JS 返回 `public, max-age=31536000, immutable`、图标返回 `max-age=86400`、首页返回 `no-cache`；e2e 测试会写入临时 assets 文件并检查 immutable。

- **手机搜索记录与操作反馈。** 手机端顶栏搜索原来提交后不会写入最近搜索，Esc 也不能关闭搜索条；现在和桌面共用 `rememberSearch`，输入框补 `enterKeyHint="search"`、Esc 关闭搜索条。Chrome 390 触控模拟下清空最近搜索后打开手机搜索、输入“第”并回车，跳到 `/?q=第`，本机 `hili.recent_searches.v1` 写入 `["第"]`，搜索条关闭。播放页操作反馈 `action-note` 补 `role="status"`，让复制/转发/不感兴趣结果可被读屏播报。

- **静态资源 gzip 压缩。** 带哈希的 `/assets/*` 之前直接返回原始文件，主 JS 约 299KB。新增 `staticGzip` 中间件，只处理 GET `/assets/*`、客户端接受 gzip 且没有 Range 的请求；包装 ResponseWriter，在 200 响应时创建 gzip writer、删除原 Content-Length、写入 `Content-Encoding: gzip` 和 `Vary: Accept-Encoding`，处理了 Gin 静态文件先写 404 再写 200 的状态切换和 `render.Data` 后置 Content-Length 的情况。curl 实测 index JS 从 299328 字节降到 98799 字节且 `gzip -t` 通过，无 Accept-Encoding 时保持原文；e2e 测试解压校验正文。媒体流和 `/api/manifest/*` 不压缩；随后把 `/api/*` JSON 也纳入压缩范围（排除 `/api/stream/`、`/api/manifest/` 和 Range 请求），e2e 测试增加 `/api/site` 的 gzip 解压校验，Chrome 播放 `/v/1` 时资源均带 `Content-Encoding: gzip` 且媒体流保持原始字节。

- **表情网格方向键导航。** `EmojiPicker` 打开时监听方向键：从触发按钮按 ArrowDown 进入第一项、ArrowUp 进入最后一项，网格内 ArrowRight/Left 前后移动，ArrowDown/Up 按 6 列上下移动，Esc 仍关闭并归还焦点。`EmojiPicker.test.tsx` 增加第二枚表情并断言焦点在选项间移动，组件测试 13 项全部通过。

- **标签页 ARIA 语义。** 页面里已有 `role="tablist"` 的几组切换按钮之前没有 `role="tab"` / `aria-selected`，读屏只会当成普通按钮。现在首页稿件类型、收藏/点赞、设置分组类型、空间投稿/关注/粉丝与排序、后台分类和举报状态都补齐 tab 语义和 aria-label。Chrome 扫描 `/`、`/library`、`/settings`、`/admin`、`/rank` 的每组 tablist，子项均为 `role=tab` 且只有一个 `aria-selected=true`。

- **播放器 F 键复测。** Chrome 在 `/v/1` 点击播放器后按 `F`，焦点在 `.media-container`，快捷键由播放器根节点捕获并把 `.hili-player` 切到全屏（1440×1000），不会只放大内层容器。快捷键帮助里的 F 键说明同步改为“进入 / 退出全屏（含弹幕）”，并注明 HLS 使用原生视频控件。

- **通知页全部已读走查。** 临时插入一条未读关注通知后打开 `/notifications`，页面显示 1 条未读、行带未读标记、“全部已读”按钮可用；点击后未读标记清零、副标题变为“没有未读”、按钮禁用，数据库 `read_at` 已写入；控制台无错误，测试通知已删除。

- **全站设置保存 Chrome 走查。** `/admin/settings` 展示 11 项配置（站点名称、开放注册、邮箱验证、个性化推荐、日志保留、解析并发、公开接口限流、热度半衰期、端口需重启、热度权重、默认主页模板）。把日志保留天数从空改为 45 保存后接口返回 45，再清空保存恢复 null，控制台无错误，其他配置未改动。

- **播放页点赞/收藏切换 Chrome 走查。** 在 `/v/1` 点击点赞按钮两次，按钮 `data-active` 与 `/api/videos/1/viewer` 的 `liked` 同步从 false → true → false；收藏同样 true → false，没有残留状态，控制台无错误。

- **收藏分组移动与筛选 Chrome 走查。** 临时创建收藏分组并收藏 `/v/1`，在 `/library` 把稿件分组下拉切到新分组后接口返回 `group_id=168`、分组计数变为 1，点击分组筛选条只显示 1 张卡片；随后取消收藏并删除临时分组，控制台无错误。测试期间发现分组创建接口字段是 `group_type`，前端/文档一致，非实现问题。

- **登录态缓存串数据修复。** Chrome 走关注流程时发现：POST `/api/users/2275/follow` 已成功，但紧接着的 GET 仍返回旧的 `is_following=false`，因为 `userSpace` 带账号相关字段却设置了 `Cache-Control: public, max-age=10`，浏览器复用了缓存。同类问题也存在于个性化/黑名单过滤后的 `/api/videos`。现在登录态访问 `/api/users/:uid` 和 `/api/videos` 返回 `private, no-store`，匿名访问保持 `public, max-age=10` 并加 `Vary: Authorization, X-Profile-Id`；关注/粉丝列表统一 `private, no-store`。e2e 增加匿名/登录态缓存头断言；Chrome 复测关注按钮 关注 → 已关注 → 关注，接口 following 与 followers 0→1→0 同步且 cache-control 为 `private, no-store`。

- **标签页键盘切换。** 新增 `handleTabListKeys`，在 8 组 tablist 上监听左右键、Home、End，阻止默认滚动并在当前 tab 同组内移动焦点、触发点击选中。Chrome 实测首页稿件类型：焦点从“全部”按 ArrowRight 切到“视频”（URL `/?type=video`），End 切到“图文”，Home 回到“全部”（URL `/`），每次只有一个 `aria-selected=true`。

- **空间自定义视图底色对比度同步。** 主站对比度调整后，`space_frame.go` 内嵌模板仍残留旧灰字 `#5f5f68` / `#8d8d95`。现在头像回退和简介改为 `#4d4d55`，统计、空状态和元信息改为 `#5a5a63`，与主站 AA 色阶一致；`space_frame_test.go` 断言旧低对比色不再出现。

- **空间保存后 iframe 缓存刷新。** 自定义空间 iframe 的 `/u/uid/frame` 响应带 30 秒公开缓存，作者保存编辑后 iframe URL 没变，可能继续显示旧内容。现在 Space 页增加 `frameVersion`，保存成功后 iframe `src` 变为 `/u/uid/frame?v=1` 强制取新内容。Chrome 实测编辑简介保存后发出 `/u/1/frame?v=1` 请求，响应正文包含新简介，`v=0` 的旧请求不包含；测试后已通过接口恢复原简介。

- **压缩响应统一 Vary。** 可压缩路径（`/assets/*`、`/api/*` 排除媒体）无论当前请求是否被压缩都返回 `Vary: Accept-Encoding`，避免共享缓存把未压缩版本按 URL 缓存后错误复用；e2e 断言静态资源的 Vary。

- **账号菜单方向键导航。** 在已有 menuitem 语义和 Esc 归焦的基础上，账号菜单打开时监听 ArrowDown/ArrowUp/Home/End，在可见菜单项之间移动焦点：从按钮按 ArrowDown 进入首项、ArrowUp 进入末项，Home/End 到首尾。Chrome 390 触控模拟实测焦点 默认 → 验收画像 → 退出当前账号 → 默认，Esc 关闭后焦点回到 `account-btn`；测试后遗留的临时画像已删除。

- **登录态 API 默认 no-store。** 在 `requireAuth`、`optionalAuth` 和双密钥认证成功后统一写 `Cache-Control: private, no-store`，覆盖 `/api/me`、评论、表情、首页流、通知、私信、后台等所有个性化接口；公开静态内容和无登录请求保持原缓存策略。e2e 断言 `/api/me` 带 no-store，curl 抽查评论、表情和登录态首页流均为 `private, no-store`。

- **登录与恢复接口 no-store。** `/api/auth/*`（注册、登录、邮箱验证、找回/重置密码）、`/api/setup` 统一加 `noStore` 中间件返回 `Cache-Control: private, no-store`，避免包含令牌的响应被浏览器或中间缓存保存；e2e 断言登录响应带 no-store。

- **缓存与压缩改动后全路由回归。** Chrome 在 1440 和 390 视口复查历史、收藏、点赞、通知、发布页、文字稿发布、稿件数据、后台、全站设置、排行 10 个路由，均无横向溢出、无 4xx/5xx 响应、无控制台错误；登录态 API 的 `no-store` 与静态/API gzip 未影响页面读取和交互。

- **发布页非法链接提示 Chrome 走查。** 在 `/publish` 输入 `not-a-valid-url` 点击解析，`/api/videos/parse` 返回 400，页面就地显示“这个链接不允许解析，换一条公开的源链接”，表单保留输入内容，没有跳页或错误遮罩；控制台仅记录预期的 400 请求。

- **登录表单 Chrome 走查。** 手机 390 视口打开登录页，输入错误密码后停留 `/login` 并显示“账号名或密码不正确”（后端仍返回统一 `unauthorized`，不区分失败原因），换成正确密码后按表单登录进入首页，标题为“首页 · 临时预览站”，本机保存 1 个会话，底部导航为首页/排行/投稿/私信/我的，控制台无错误。

- **B 站源评论 Chrome 走查。** 打开 `/v/4` 后“源评论（B 站）”区域正常出现，展示 3 条源评论和“来自源平台公开接口”说明，弹幕输入框存在，页面无横向溢出；本机源弹幕接口返回 502 时前端静默降级不影响本平台评论区。视频流首次请求遇到 503 会按既有刷新状态机重试。

- **全路由可访问名称复扫。** Chrome 登录态复扫 18 条路由（含 `/about`、`/messages/2275`、`/u/2275`、发布与后台页），未命名字段、未命名按钮/链接、重复 ID 均为 0。

- **账号与邮箱校验文案中文化。** 注册、改邮箱、找回/重置密码等流程直接展示后端 `Invalid` 错误；把 `auth.ValidUsername/ValidPassword/ValidEmail` 和 `accounts/account_tokens` 里的常见校验文案改成中文（如“账号名长度需为 2 到 24 个字符”“这个邮箱已经注册过了”“重置链接无效或已过期”），错误码和状态码不变。curl 注册非法参数已返回中文提示，Go 测试通过。

- **举报测试在共享预览库可独立运行。** `TestReportsFlow` 和 `TestAdminReportTargetContext` 原来假设全库待处理/已处理举报只有测试自己创建的 1/4 条，本地预览库残留手工举报时就会失败。现在先记录基线数量，再按举报人 UID 和目标 ID 找测试记录并断言增量；实测先插入一条库内已有待处理举报再跑两个测试仍通过。顺手清理了预览库残留的测试举报并修复 `docs/todo.md` 中合并错行的可访问名称/标签页条目。

- **互动与社交校验文案中文化。** 评论与回复、弹幕、私信、举报、关注、分组、收藏、观看进度、表情、画像、API Key 和城市字段的后端校验文案原来是英文，直接显示在中文前端错误条里；现已逐项改成中文（如“评论需为 1 到 1000 个字符”“不能关注自己”“举报对象只能是稿件、评论、弹幕或用户”），错误码和状态码不变。curl 实测空评论、关注自己、非法举报类型均返回 400 和对应中文提示，Go 测试通过。

- **投稿、空间、后台与触发规则校验文案中文化。** 文字稿/图文稿字段、空间资料和自定义 CSS 沙盒规则、源链接解析与备用源、触发规则名称/条件/动作配置、后台设置项和批量操作、站点名称等后端错误已从英文改为中文（如“请填写标题”“自定义 CSS 不能引用外部样式表”“请填写源链接”），错误码和状态码保持不变。curl 实测空标题、空源链接、外链 CSS 均返回 400 和对应中文提示，Go 测试通过。

- **API 路由层常见错误文案中文化。** `internal/api` 里直接返回的未登录、无权限、服务器错误、内容不存在、请求体不是有效 JSON、各资源 ID 无效、画像不存在、邮箱未验证、API/通用限流、源地址不允许、源站/HLS/源评论/源弹幕读取失败等 57 处静态错误文案改为中文，错误码、状态码和后端日志保持不变。curl 实测非法 JSON、错误登录、非法稿件 ID、未知路由分别返回对应中文提示；Go 测试通过。

- **播放器控件中文化。** Video.js React 播放器默认只有英文 builtin 文案，Chrome 走查 `/v/1` 和 `/v/4` 发现播放、静音、时间、定位、设置、投屏、画中画、全屏按钮的无障碍名称和提示都是英文。现在 `Player` 引入 `@videojs/react/i18n/locales/zh-CN/register` 并用 `I18nProvider locale="zh-CN"` 包住直链与 DASH 的 `VideoPlayer`，全屏切换时手动同步的 `aria-label` 也改为“全屏/退出全屏”。Chrome 实测 `${/v/1,/v/4}` 控件标签全部中文，设置菜单显示“速度 1×”，点击全屏后全屏元素是 `.hili-player`、标签变为“退出全屏”，退出后回到“全屏”，控制台无错误。

- **阅读后未读角标立即同步。** 打开私信或标记通知已读后，页面自身未读数会清零，但侧栏通知/私信角标要等窗口重新聚焦或 60 秒轮询才更新；路由切换时 Shell 的未读请求也可能早于对话标记已读而拿到旧值。新增 `lib/unread.ts` 的全局 `UNREAD_REFRESH_EVENT`，Shell 监听后重新拉取未读，Messages 加载会话列表后、Notifications 单条已读和全部已读成功后派发事件。Chrome 实测初始侧栏通知和私信角标均为 1，打开 `/messages/2` 后私信角标消失、通知角标保持 1，再到 `/notifications` 点“全部已读”后通知角标消失且未读行清零，控制台无错误；测试用的临时会话和通知已清理。

- **收藏/点赞页 URL 与页签不同步。** `Library` 原来只在首次挂载时从 `?kind=like` 初始化本地 state，之后仅查询参数变化不会更新页签：在 `/library?kind=like` 通过账号菜单点“我的收藏”跳到 `/library`，页面仍停在点赞；点页签也不会改地址，后退无法回到上一个页签。现在页签直接从 `useSearchParams` 读取，切换时写回 URL。Chrome 实测直达 `?kind=like` 标题/页面/高亮均为点赞，点账号菜单“我的收藏”变为收藏，点“点赞”地址变回 `?kind=like`，浏览器后退回到 `/library` 并显示收藏，控制台和网络无异常。

- **手机搜索栏关闭按钮没有名称且焦点丢失。** 在 390 触控模拟下打开手机搜索栏，关闭 X 按钮没有 `aria-label`，且按 Esc 或点关闭后焦点随输入框一起消失。现在关闭按钮补“关闭搜索”，搜索按钮补 `aria-expanded` 和 `aria-controls`，Esc/关闭按钮统一关闭并把焦点还给搜索按钮。Chrome 实测打开时 `aria-expanded=true`、焦点在搜索输入框，Esc 与点击关闭后均回到 `icon-btn mobile-search-btn` 且 `aria-expanded=false`，展开搜索、输入查询、账号菜单和快捷键弹窗状态扫描均无未命名控件。

- **排行页半衰期写死 7 天。** 后台可以修改 `heat_half_life_days`，但 `/api/rank` 没返回当前值，排行页右上角一直显示“7 天半衰期”。`RankBoards` 现在返回并缓存实际半衰期，接口响应增加 `half_life_days`，前端按接口值显示。实测把预览库半衰期临时改为 10 并重启服务后，`/api/rank` 返回 `half_life_days: 10`，Chrome 打开 `/rank` 显示“10 天半衰期”，无横向溢出和控制台错误；之后已恢复为 7 并确认接口回到 7。Go 测试断言半衰期为正数。

- **分页列表切换画像后残留旧页数据。** History、Library、Notifications 的分页页号存在本地 state；停在第 2 页时从账号菜单切换画像，请求会用旧页号去拉新画像并把结果追加到旧列表，Library 还会保留旧画像的分组筛选。现在三者监听账号 UID/画像变化回到第 1 页并清空旧列表，Library 额外重置分组为“全部”。Chrome 用临时画像和路由拦截实测：默认画像加载 24 条后点“加载更多”得到 30 条，切到临时画像后只显示新画像第 1 页的 1 条、总数 1，不再残留旧内容；临时画像已删除。

- **播放页保存弹幕设置会重载播放器。** Watch 的详情、评论、观看者、表情请求原来依赖整个 `current` 对象；保存弹幕开关/透明度等设置后 `setAccount` 更新会话对象，触发详情重新请求、`loading` 分支卸载播放器并重新起播。现在详情只依赖稿件 ID、账号 UID 和账号初始清晰度，评论/观看者/表情依赖 token 与画像，播放进度上报只依赖 token；切稿件/画像时观看者先置空。Chrome 实测 `/v/1` 播放中切换弹幕开关后视频元素引用保持不变、进度从 0.14 秒继续前进到 1.78 秒，不再出现额外详情/评论/观看者请求，控制台无错误。

- **设置页保存一个开关会清掉其他未保存草稿。** Settings 原来用 `[current]` 监听整个账号对象，保存自动播放、弹幕开关等任何设置后 `setAccount` 都会重跑并重置账号名、邮箱、位置输入框。现在三项分别只在账号切换或对应字段变化时同步；账号切换还清理邮箱当前密码和错误提示。Chrome 实测在 `/settings` 填写未保存的账号名 `draft-name` 和邮箱 `draft@example.test`，切换自动播放开关保存（并恢复）后两个草稿仍保留，控制台无错误。

- **举报和评论回复输入框没有可访问名称。** 390 触控模拟下打开视频举报弹窗时，原因 textarea 只有 placeholder，没有 label 或 aria-label；评论回复 textarea 同样只有动态 placeholder。现在分别补“举报原因”和“回复内容”。Chrome 复扫举报弹窗、表情选择器、空间编辑弹窗和设置页均为 0 个未命名字段/控件；临时创建一条评论打开回复框确认 `aria-label="回复内容"`、自动聚焦正常，测试评论已删除。

- **登录回跳丢查询参数且被守卫覆盖。** App 的未登录跳转只拼 `location.pathname`，`/library?kind=like` 登录后会变成收藏页；同时登录成功后 `current` 更新先触发“已登录访问登录页回首页”的守卫，和 Login 的 `navigate(next)` 竞争，实测要求回 `/library?kind=like` 却落到 `/`。现在未登录跳转带完整 pathname+search+hash，已登录 Auth 守卫也读取 `next` 并用新增的 `safeNextPath` 校验（要求单斜杠开头、拒绝外部地址/`//`/反斜杠/控制字符）；Login 同样使用该函数。新增 `lib/next.test.ts` 覆盖正常回跳路径和恶意目标。Chrome 实测登录后正确回到 `/library?kind=like` 显示点赞，未登录观看页点登录保留 `t=2&comment=9`，已登录访问 `/login?next=/%5Cexample.test` 回落首页；单元测试 15 项全部通过。

- **投稿类型单选和数据范围页签缺键盘语义。** `/publish/post` 的类型选择有 `radiogroup/radio` 角色，但方向键不会切换且两个选项都在 Tab 顺序里；`/v/:id/stats` 的时间范围只有 `tablist` 外壳，按钮没有 `role="tab"` 和 `aria-selected`，键盘左右键无响应。现在类型单选支持方向键切换并移动焦点，未选中项退出 Tab 顺序；数据范围补完整 tab 语义和 `handleTabListKeys`。Chrome 390 实测在文字稿选项按 ArrowRight 切到图文稿、焦点跟随且封面输入出现；数据页 7 天按 ArrowRight 切到 30 天，标题变“近 30 天”，无报错。

- **后台修改站点名称后界面不更新。** AdminSettings 保存后只重新加载后台配置，Shell 和 `useDocumentTitle` 使用的 Session `site` 仍是旧值，明明页面文案说“保存后立即生效”却要手动刷新。现在保存成功后调用 `reloadSite()`。Chrome 实测在 `/admin/settings` 把站点名改为“临时预览站·测”保存，侧栏站名、页面标题和输入框立即变为新值；恢复原名保存后立即回到“临时预览站”，测试过程中控制台无错误。

- **空间排序失败/竞态状态不一致。** Space 点“最多播放”时先改选中状态再请求；如果接口失败，页签仍显示“最多播放”但列表仍是“最新”，之后“加载更多”还会用 views 排序拼接；快速从 views 切回 latest 时迟到的 views 响应也会覆盖列表。现在用递增请求号忽略过期响应，views 首次请求失败时恢复“最新”与原列表，切稿件/保存空间也会作废在途请求。Chrome 拦截 `/api/users/1/videos?sort=views` 模拟 503 后点“最多播放”，页签和列表仍为最新；再延迟 700ms 响应并在 100ms 后切回“最新”，迟到响应未覆盖；恢复正常后能显示 views 列表。

- **私信发送返回时可能写进另一个对话。** Messages 的 `submitMessage` 成功后直接对当前 `thread` 追加消息并清空输入；如果用户在请求返回前切换到另一个对话，会把上一个对话的消息气泡插到新对话，并清掉新对话的输入草稿。现在捕获发送目标 UID，只有当前 thread 的 `user.uid` 匹配时才追加，且只有当前路由 UID 仍是目标时才清空输入。Chrome 用延迟路由拦截实测：在 bob 对话发送后立即切到 carol 并输入草稿，等发送响应返回后 carol 页面没有 bob 消息，草稿仍保留，控制台无错误。

- **空间关注/粉丝列表切换页签竞态。** `loadMoreFollows` 没有校验当前页签，点“加载更多”后立刻切到另一个页签时，迟到的旧页签第 2 页会追加到新页签列表。现在关注/粉丝列表用递增请求号，页签/账号变化会作废旧分页请求。Chrome 用延迟路由拦截实测：关注页加载 30 人后点“加载更多”并立即切到粉丝页，释放延迟响应后粉丝页仍只有 1 人、没有旧关注用户，控制台无错误。
- **文档性能/无障碍说明校正。** 首页列表查询实际已用 `LEFT JOIN LATERAL video_local_stats(v.id)` 在同一条 SQL 内取统计，不是逐条应用层往返；无障碍走查更新为当前 18 条路由与新增交互状态。

- **播放页切稿件时旧响应可能写入新稿件。** 点赞/收藏/投币/转发、评论提交/列表刷新/删除/加载更多、备用源增删等请求都没有绑定目标稿件 ID；用户操作后快速切到相关推荐里的另一条稿件，迟到响应可能改到新稿件的统计、评论列表或备用源，评论加载更多还可能被连续点击重复追加。现在这些异步流程检查 `activeVideoID`，评论请求用递增请求号作废旧排序/旧稿件响应，切换稿件时清空评论并取消读取态，加载更多按钮在请求中禁用。Chrome 用延迟路由拦截实测：`/v/1` 第一页 20 条评论点“加载更多”后按钮变为“正在读取”且只发一次请求，切到“最热”后释放旧的第二页响应，页面只保留最热 1 条评论，没有旧分页追加，控制台无错误。

- **设置页快速双击开关发出重复旧值。** 全局设置开关原来等 PATCH 返回后才通过 `current` 更新，延迟期间连续点击会用同一个旧状态发送两次相同值，最终状态与点击次数不符。现在 `patchGlobal` 先写入本地 `pendingGlobal` 做乐观显示，并用队列串行发送合并后的改动；响应回来只清理未被新改动覆盖的 pending 项，失败时清空 pending、显示错误并调用 `refresh()` 回到服务端状态，切换账号时也清空 pending/队列。Chrome 用延迟路由拦截快速双击自动播放：请求依次为 `{"player_autoplay":false}`、`{"player_autoplay":true}`，同时在途请求最大为 1，中间乐观状态为关闭、最终为开启；模拟 503 时显示“测试保存失败”并保持原状态。

- **私信会话列表旧响应覆盖新状态。** `loadConversations` 会被首屏、打开对话、发送消息和未读刷新多次调用，原来没有请求顺序保护；打开对话/发送后较快的刷新结果可能被首屏较慢响应覆盖，显示旧最后消息和旧未读。现在用递增请求号只接受最新响应，错误消息也只由最新请求写入。Chrome 拦截实测：首屏 `/api/messages` 延迟 900ms 返回“old preview/未读1”，发送消息后刷新延迟 60ms 返回“new preview/未读0”，最终列表仍为“new preview”且无未读角标，控制台无错误。

- **空间关注/拉黑响应写入已切换的空间。** Space 的 `toggleFollow` 成功后直接 `setFollowing/setFollowers`，`blockUser` 成功后直接 `setBlocked(true)`；在关注请求未返回时切换到另一个用户的空间，旧响应会把新空间的粉丝数、关注按钮或拉黑状态改掉。现在用当前路由 UID 的 `activeSpaceUID` 守卫，仅在目标空间仍是当前空间时更新页面状态（黑名单账号数据仍正常更新到账号会话）。Chrome 延迟拦截实测：在 `/u/2` 点关注后 SPA 切到 `/u/1`，释放返回 `{following:true,followers:99}` 的旧响应，`/u/1` 仍显示 0 粉丝和“编辑空间”按钮，控制台无错误。

- **空间排序失败回滚丢分页。** 之前按 views 失败时把筛选恢复到最新，但会重置 `postPage` 并退回首 24 条；用户已加载多页时点一次失败排序会丢内容，之后“加载更多”重复拉第 2 页。现在记录切换前的页号，失败时只回滚排序和页号、不动已加载列表；重复点击当前排序直接忽略。Chrome 拦截实测：最新排序加载到 30 条后点“最多播放”遇 503，仍保留 30 条且页签为“最新”，再点“加载更多”请求 `latest:3` 得到 40 条，无控制台错误。

- **收藏/点赞查询同步补回归测试。** 新增 `web/src/pages/Library.test.tsx` 两项组件测试：初始 `/library?kind=like` 显示点赞且页签切换写回 `/library` 与 `/library?kind=like`；同一路由仅查询参数变化时标题和高亮页签同步切换。前端测试从 15 项增至 17 项。

## 仍然存在的风险

### 高

- **预览库不是安全验证环境。** PGlite 所有连接都是超级用户，RLS 被绕过。生产行为以 CI 的 Postgres 18 测试为准。
- **XSS 面剩 JWT 存储与样式边界。** Markdown 已在服务端渲染并过滤，空间自定义 CSS 已进 iframe 沙盒；JWT 仍在 localStorage，站点还允许内联样式，后续要评估收紧 CSP。
- **API Key 校验开销。** 每次调用两次 argon2id（约 100ms）。失败请求现在按 IP 计数，1 分钟 20 次失败后直接返回 429，不再进入 argon2，降低 CPU 消耗攻击面。
- **go-ytdlp 自动下载二进制。** go-ytdlp v1.6.1 固定 yt-dlp 2026.11.23 并默认校验下载文件；生产可设 `HILI_YTDLP_PATH` 指向预装二进制，完全跳过下载。

### 中

- **`profile_comments` 和 `danmaku` 对 `hili_app` 是公开读。** 这是产品要求（未登录能看），但应用层查询必须继续按 `video_id` 过滤，不能列出全表。
- **`accounts` 的 UPDATE 授权已收窄。** `hili_app` 只能更新账号名、密码哈希、设置、空间字段等列，`uid`、`is_admin`、`created_at` 不可改。
- **搜索还是 ILIKE。** 已按标题完全匹配、前缀、包含分层排序，但没有中文词典分词和 tsvector 排名；稿件量上来后要换。
- **无限流/分页上限。** 列表接口有 limit 上限 48；日志 100；评论 100。可以接受，但缺少基于游标的分页。
- **`WriteTimeout=0`。** 为了长视频流式传输关掉了写超时。慢客户端可以长期占连接，需要反向代理兜底。
- **解析预览缓存在内存里。** 10 分钟、账号绑定、一次性 token，单实例够用；多实例要换 Redis 或数据库。
- **依赖升级自动化。** 已有 `package-lock.json` 和 `npm ci`；新增 `.github/dependabot.yml`，每周检查 Go 模块、`web` npm 依赖和 GitHub Actions，minor/patch 分组减少 PR 噪音，主版本单独提 PR。CI 会继续跑 `govulncheck`、`npm audit`、测试和构建把关。

### 低

- **预览站用 PGlite 19.0。** 生产要求 PostgreSQL 16+，CI 用 18。版本差异不大，但不能把预览当兼容性证明。
- **背景值只允许颜色和 http/https 图片。** 渐变、base64、CSS 变量都不允许，避免样式注入。
- **评论只支持一层回复。** 二层回复直接拒绝；更深楼层需要改数据模型和展示方式，暂不做。
- **新表依赖 definer 函数读跨画像数据。** 通知、作者统计、评论点赞计数和关注列表都绕不开 RLS，读取必须带画像事务或走只返回计数的 definer 函数，否则结果会是 0。测试覆盖了两个画像和匿名读取。

## 性能观察

- 首屏 JS 约 299KB 原始 / 96KB gzip；Player 主 chunk 约 268KB / 76KB gzip；DASH 适配器和 dash.js 按需拆成约 876KB / 260KB gzip，只在 DASH 稿件的播放页加载；hls.js 拆成约 597KB / 186KB gzip，只在 HLS 播放时加载。
- 首页列表用 `LEFT JOIN LATERAL video_local_stats(v.id)` 在单条 SQL 内计算统计，已避免应用层 N+1 往返；但每行仍调用一次统计函数，稿件量很大时可改批量聚合或物化统计。
- 播放代理不缓冲响应体，关闭压缩，复用连接；Range 直通。
- 解析并发 5，总超时 20 秒，失败不重试。

## 无障碍与交互

- 主要按钮、开关、输入都有可见焦点环。
- 账号菜单支持 Esc 关闭、点击外部关闭。
- 播放器使用 Video.js 自带键盘控制。
- 文字对比度由 `npm run check:contrast` 在 CI 检查；Chrome 扫描 18 条主要路由及交互弹窗/搜索状态确认无未命名字段、未命名按钮/链接和重复 ID；弹窗有焦点循环，页面有跳转主内容链接和当前导航 `aria-current`。
- 屏幕阅读器完整走查仍可补；当前中文缺字体时截图显示方块是沙箱环境缺字体，不是页面问题。

## 每次合并前固定检查

- [ ] `gofmt`、`go vet`、`go test ./...`
- [ ] `tsc --noEmit`
- [ ] `npm run build`（CI）
- [ ] 迁移在 CI Postgres 上跑通
- [ ] RLS 测试通过
- [ ] 新增写接口有审计日志
- [ ] 新增外部 URL 有协议/内网校验
- [ ] 新增用户可见字符串没有“请进行相关操作”这类腔调
