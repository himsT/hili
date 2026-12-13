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
- **CSP。** 页面响应加 `default-src 'self'`，脚本只允许同源，图片/媒体放行外链，style 允许内联，worker 允许 blob。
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

## 仍然存在的风险

### 高

- **预览库不是安全验证环境。** PGlite 所有连接都是超级用户，RLS 被绕过。生产行为以 CI 的 Postgres 18 测试为准。
- **XSS 面剩 JWT 存储与样式边界。** Markdown 已在服务端渲染并过滤，空间自定义 CSS 已进 iframe 沙盒；JWT 仍在 localStorage，站点还允许内联样式，后续要评估收紧 CSP。
- **API Key 校验开销。** 每次调用两次 argon2id（约 100ms）。失败请求没有单独的 IP 限流，存在 CPU 消耗攻击面。
- **go-ytdlp 自动下载二进制。** 供应链风险。应固定版本与校验值，或在镜像里预装并禁用下载。

### 中

- **`profile_comments` 和 `danmaku` 对 `hili_app` 是公开读。** 这是产品要求（未登录能看），但应用层查询必须继续按 `video_id` 过滤，不能列出全表。
- **`accounts` 的 UPDATE 授权是整表。** 代码只改固定列，但数据库层没有列级限制。后续可拆成列级 GRANT 或只走函数。
- **搜索是 ILIKE。** 中文可用，但没有相关度排序，也没有 tsvector 排名。稿件量上来后要换。
- **无限流/分页上限。** 列表接口有 limit 上限 48；日志 100；评论 100。可以接受，但缺少基于游标的分页。
- **`WriteTimeout=0`。** 为了长视频流式传输关掉了写超时。慢客户端可以长期占连接，需要反向代理兜底。
- **解析预览缓存在内存里。** 10 分钟、账号绑定、一次性 token，单实例够用；多实例要换 Redis 或数据库。
- **没有 `package-lock.json`。** CI 用 `npm install`，依赖版本可能漂移。首次能稳定生成锁文件后应提交并改 `npm ci`。
- **没有 API 层端到端测试。** 现在有服务层数据库测试和 RLS 测试，但路由、鉴权、状态码没有覆盖。

### 低

- **预览站用 PGlite 19.0。** 生产要求 PostgreSQL 16+，CI 用 18。版本差异不大，但不能把预览当兼容性证明。
- **背景值只允许颜色和 http/https 图片。** 渐变、base64、CSS 变量都不允许，避免样式注入。
- **没有评论点赞、回复、热度排序。** 数据表有 `parent_id`，接口还没用。
- **关注/粉丝列表没有分页。** 接口支持 `page` 与 `page_size`，前端只取第一页 30 条，超出部分显示剩余数量。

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
