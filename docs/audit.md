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

- **全屏弹幕。** 播放器加了容器全屏按钮，Canvas 和视频一起进入 `.hili-player`，弹幕层不会被全屏裁掉。Video.js 皮肤自带的全屏按钮行为还没在真实视频上实测。

- **空间拉黑复用账号黑名单。** 拉黑按钮把账号名追加到 `blacklist_users`，不新建关系表；首页、搜索和评论立即过滤，空间页本身仍可访问，方便撤销。举报入口还没做。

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

- **Manifest 只有 SVG 图标。** `/manifest.webmanifest` 读站名，`start_url` 和 `scope` 都是 `/`；图标只有 favicon.svg，部分 Android 启动器更偏好 192/512 PNG，后续可补。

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

- **次要文字对比度不足。** `--ink-3` 在白底只有 3.29:1，`--ink-4` 只有 1.97:1，12px 元信息和小图标看不清；主色 `--accent` 白字只有 3.91:1。调整为 `ink-2 #4d4d55`、`ink-3 #5a5a63`、`ink-4 #6e6e78`、`accent #cf3035`，在白底、`bg-soft`、`bg-inset` 上都达到 4.5:1。新增 `web/scripts/check-contrast.mjs` 进 CI，改色值低于标准会失败。播放器皮肤与白色页面的边界还没做像素级检查。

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

- **IP 属地自动识别。** 新增可选 `geoip.db_path` / `HILI_GEOIP_DB` 指向 MaxMind GeoLite2 City mmdb；登录时查国家/省/市写入 `accounts.ip_location`（迁移 0031），空间页展示“IP 属地”。未配置数据库或查不到时保持为空，不影响手动城市。测试用假定位器验证登录和空间返回；本地没有 mmdb，真实查库效果待部署验证。

- **评论列表虚拟化。** 评论项加 `content-visibility: auto` 与 `contain-intrinsic-size: auto 120px`，超过一屏的评论由浏览器跳过布局和绘制，避免 200 条以上 DOM 全部参与渲染；不引入 JS 窗口计算，滚动条和回复表单不会因为估算高度而跳动。

- **视觉回归脚本。** 新增 `web/scripts/visual-check.mjs`（`npm run visual`），通过 WebDriver 依次打开首页、播放页、空间页（登录后加设置和私信），在 1440×1000、1024×768、390×844 截图并检查 `scrollWidth > clientWidth`；输出 PNG 和 `report.json`。需要本机有 WebDriver（如 WebKitWebDriver），不进 CI；本机预览库当前不稳定，完整基线还没生成。

- **视觉走查实测。** 用 `npm run visual` 对最新构建跑过：1440、1024 和 437（WebKit 最小窗口宽度，代表 390 档）各 5 个页面，共 15 张截图，`scrollWidth` 全部等于 `clientWidth`，无横向溢出；登录态覆盖设置页和私信页。截图和 `report.json` 在 `/tmp/hili-shots`，真实 390px 设备还需一次实测。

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
- **依赖升级没有自动化。** 已有 `package-lock.json` 和 `npm ci`，但没有 Dependabot 或定期升级任务。

### 低

- **预览站用 PGlite 19.0。** 生产要求 PostgreSQL 16+，CI 用 18。版本差异不大，但不能把预览当兼容性证明。
- **背景值只允许颜色和 http/https 图片。** 渐变、base64、CSS 变量都不允许，避免样式注入。
- **评论只支持一层回复。** 二层回复直接拒绝；更深楼层需要改数据模型和展示方式，暂不做。
- **新表依赖 definer 函数读跨画像数据。** 通知、作者统计、评论点赞计数和关注列表都绕不开 RLS，读取必须带画像事务或走只返回计数的 definer 函数，否则结果会是 0。测试覆盖了两个画像和匿名读取。

## 性能观察

- 首屏 JS 约 337KB 原始大小，gzip 后约 100KB 左右；播放器单独拆成约 1.1MB 的懒加载 chunk。
- 首页列表对每条稿件调用一次 `video_local_stats`，属于 N+1。稿件量上千后要改成批量聚合或物化统计。
- 播放代理不缓冲响应体，关闭压缩，复用连接；Range 直通。
- 解析并发 5，总超时 20 秒，失败不重试。

## 无障碍与交互

- 主要按钮、开关、输入都有可见焦点环。
- 账号菜单支持 Esc 关闭、点击外部关闭。
- 播放器使用 Video.js 自带键盘控制。
- 还没做完整的屏幕阅读器走查和对比度自动检测。
- 已用 WebKitGTK 在 1440×900 下实际截图首页与播放页；中文缺字体时显示方块是沙箱环境问题，不是页面问题。

## 每次合并前固定检查

- [ ] `gofmt`、`go vet`、`go test ./...`
- [ ] `tsc --noEmit`
- [ ] `npm run build`（CI）
- [ ] 迁移在 CI Postgres 上跑通
- [ ] RLS 测试通过
- [ ] 新增写接口有审计日志
- [ ] 新增外部 URL 有协议/内网校验
- [ ] 新增用户可见字符串没有“请进行相关操作”这类腔调
