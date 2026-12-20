# 审计记录

记录每一轮真正查过的东西，不写口号。状态分为“已修”“待办”“接受的风险”。

## 第十轮搜索检索补强

- **`videos.search_vec` 和 pg_trgm 索引一直存在，但搜索查询只用 ILIKE，未使用全文检索。** `publicVideos` 现在把查询标点规范成空格后传给 `plainto_tsquery('simple')`，在保持 ILIKE 分层排序的同时增加 `search_vec @@ query` 召回，并用 `ts_rank_cd` 作为同层排序。`normalizeSearchTSQuery` 把 `-`、`_`、`%` 等标点统一成空格，既避免 tsquery 语法问题，也让 “go-lang” 能匹配 “go lang” 这类 token 标题；`TestSearchTokenFallback` 覆盖该路径，既有 `TestSearchOrderAndPaging` 的字面 `%`/`_` 用例继续通过。
- **搜索索引覆盖不全。** 新增迁移 `0036_search_indexes`，给 `description` 和 `author_name` 补 GIN trigram 索引，和已有标题 trigram、`search_vec` GIN 一起服务字面包含和 token 召回；CI 在创建 `pg_trgm` 后应用迁移验证。
- **文档更新。** 架构取舍、审计风险从“还没切到全文检索”改为“ILIKE 分层 + tsvector token 召回 + trigram 索引”，并保留中文分词词典仍可后续替换的说明。

第十轮验证：`gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'`（本机 PGlite 跳过 RLS，CI Postgres 18 覆盖）通过；前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建与全量 Vitest（34 文件 132 项）通过；Chrome 安全脚本、速度设置移动端回归通过；本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。残余风险与阻塞：中文没有分词词典时全文召回仍偏字面；外部 Gorse 未接入；B 站登录 Cookie 高清晰度、真实触屏手机横屏锁定仍需真实账号/设备验收。

## 第九轮运维与边界加固

- **`WriteTimeout=0` 时慢客户端可以长期占用连接。** 全局 `WriteTimeout` 改为 90 秒；新增 `allowLongStreamWrite`，只有 `/api/stream/*` 和 `/api/manifest/*` 通过 `http.ResponseController` 清除本次请求的写期限，长视频和清单继续流式传输，其余接口恢复有限写超时。`TestLongStreamPathDetection` 覆盖路径判定和测试环境不支持期限时的安全降级。
- **后台管理接口没有账号级写限流，审计导出和清理这类昂贵操作可被循环触发。** 后台路由组统一挂 `admin-write` 60 次/分钟兜底；审计导出单独 10 次/分钟，审计清理单独 5 次/分钟。e2e 把测试账号提升为管理员后验证清理第 6 次、导出第 11 次返回 429，前序请求正常。
- **CORS 只对允许的来源写 `Vary: Origin`，被拒绝来源的响应没有声明缓存键。** `cors` 现在只要请求带 `Origin` 就先合并 `Vary: Origin` 再决定是否放行；`TestCORSVariesOnDisallowedOrigin` 覆盖允许和拒绝两种响应。
- **公开 v1 列表没有标签筛选，和站内 `/api/videos` 不一致。** `/api/v1/public/videos` 增加 `tag` 参数，复用同一套规范化与筛选逻辑，非法标签返回 400；e2e 覆盖带标签公开列表和非法标签。
- **复核未改动基线。** RLS/App 池、JSON 校验、限流、缓存头、媒体代理、SSRF/e guardProxy、HLS 签名、日志脱敏、标签写入校验全部回归；本轮无新表、无安全底线变更。

第九轮验证：`gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'`（本机 PGlite 跳过 RLS，CI Postgres 18 覆盖）通过；前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建与全量 Vitest（34 文件 132 项）通过；Chrome 安全脚本、速度设置移动端回归通过；curl 验证 `Origin` 请求返回 `Vary: Origin, Accept-Encoding`、`/api/stream/1/720p/video` 在 90 秒写超时下正常返回；本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。残余风险与阻塞：外部 Gorse 未接入；搜索仍用 ILIKE/分层排序，中文全文检索需要词典扩展；B 站登录 Cookie 高清晰度、真实触屏手机横屏锁定仍需真实账号/设备验收。

## 第八轮内容标签与收尾

- **首页已知限制“标签分类需要扩展数据模型，暂未做”一直保留，稿件没有标签字段，搜索/筛选只能按内容类型。** 新增迁移 `0035_video_tags`（`videos.tags TEXT[] NOT NULL DEFAULT '{}'` 加 GIN 索引）；`normalizeTags` 统一转小写、去重、去掉开头 `#`，每个 1 到 24 字、最多 10 个，拒绝空白和控制字符；视频发布、文字/图文发布、文字/图文编辑、视频信息编辑都接入标签，本地草稿同步保存恢复。
- **标签没有公开读取和筛选入口。** `GET /api/videos` 增加 `tag` 参数，非法标签返回 `400 invalid_tag`；新增 `GET /api/tags?limit=20` 使用 GIN 索引统计公开稿件热门标签并缓存 30 秒；详情 `video.tags` 和播放页标签链接回到首页筛选。
- **首页筛选状态需要和 URL、其他筛选共存。** 内容类型圆片下新增热门标签圆片，点击写回 URL `?tag=`，再点取消；标题显示“标签 #xxx”；搜索清除保留当前标签；继续观看只在无标签筛选时请求；Home 测试覆盖标签圆片和请求参数。
- **验证与文档。** `TestNormalizeTags`、`TestVideoTagsFlow`、e2e 标签发布/筛选/非法参数/标签云覆盖正常、边界和异常；README、api、usage、design-notes、architecture、security、todo/audit 移除“标签分类未做”的过期说明。本轮无安全底线变更，标签在写入和筛选两侧都做同样规范化。

第八轮验证：`gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'`（本机 PGlite 跳过 RLS，CI Postgres 18 覆盖）通过；前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建与全量 Vitest（34 文件 132 项）通过；Chrome 安全脚本、速度设置移动端回归和标签脚本通过；本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。残余风险与阻塞：外部 Gorse 未接入；搜索仍用 ILIKE/分层排序，中文全文检索需要词典扩展；B 站登录 Cookie 高清晰度、真实触屏手机横屏锁定仍需真实账号/设备验收。

## 第七轮推荐服务专项

- **个性化只有“不感兴趣”负权重，点赞、收藏、投币、转发、观看和关注都没有进入排序，README 声称“基于本地互动”但实现只有降权。** 新增画像亲和度 CTE：最近 180 天的 `profile_events` 按收藏 8、点赞 6、投币 5、转发 4、评论 4、观看 1，14 天半衰期衰减，汇总作者（上限 30）、源平台（上限 20 乘 0.35）和内容类型（上限 20 乘 0.25）；关注作者 +10，站内热度按对数最多 +6，当前画像已看同稿 -6，再叠加原负权重。搜索先按相关度、匿名和空间按时间、关闭个性化按热度，各自保持原逻辑。
- **评论没有写 `profile_events`，无法成为推荐信号。** `AddCommentTo` 在同一事务补写 `comment` 事件；`video_local_stats` 仍从 `profile_comments` 计数，评论总数不变。新增推荐测试验证评论事件落库。
- **首页标题写“最新发布”，但登录个性化实际按权重排序，用户看不到推荐状态；相关推荐复用全局列表，没有稿件级相似度。** 首页标题改为登录个性化“为你推荐”、关闭个性化“热门”、匿名“最新发布”；新增 `GET /api/videos/:id/related?limit=4`，按同作者、同平台、同类型相似度叠加画像亲和度、关注、已看降权和负权重，排除当前稿件并套黑名单，匿名 10 秒公开缓存带 `Vary`、登录态 `private, no-store`；播放页改用该接口并在切稿时清空旧结果。
- **推荐隔离与边界。** 所有亲和度、关注、观看历史、负权重和黑名单读取都在画像 RLS 事务内；新增 `TestRecommendationSignalsAndRelated` 验证同一账号的另一个画像不受“喜欢 + 关注”影响，相关推荐排除当前稿件、同作者靠前、黑名单生效；e2e 覆盖匿名/登录缓存头、缺失 404 和非法 ID 400。审计确认无需新表或迁移，复用 `profile_events(profile_id, created_at)` 与现有索引。
- **决策。** 继续使用数据库内置推荐服务，不引入外部 Gorse 进程或独立推荐库；画像身份按 `profile_id` 设计，与 Gorse 的 `user_id` 对齐，后续接入时保持前端接口契约。外部 Gorse 仍列为可选后续方向。

第七轮验证：`gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'`（本机 PGlite 跳过 RLS，CI Postgres 18 覆盖）通过；前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建与全量 Vitest（34 文件 131 项）通过；Chrome 安全脚本、速度设置移动端回归和推荐脚本通过；本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。残余风险：外部 Gorse 未接入，当前推荐为单库 SQL 计算，稿件量很大时需要物化画像亲和度或引入外部推荐服务；B 站登录 Cookie 高清晰度、真实触屏手机横屏锁定仍需真实账号/设备验收。

## 第六轮收尾专项

- **原始规格的“粉丝分组”一直只有数据模型里的 `fan` 枚举，没有表和流程。** 新增 `fan_group_members`（按画像 RLS/FORCE，删除组时 `SET NULL`，删除账号/画像级联）和三个仅限当前画像的 definer 辅助函数；`Groups` 对 `fan` 返回仍有效粉丝计数，取关/禁用后的归属不会继续计数或暴露，重新关注后保留的原分组会恢复；新增 `/api/me/fan-groups`、`/api/me/fans/:uid/group`，非当前粉丝写入返回 400 并写 `fan.group` 审计。设置页和空间粉丝页签接入分组管理，`TestFanGroups`、扩展后的 `TestProfileIsolation`、e2e HTTP 流程和前端组件测试覆盖，Chrome 实测创建/分配/计数/归属一致。
- **手动分页处理存在超大整数溢出导致 500 或负 OFFSET 的风险。** 新增 `pageWindow` 统一解析 `page/page_size`，先回退非法值、再截断（page ≤ 1000、page_size 按接口上限）后计算偏移；logs/通知/评论/收藏/历史改用该辅助，公开 feed 夹紧 limit/offset，源评论返回规范化页号。`TestPageWindowClampsAndAvoidsOverflow` 和 e2e 极端参数请求覆盖。
- **部署侧缺少“解析层可整体关闭”的合规开关，合规文档中也有过期条目。** 新增 `site_settings.parsing_enabled`（迁移 0034，默认 true，缺失值也视为开启），后台可切换；关闭后解析、视频发布、已解析发布、备用源和直链刷新返回 403 `parsing_disabled`，解析失败统计不把策略拒绝记为源站失败；`/api/site` 暴露状态，发布页与播放页备用源区给出关闭提示并禁用入口；已发布内容正常播放。`docs/compliance.md` 修正许可证和域名黑名单的过期描述，补齐代码能力与部署人工项边界，`/about` 补充举报与 MIT 说明；README/api/usage/security/architecture 同步。
- **复核未改动基线。** App 池 RLS 事务、JSON 单值与 NUL 校验、限流与写总闸、CSP/Markdown/空间沙盒、媒体 MIME、netguard/guardProxy、HLS 签名、日志脱敏、令牌/API Key 生命周期全部回归；本轮新增数据库迁移和后台设置，未改已有数据模型字段。

第六轮验证：`gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'`（本机 PGlite 跳过 RLS，CI Postgres 18 覆盖）通过；前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建与全量 Vitest（34 文件 130 项）通过；Chrome 安全脚本、速度设置移动端回归及本轮粉丝分组/源解析开关实测通过；本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。残余风险与阻塞：B 站登录 Cookie 高清晰度、真实触屏手机横屏锁定仍需真实账号/设备验收；Gorse 与标签分类未接入；部署者仍需补充实际联系方式、投诉处理时限与备份恢复演练。

## 第五轮安全专项

- **gzip/CORS/接口各自覆盖 `Vary` 响应头，且评论/表情匿名响应缺少缓存分隔头。** 新增 `addVary` 合并去重，替换所有 `Vary` 写入点；评论与表情匿名响应设置 `public, max-age=10` 和 `Vary: Authorization, X-Profile-Id`，登录态仍 `private, no-store`。新增 `TestAddVaryCombinesValues`，e2e 验证匿名/登录缓存头和 Vary。
- **低值账号写接口没有统一兜底限流，可循环刷新设置、空间、分组、通知等写操作放大审计/数据库压力。** 新增 `accountWriteRateLimit`，读方法放行，非安全方法按账号 UID 300 次/分钟兜底，挂到发布/帖子/关注/互动/表情/评论/账号/私信/画像组，保留各接口更严格限额；`TestAccountWriteRateLimitSkipsReadsAndLimitsWrites` 覆盖。
- **并发修改用户名可能同时通过 7 天冷却。** `ChangeUsername` 读取 `username_changed_at` 时增加 `FOR UPDATE` 行锁，使同账号改名串行；既有账号改名测试通过。
- **外部源文本可能含 NUL，发布写入 PostgreSQL text 时会变成 500。** `source.clipSourceText` 清理 NUL，覆盖 yt-dlp/B 站标题、简介、作者、ID 等文本；`TestParseDumpStripsNULFromText` 覆盖。
- **复核未改动的安全基线。** RLS/App 池最小权限、请求校验、CSP/Markdown/空间沙盒、媒体 MIME、netguard/guardProxy、HLS 签名、限流与日志脱敏全部回归；本轮无数据库迁移或数据模型变更。

第五轮验证：`gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'`（本机 PGlite 跳过 RLS，CI Postgres 18 覆盖）通过；前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建与全量 Vitest（34 文件 126 项）通过；Chrome 安全/速度设置移动端回归通过；本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。残余风险：自建空间自定义 CSS 仍可让访客浏览器加载外部图片/字体（带 no-referrer/沙盒限制）；找回密码同步发信耗时有差异；API Key 管理不二次输密码；单实例内存限流；旧 HLS 签名链接失效。

## 第四轮安全专项

- **普通用户解析请求走了 Admin 连接池写 `parse_failures`，绕过账号级 RLS，违反最小权限。** `RecordParseFailure` 改为 `BeginAccountTx` + App 池写入，让 `parse_failures_own` 策略生效；`TestParseFailures` 增加失败行 `account_id` 校验。自检清单新增“普通请求只用 App 池”。
- **触发规则并发创建可同时读到 49 条绕过 50 条上限。** `CreateTriggerRule` 在事务内先锁当前画像行再计数，保证并发串行；既有触发上限/冷却/通知测试通过。
- **B 站评论响应可返回任意多条目，源缓存只限条目数不限字节。** `parseBiliReplies` 解析上限 200 条；`sourceCache` 新增 16MB 字节预算和超预算单值不进缓存，过期与最早过期淘汰同时扣减字节计数；新增 `TestParseBiliRepliesCapsOutput`、`TestSourceCacheRespectsByteBudget`。
- **JSON 字符串中的 NUL 会在 PostgreSQL text 写入时报错并变成 500，而不是输入校验错误。** `bind` 解码后递归检查结构体/映射/切片中的字符串，发现 NUL 返回 400 `invalid_body`；`TestBindRejectsNULInStrings` 覆盖。
- **CSV 导出只裁剪 ASCII 空白，Unicode 空白/BOM/控制字符后的公式前缀存在绕过空间。** `csvSafe` 使用 `unicode.IsSpace`/`IsControl`/`Cf`（含 BOM、NBSP、零宽字符）裁剪后判断 `= + - @ \t \r`；`TestCSVSafeEscapesUnicodePrefixes` 覆盖。
- **公共头像 URL 只在写入时校验，旧脏数据仍会出现在空间、关注列表、私信和通知。** 新增 `sanitizeAvatarURL` 在账号扫描、空间输出、关注列表、私信用户/会话、通知操作者处统一校验 http(s) 与长度，非法值清空；`TestSanitizeAvatarURL` 和既有集成测试通过。
- **活跃会话数量没有上限，可无限累积设备记录。** `insertSessionTx` 在插入后保留当前会话与最近 49 个未撤销会话，其余撤销；`TestDeviceSessions` 构造 60 个旧会话并验证登录后活跃数为 50 且新会话有效。
- **复核未改动的安全基线。** RLS 事务上下文、JSON 单值与 Content-Type 校验、CSP/Markdown/空间 iframe 沙盒、媒体 MIME 白名单、netguard/yt-dlp guardProxy、HLS 签名、限流、日志脱敏、令牌与 API Key 回收全部回归；本轮无数据库迁移或数据模型变更。

第四轮验证：`gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'`（本机 PGlite 跳过 RLS，CI Postgres 18 覆盖）通过；前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建与全量 Vitest（34 文件 126 项）通过；Chrome 安全/速度设置移动端回归通过；本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。残余风险：自建空间自定义 CSS 仍可让访客浏览器加载外部图片/字体（带 no-referrer/沙盒限制）；找回密码同步发信耗时有差异；API Key 管理不二次输密码；单实例内存限流；旧 HLS 签名链接失效。

## 第三轮安全专项

- **密码/邮箱变更与封禁后旧重置令牌仍有效，重置令牌也没有绑定邮箱。** 改邮箱清空账号未用验证/重置令牌，改密删除未用重置令牌，单个/批量封禁同时清空未用令牌；重置令牌在便宜预检查和消费事务都要求令牌邮箱与账号当前邮箱（大小写不敏感）一致且账号启用。`TestEmailVerificationAndPasswordReset` 覆盖改邮箱/改密作废旧令牌、邮箱不匹配拒绝；`TestAdminManageFlow` 覆盖批量封禁清空令牌。
- **触发规则无数量和写入限流，CEL 评估每次重建程序且无成本上限，可被用来放大互动负载。** 每画像上限 50 条，触发规则写接口按账号 30 次/分钟共用限流，`env.Program(ast, cel.CostLimit(10000))`；`TestTriggerRules` 增加超限拒绝用例，既有触发/冷却/通知流程通过。
- **视频转私有或删除后，历史通知仍泄露标题、封面与稿件 ID。** `NotificationsFiltered` 左连视频补 `deleted_at IS NULL AND visibility='public' AND (publish_at IS NULL OR publish_at <= now())`，`TestNotificationsFlow` 验证私有后通知仍保留但 `video` 为空。
- **备用源添加先外部解析后鉴权，非所有者也能触发解析资源消耗。** `AddAlternateSource` 解析前先只读校验 `uploader_uid`、`content_type='video'` 和未删除，非所有者直接 404，事务内写入前复核；`TestAlternateSources` 断言非所有者不增加解析器调用次数。
- **公开搜索和来源 URL 缺少长度边界。** `clipSearchQuery` 在公开 feed、搜索建议、收藏搜索统一截断到 100 字符；`ValidateSourceURL` 拒绝超过 4096 字节的来源 URL。新增 `TestClipSearchQuery`、`TestValidateSourceURLRejectsOversized`。
- **关注、观看进度、表情创建可被循环刷写产生通知/审计/DB 压力。** 分别补 30/120/30 次/分钟账号级限流，沿用有上限的滑动窗口实现；既有账号限流隔离单测和全部交互/消息/通知集成流程回归通过。
- **调试模式 `baseURL` 直接采用请求 Host，静态资源 manifest 路径只检查 `..`/引号。** `validRequestHost` 校验 Host 为合法 authority，非法值回退 `localhost`；`safeAssetURL` 拒绝 `//`、反斜杠、冒号、查询片段、空白和控制字符。`TestBaseURLRejectsMalformedHostFallback`、`TestSafeAssetURLRejectsAmbiguousPaths` 覆盖。
- **B 站 curl 兜底 `cmd.Output()` 无上限缓冲响应，Go 回落也未检查 8MB 截断。** 新增 `runCurlLimited`（`StdoutPipe` + `LimitReader(max+1)`，超限取消并 kill）和 `readLimited`，`biliGet`/`biliRaw` 两路都使用 8MB 上限；`TestBilibiliResponseReadersRejectOversizedOutput` 覆盖正常、超限 curl、超限 body。
- **视频编辑草稿直接返回旧 `cover_url`/`source_cover_url`。** `VideoDraft` 和 `UpdateVideoMeta` 返回前统一过滤旧 URL，非法值清空；`TestVideoMetaFlow` 写入 `javascript:` 源封面验证草稿不返回。
- **复核未改动的安全基线。** 无 Cookie + JSON 单值请求防 CSRF、CSP/安全响应头、Markdown 过滤、空间 iframe sandbox/样式清洗、媒体 MIME 白名单、netguard + yt-dlp guardProxy、HLS 签名规范化、密码重置/API Key/退出会话回收、日志脱敏与全局限流均回归通过；本轮无数据库迁移或数据模型变更。

第三轮验证：`gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'`（本机 PGlite 跳过 RLS，CI Postgres 18 覆盖）通过；前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建与全量 Vitest（34 文件 126 项）通过；Chrome 安全/速度设置移动端回归通过；本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。残余风险：自建空间自定义 CSS 仍可让访客浏览器加载外部图片/字体（带 no-referrer/沙盒限制）；找回密码同步发信耗时有差异；API Key 管理不二次输密码；单实例内存限流；旧 HLS 签名链接失效。

## 第二轮安全专项

- **日志可被控制字符/请求 ID 注入。** `URL.Path` 百分号解码后的换行会直接写进访问日志，`X-Request-Id` 原样回显/写日志。`safeLogPath` 现在把控制字符替换为 `?` 并限制长度，`safeRequestID` 只接受 1–64 位字母数字和 `.` `_` `-`，否则生成 UUID；`TestRequestIDAndAccessLogSanitizeControlChars` 覆盖 `/boom%0Aforged` 和恶意请求 ID。
- **审计日志 IP 直接 `::inet` 转换会让异常转发值拖垮业务事务。** 新增 `normalizeAuditIP`，`LogTx`/`LogAdmin`/建站/后台设置统一校验 IP，非法值写 NULL；`TestNormalizeAuditIP` 覆盖。
- **`bind` 允许 JSON 尾随第二个值或垃圾。** 解码第一个值后继续检查必须 EOF，否则 400 `invalid_body`；`TestBindRejectsTrailingJSONValues` 覆盖。
- **密码重置/建站存在 argon2 CPU 放大和令牌生命周期问题。** `ResetPassword` 先便宜检查令牌及账号启用状态再哈希，事务内消费令牌并检查账号 UPDATE 返回行；禁用账号尝试不消耗令牌；`storeToken` 签发新令牌时作废旧未用令牌；`ForgotPassword` 发信失败只记日志、清理该令牌并统一返回成功；`CompleteSetup` 先查建站状态，已完成站点直接 409 不哈希。`TestEmailVerificationAndPasswordReset` 覆盖重发作废旧令牌、SMTP 失败无残留令牌、禁用账号拒绝且重启用后令牌仍有效；e2e 覆盖重复 setup 409。
- **高成本接口和外部源接口缺少限流，源缓存可无限增长。** API Key 签发/备用源解析/正文预览补账号限流，源评论/源弹幕补 IP 60/分钟，账号 API 补 120/分钟/账号；`sourceCache` 严格上限 256 并按最早过期淘汰；错账号提交解析 token 返回 forbidden 且不消耗原 token。新增 `TestSourceCacheIsStrictlyBounded`、`TestParseCacheWrongAccountDoesNotConsumeToken`，既有 `accountRateLimit` 单测覆盖限额隔离。
- **评论删除只靠 RLS，点赞/举报可对非公开稿件评论操作。** `DeleteComment` 增加显式 `profile_id`；`ToggleCommentLike` 和举报视频/评论/弹幕都要求所属稿件公开、未删除且已过发布时间；`TestCommentThreadsAndLikes` 覆盖跨画像删除 404、私有稿件评论无法点赞和举报。
- **旧空间设置和外部元数据 URL 可能绕过新校验。** 新增 `sanitizeSpaceSettings` 在账号扫描、空间 API、空间更新合并前清洗，丢弃未知键、非法背景和非法 CSS；背景正则收紧禁止 `;` `{}` 反斜杠；`backgroundStyle` 前端再校验；OG image 和 `PublicVideo` 的 cover/source_cover、备用源 URL 统一走 `SafeExternalURL`。`TestSanitizeSpaceSettingsDropsInvalidLegacyValues` 与 `spaceThemes.test.ts` 覆盖。
- **HLS 签名存在分隔符歧义和超大 payload/清单边界。** 签名改为每个字段长度前缀编码，避免清晰度或 URL 含 `|` 造成碰撞；限制 payload 4096 字节/签名 128 字符，清单读取最多 4MB 且超限拒绝，无法解析为允许 http(s) 且不超长的 URI 从清单移除，避免原生 HLS 播放器绕过代理直连源地址。旧签名链接失效，由新清单重新签发。新增 HLS 单测覆盖碰撞、超长 payload 和非法 URI 清理。
- **外部源元数据字段缺少长度/控制字符边界，网络特殊段有遗漏。** yt-dlp 清晰度标签、codec、B 站 init/index range、HTTP 头值统一裁剪并去掉控制字符；`ResolveBilibiliWithCookie` 入口校验 B 站域名；B 站弹幕时间拒绝 NaN/Inf/超过 24h；`netguard` 增补 `fec0::/10`、`2001:20::/28`、`3fff::/20`。对应 `source`/`netguard`/`media` 单测通过。
- **配置/响应头默认不够严。** `config.Validate` 校验 CORS origin 形态、release 非空 `base_url`、Token TTL 与解析超时/并发范围；HTTPS/TLS 请求补 HSTS 和 `X-Permitted-Cross-Domain-Policies: none`；`TestConfigSecurityDefaults` 和 `TestSecurityHeadersAddsHSTSOnlyForHTTPS` 覆盖。
- **其它越权/异常输入边界。** JWT 超过 4096 字符拒绝；argon2 PHC 参数读取校验范围；超长 API Key 直接拒绝；管理员封禁同时撤销账号会话；备用源删除的 `LIKE` 模式转义通配符（平台名 `%` 不会误删其他源流）；解析失败 host 小写并限长。对应 auth/app 单测和 `TestAlternateSources` 通过。
- **CSRF/内容类型与既有基线复核。** 所有写接口仅收 `application/json`（含参数和 `+json`）、限制 64KB、拒绝未知字段与尾随 JSON；无 Cookie 会话取消传统 CSRF，但保留 JSON 头作为纵深防御。CSP、Markdown 过滤、空间 iframe sandbox、媒体 MIME 白名单、SSRF netguard/yt-dlp guardProxy、日志脱敏、HLS 签名、API Key 只显示一次等原有测试全部回归通过。

第二轮验证：`gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'`（本机 PGlite 跳过 RLS，CI Postgres 18 覆盖）通过；前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建、全量 `vitest run --maxWorkers=2`（34 文件 126 项）通过；Chrome 安全脚本（415 内容类型拒绝、伪造 XFF 无法绕过第 4 次 429、重置链接日志无 token、退出后旧令牌 401、无页面错误）和速度/设置/移动端回归全部通过；curl 验证恶意请求 ID 生成 UUID、`%0A` 路径日志单行、尾随 JSON 返回 400；本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。残余风险：忘记密码同步发信耗时仍可能受邮件服务器影响；API Key 管理不要求再次输密码；旧 HLS 签名链接失效；单实例内存限流。

## 这一轮修掉

- **（安全）Gin 默认信任任意反向代理头，攻击者伪造 `X-Forwarded-For` 可绕过登录/公开接口/API Key 失败限流并污染审计与会话 IP。** 新增 `server.trusted_proxies` / `HILI_TRUSTED_PROXIES` 配置，默认 `SetTrustedProxies(nil)` 完全不信任转发头，仅显式配置的 IP/CIDR 才解析 `X-Forwarded-For`/`X-Real-IP`；非法配置启动时记录日志并安全回退为空；`config.Validate` 同时校验 `base_url` 必须为无凭据/查询/片段的 http(s) URL，并禁止 `release` 模式使用会把重置/验证链接写进日志的 `mail.mode=log`。`config_test.go` 覆盖配置/env 校验；`security_http_test.go` 覆盖伪造头无效、受信代理生效以及伪造不同 XFF 仍触发同一 IP 限流 429。
- **（安全）Gin 默认访问日志记录完整查询串，`/verify-email?token=`、`/reset-password?token=` 和搜索词会进入服务日志；Gin Recovery 也会 dump 请求头/查询。** 新增 `logging.go`：`accessLog` 只记录时间、状态码、耗时、客户端 IP、方法、截断路径（不带查询串）和请求 ID；`recoverPanics` 只记录方法/路径/panic/堆栈并返回统一 500，不打印请求头、查询串或 body。Chrome/单测验证 token 不出现在日志；`TestAccessLogOmitsQueryAndTokens` 与 `TestPanicRecoveryDoesNotLeakHeadersOrQuery` 覆盖。
- **（安全）无 Cookie 会话虽避免了传统 CSRF，但 JSON 接口不检查 `Content-Type`，跨站 `text/plain` fetch 或表单仍可触发 `/api/setup`、登录/找回密码等无认证入口。** `bind` 现在要求 `application/json` 或 `application/*+json`（允许 charset 参数），否则 415 `unsupported_media_type`；前端带 body 请求统一 JSON 头。`TestBindRequiresJSONContentType` 覆盖缺失/text/plain/charset/+json；e2e 验证 text/plain 登录和表单 setup 返回 415 且不产生副作用，正常 JSON 流程与全量 Go 测试保持通过。
- **（安全）备用源增删接口缺画像上下文，`currentProfile(c)` 返回 `uuid.Nil` 导致审计外键失败（接口 500）或日志脱离当前画像；同时 `ResolveProfile` 校验显式 `X-Profile-Id` 时未进入账号 RLS 事务，在真实 Postgres 下会被 RLS 过滤成“画像不存在”，本机 PGlite 超级用户绕过 RLS 掩盖了该问题。** 抽出 `resolveRequestProfile` 显式解析 `X-Profile-Id`，publish 与备用源增删共用，外部解析期间不持有事务；`ResolveProfile` 的显式画像归属查询改走 `BeginAccountTx` 并在事务内提交；非上传者仍 404。`TestHTTPRoutesEndToEnd` 新增 stub 源发布 + 添加/删除备用源 HTTP 流程并断言 `audit_logs` 落在默认画像；`TestEmailVerificationHTTP` 带显式 `X-Profile-Id` 调 v1 设置接口，在 CI Postgres 18 验证 RLS 下可正确解析并返回 `email_unverified`。
- **（安全）外部源元数据 URL/长度未校验：yt-dlp 的 `thumbnail`/`uploader_thumbnail`/`music_url` 可直接进入前端 `<a href>`（`javascript:` 注入）和 `<img>`，超长标题/简介/作者也会入库。** 新增 `source.SafeExternalURL`（仅绝对 http/https、禁 userinfo、2048 上限）清洗封面/头像/音乐/流 URL，并限制标题 200、简介 5000、作者 100、简介 500、ID 200、platform 64；B 站 `httpsURL` 同样白名单；`PublicVideo` 读取旧快照时再次过滤 `source_url`/`author_avatar`/`music_url`；前端新增 `isSafeHttpUrl`，Watch 对三个外链兜底。`parse_test.go` / `bilibili_test.go` / `url.test.ts` 覆盖恶意 URL、超长字段与非法流过滤。
- **（安全）媒体代理透传任意上游 `Content-Type`，被投毒的源可返回同源 `text/html`/`image/svg+xml`；B 站 curl 兜底使用 `-L` 可跟随重定向、Cookie 出现在进程参数列表。** 新增 `media.SafeMediaContentType`，`/api/stream` 只保留白名单音视频类型，其余按 kind 回落 `video/mp4`/`audio/mp4`；B 站 curl 参数去掉 `-L`，加 `--proto =https`、`--max-redirs 0`、`--`，Cookie 通过 stdin `-K -` 配置传入，短链解析前调用 `netguard.ValidateURL`。`media/proxy_test.go` 与 `bilibili_test.go` 覆盖类型白名单、参数不含 Cookie/`-L`、配置转义和恶意 URL。
- **（安全）SSRF 防护未覆盖 CGNAT/benchmark/文档/保留/IPv4-mapped 等地址段，yt-dlp 子进程重新解析 DNS/跟随重定向可绕过预检。** `netguard.IsBlocked` 扩充 IPv4/IPv6 特殊用途 CIDR 并先归约 IPv4-mapped；新增 `source.guardProxy` 本地 HTTP/CONNECT 代理，yt-dlp 强制 `--proxy` 与代理环境变量（不继承父环境）且每次 CONNECT/HTTP 目标都经 `netguard.SafeDialContext` 拨号，阻断 DNS rebinding/内网重定向；错误目录前预校验仍在。`netguard` 测试覆盖新网段/绕过/公网反例；`ytdlp_test.go` 覆盖 CONNECT 内网 403、阻塞 dialer 403 和伪 yt-dlp 确认收到代理参数/env。
- **（安全）密码重置后旧 API Key 仍有效；“退出当前账号”只清 localStorage 不撤销服务端会话；未验证邮箱仍可用 API Key 改设置；CSV 公式注入检查只覆盖首字符。** 重置密码在同一事务清空两把 API Key 哈希/备注/时间戳并写审计；前端 logout 用 `keepalive` fetch 调 `DELETE /api/me/sessions/:session_id`（设置页已撤销时跳过）；`PATCH /api/v1/settings` 加 `requireVerifiedEmail`；`csvSafe` 检查前导空白/控制字符后的 `= + - @ \t \r`。`TestEmailVerificationAndPasswordReset` 验证 Key 失效与元数据清空，`TestEmailVerificationHTTP` 验证未验证 Key 写设置 403，`audit_export_test.go` 覆盖危险 CSV。
- **（安全）高成本解析与写接口缺少账号级限流，limiter map 无上限；HLS 签名与 JWT 复用同一 Secret。** 新增 `accountRateLimit`：解析 10/分钟、视频/文字发布 20/分钟、评论/弹幕/私信 30/分钟、举报 20/分钟、互动 120/分钟，429 带 `Retry-After`；limiter 最多保留 10000 个 key，超限先清理过期再淘汰；HLS 签名使用 `sha256("hili-hls-signing-v1:"+jwtSecret)` 子密钥，旧 HLS 链接失效但新清单会重新签发。`middleware_test.go`、`hls_test.go` 覆盖。

- **长页面（设置、通知、评论等）没有回到顶部入口，手机端部分筛选和图标按钮点击区偏小。** 新增 `BackToTop` 组件挂在 Shell：滚动超过 640px 在右下出现 40px 高“顶部”胶囊，按键/触摸点击平滑回到顶部（`prefers-reduced-motion` 下瞬时），聚焦输入/文本域/下拉框期间自动隐藏；≤960px 固定在底部导航上方并避让 safe-area，390 实测按钮底边距导航顶部 14px。≤640px 把设置索引按钮、设置搜索框、顶栏图标/账号按钮、首页类型圆片、排行/通知 `rank-switch`、分组筛选、评论排序、评论操作和稿件操作按钮提升到 38–40px，设置 sticky rail 变高后把分组 `scroll-margin-top` 调到 `topbar + 120px`。`BackToTop.test.tsx` 覆盖显隐、输入聚焦、平滑/减少动效滚动；Chrome 390 与 1440 实测各目标高度、回顶行为、输入隐藏、设置索引跳转与无横向溢出全部通过。

- **空间编辑器的自定义 CSS 只有保存后才生效，写错闭合标签或 `@import` 也只能等保存报错。** 预览标题栏增加“默认 / 自定义 CSS”切换，自定义模式在 `sandbox=""` 的 `srcDoc` iframe 中用当前草稿（头像、简介、投稿卡片、三层背景之外的草稿 CSS）渲染，iframe 内带独立 CSP meta 和 `</style` 转义；草稿 CSS 250ms 防抖刷新，切换时立即显示，构建新文档前显示“正在更新预览…”，手机/桌面画框联动。新增共享 `validateSpaceCss` 与后端一致校验 8KB、`</style`、`@import`、`javascript:`，非法 CSS 在输入框下就地报错、`aria-invalid`、禁用保存与自定义预览；非法背景同样阻止预览并提示。`spaceThemes.test.ts` 新增校验用例，`Space.test.tsx` 覆盖 iframe 沙盒/CSP、样式生效、`<b>` 昵称转义、非法 CSS/背景阻止预览与保存；Chrome 1440/390 实测 iframe 内 `.name` 颜色生效、草稿转义为文本、非法 CSS 移除 iframe 并禁用保存、手机框 258px 无溢出。
- **设置页的空间自定义 CSS 也缺少保存前校验。** 设置页“空间自定义样式”复用 `validateSpaceCss`，非法时字段下报错并禁用“保存空间”，`saveSpace` 在请求前拦截；`Settings.test.tsx` 新增校验回归。Chrome 390/1440 回归无横向溢出。

- **设置页的次级列表读取失败后静默吞掉错误，界面显示成“还没有规则/还没有分组/0 条”。** `Settings.tsx` 为表情、触发规则、分组、不感兴趣计数、密钥、登录设备和日志分别增加 loading/error 状态、请求号与账号/画像校验；失败时在对应分组显示统一 `InlineError`（或“暂时读不到 + 重试”），空列表文案只在非加载且无错误时出现，重试期间按钮禁用，旧账号迟到的拒绝不会覆盖新账号。`Settings.test.tsx` 新增七类列表失败→重试恢复、错误清除，以及旧账号 triggers 迟到失败隔离两项回归（文件共 16 项）。
- **设置页六个内联表单改了内容没有“未保存”提示，离开页面直接丢改动，也没法统一还原。** 账号名、邮箱、位置、空间、黑名单和弹幕屏蔽词的状态初始值直接取当前账号，分别计算 dirty（列表按去空行/trim 归一化比较）；改动后标签旁出现“未保存”红字小标签，保存按钮只在 dirty 且通过原有校验时可用，六组表单统一提供“还原”，任意一组 dirty 时注册 `beforeunload` 提醒，保存成功后按服务端返回值归一化并清除 dirty，切换账号重置全部草稿。`Settings.test.tsx` 新增 dirty/还原/禁用/beforeunload 注册与卸载、切换账号清除草稿两项回归；`tsc --noEmit` 通过。Chrome 1440/390 实测空间简介和黑名单草稿出现“未保存”标签、启用保存、触发 `beforeunload` 取消，点击还原后恢复禁用与无未保存标签，移动端标签在视口内且无横向溢出。

本轮安全专项验证：Go `gofmt`/`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'`（本机 PGlite 无法验证 RLS，CI Postgres 18 覆盖）全部通过；前端 34 文件 126 项测试、`tsc --noEmit`、`check-images`、`check-contrast` 通过。Chrome/curl 实测：`text/plain` 登录和表单 setup 返回 415、伪造 `X-Forwarded-For` 无法绕过公开接口第 4 次 429、`/reset-password?token=...` 服务日志不出现 token/查询串、点击退出当前账号后旧令牌调用 `/api/me` 返回 401 且前端无报错。既有安全基线（RLS/事务级 `set_config`/CSP/Markdown 过滤/空间 iframe 沙盒/HLS 签名/API Key 只显示一次/登录限流等）回归通过。

- **首屏要等主 JS 下载、执行和会话接口返回后才出现第一块内容。** `index.html` 的 `#root` 现在内置与 `App.tsx` `Boot` 同结构、同 CSS 的白底骨架（侧栏、顶栏、标题区、4 张卡片和可见“正在载入”，`role="status"`），CSS 到位即可出画，React 接管后无缝替换。Chrome 拦截主 bundle 延迟 1.1s 实测 FCP 188ms（此前只有空白），接管后无控制台错误且首页只有一个 `h1`。
- **主 JS 下载期间会话和首页数据请求完全没有开始。** 新增 `public/boot.js`（HTML 中排在 module 入口之后，解析阶段执行），读取本机当前账号/画像后并行预取 `/api/site`、`/api/me`、首页首屏 feed（登录时带 `include=continue`）或 `/v/:id` 详情；`lib/api.ts` 只在 GET、无 body、未显式设置 `cache` 且 path/token/profile 精确匹配时消费一次预取响应，不匹配自动回退 `fetch`，401 处理逻辑原样复用。服务端为 `/boot.js` 加静态路由、gzip 和 `public, max-age=300`，仍在 CSP `script-src 'self'` 内。Chrome 确认各预取接口只请求一次；慢网模拟（150ms RTT、1.6Mbps、4x CPU）首个 API 从约 1.8s 提前到约 0.8–0.9s；`api.test.ts` 新增消费/回退/不消费缓存选项回归，Go e2e 加 `/boot.js` 检查。
- **懒加载页面深链仍要等主包执行后才开始下载路由 chunk。** 开启 Vite `manifest: true`，新增 `internal/api/assets.go` 在服务端读取 `.vite/manifest.json`，按 URL 匹配懒加载页面模块，递归收集静态依赖并在 HTML head 注入 `<link rel="modulepreload" crossorigin>` 与路由 CSS（跳过入口本身和入口已含 CSS，过滤危险路径）；`main.tsx` 启动时也按 `location.pathname` 提前 import 当前路由 chunk，`/messages/:id` 纳入预取映射。`assets_test.go` 覆盖路由表、递归依赖、去重、入口跳过和 manifest 解析；Chrome `/v/1` HTML 含 Watch 及 7 个依赖的 preload，Watch chunk 请求从约 149ms 提前到约 37ms 与主包并行。
- **登录后自动空闲预加载反而拖慢首屏。** 原来所有登录用户在 `requestIdleCallback` 里预取 Rank/Publish/Messages/Me/Settings 等 5 条路由及其共享 chunk（单次约 16–20 个请求），在首屏封面和 feed 还没结束时抢占连接和 CPU。已移除自动空闲预加载，保留鼠标悬停/键盘聚焦/触屏按下预取与上面的路由预加载；Chrome 首页资源列表只保留主包、CSS、必要 API 和当前页资源，无 Settings/Messages/Me/Publish/Rank 懒加载 chunk。
- **首页“继续观看”是独立请求，晚到后会把 feed 往下顶并造成布局位移。** `/api/videos` 支持 `include=continue`（登录、第一页、无搜索和类型筛选），在同一请求里复用当前画像和黑名单返回 `continue` 数组；`Home.tsx` 删除独立 `/api/me/continue?limit=8` 请求并在同一批状态更新里写回 feed 与 continue，搜索/类型页不请求也不展示。Go e2e 覆盖返回 `continue` 数组；新增 `Home.test.tsx` 覆盖单请求、无独立 continue 请求、搜索页隐藏和主标题 `h1`；Chrome 确认请求唯一且无重复请求。
- **Shell 和“我的”页各用两个请求取未读角标，而且首屏就发。** 新增 `GET /api/me/badges`（`internal/api/badges.go` + `internal/app/badges.go`），一条 SQL 同时取通知和私信未读数；`Shell` 初始请求改到 `requestIdleCallback(timeout: 650ms)`，路由变化、focus/visibility 和 60s 轮询保持即时刷新；`Me` 页改成五项概览请求。`TestDirectMessages` 覆盖 `BadgeCounts`，e2e 覆盖 401/200，Chrome 确认首页只有 `/api/me/badges` 且晚于 feed；`Me.test.tsx` 同步更新。
- **设置页 5 千多像素长页一次性布局，现有会话多了以后账号分组还会把页面撑到 2 万像素。** `.setting-section` 加 `content-visibility: auto; contain-intrinsic-size: auto 560px`；登录设备列表默认只展示最近 5 台并始终保留当前设备，提供“显示全部 N 台设备 / 收起设备列表”。Chrome 实测设置页业务请求从约 686ms 提前到约 294ms；`Settings.test.tsx` 新增展开/收起和当前设备保留两项回归。
- **设置项分散在十个分组里，没有搜索，只能靠锚点逐组找。** 在桌面侧栏和手机顶部索引上方新增“搜索设置项” `combobox`：动态扫描当前 DOM 的 `.setting-section` 和 `.setting-row`（标签、说明、按钮文案），按相关度排序，支持上下键、Enter、Esc、清空按钮、无结果空态；跳转时同步 `aria-current`、聚焦目标、目标行高亮 1.8s（`prefers-reduced-motion` 下静态高亮），并对 `content-visibility` 隐藏分组临时渲染后即时定位，避免长距离平滑滚动漂移。同时修复两个移动端真实问题：搜索框不再复用会被 `.search{display:none}` 隐藏的类名，设置布局改用 `minmax(0,1fr)` + 索引 `min-width:0`，390px 视口不再把 `innerWidth` 撑到 574px。`Settings.test.tsx` 新增键盘搜索跳转、空态/Esc 清空、动态密钥行索引 3 项（文件共 12 项）；Chrome 1440/390 验证跳转、sticky rail 遮挡、无横向溢出和截图。
- **B 站源弹幕和源评论在播放页首屏立刻发外部请求，挤占详情/海报/播放器带宽。** Watch 的源扩展改到 `requestIdleCallback(timeout: 1200ms)`（不支持时 setTimeout 250ms）执行，切换稿件或非 B 站平台取消并清空状态；Chrome `/v/1` 无控制台错误。
- **通知“全部已读”失败时完全静默。** `Notifications.tsx` 的 `readAll` 失败改为 `role=alert` 错误 toast 并保留未读，新增同步 `readAllBusy` ref 阻止同一帧重复提交；`Notifications.test.tsx` 新增失败 toast、未读保留和按钮恢复回归。
- **首页没有 `h1`，文档大纲从 `h2` 开始。** `feed-title` 改为主标题 `h1`（搜索结果/最新发布/热门），继续观看仍为 `h2`；`Home.test.tsx` 断言两级标题。

前端全量测试 34 文件 126 项通过（`vitest run --maxWorkers=2`），`tsc --noEmit`、`check-images`、`check-contrast` 通过；`go vet ./...` 通过，Go 全量测试通过（本机 PGlite 超级用户无法验证 RLS，运行 `go test ./... -p 1 -skip TestProfileIsolation`，RLS 由 CI Postgres 18 覆盖）。


- **后台设置页读取失败后仍显示一整页空输入框，用户看不出加载失败还可能把空值保存回去。** 原来初次加载只显示“正在读取配置”，失败后在底部红字提示但表单已经可编辑；保存错误也只挤在底部保存条。现在首次读取显示 6 行设置骨架和索引/统计条占位（`role="status"` 名称“正在读取全站配置”），读取失败整块替换成带原因的 `LoadError`，只保留“重试 / 返回后台”，不会露出空表单；成功读取后的刷新失败才在顶部显示行内错误并保留当前值。`AdminSettings.test.tsx` 新增骨架、失败重试和保存失败保留编辑断言。
- **全站设置的非法数字或 JSON 只在底部报一句，字段本身没有标记，保存条还可能滚出视野。** 现在保存前按 schema 类型校验数字字段和默认主页模板，非法时给对应行加红框、`aria-invalid` 和就地错误，并滚动到该设置项居中，直接阻止 PATCH；修改的行出现“待保存”标签和左侧淡红提示，`beforeunload` 在离开前提醒。`AdminSettings.test.tsx` 新增非法 JSON 不发送请求回归；Chrome 实测填写 `{broken` 后错误挂在字段下且没有 PATCH 请求。
- **后台切换分类时表体先空白、首次读取失败只剩一行红字，全选框也没有半选状态。** 现在数据与当前视图 key 对齐前显示 7 行表格骨架，刷新已有列表保留内容并降低透明度，失败用行内提示条重试，首次失败用 `LoadError` 替换空表；旧视图的错误不会带到新分类。全选复选框在部分选中时显示 `indeterminate`（用户排除当前管理员），所有写操作按钮在任一写请求进行中禁用。`Admin.test.tsx` 新增骨架失败重试、用户/稿件半选全选和删除按钮禁用断言；Chrome 拦截延迟与 503 实测骨架、失败重试和部分选中状态，无空白表体。
- **视频信息编辑、文字稿编辑和空间页读取中只有一行“正在读取”，失败没有原地重试。** 新增通用 `FormSkeleton`（两张表单卡片，名称“正在读取稿件”）和空间专属骨架（身份区、页签和 4 张投稿卡片，`role="status"` 名称“正在读取空间”）；读取失败改用统一 `LoadError` 展示原因和“重试”，空间 404 与非法稿件 ID 不显示无意义重试，保留返回详情/回首页入口。`EditVideo.test.tsx`、`PublishPost.test.tsx`、`Space.test.tsx` 各新增骨架与失败重试回归。Chrome 路由拦截实测三类页面骨架帧、错误帧和点击重试恢复，无横向溢出。
- **设置页索引顺序与页面分组顺序不一致，点击“表情 / 画像”会跳错位置。** 索引把“表情”移到“画像”之前，与 DOM 中账号、空间、表情、画像、API、分组、触发、播放、隐私、日志的顺序一致；`Settings.test.tsx` 对索引 `data-section` 与分组 id 做逐项相等断言。Chrome 390 触控模拟复核顺序一致，六个改动路由页面宽度与视口差为 0。

- **私信列表加载中先误报“还没有对话”，失败后只能看到一行文字。** `/api/messages` 未返回时 `conversations` 为空且没有 loading 状态，空态直接显示；读取失败只有红色文字、没有重试。现在读取中显示会话行骨架并隐藏数量角标，失败显示提示条与“重试”按钮（保留已有会话），切换账号/画像清空旧列表；当前会话链接带 `aria-current="page"`。`Messages.test.tsx` 覆盖慢响应不闪空态、失败重试和 aria-current。
- **稿件数据页加载时先显示全 0 统计，错误态没有正文样式，更新中只有底部一行文字。** 首次读取改为 6 张统计卡 + 柱状图骨架，切换 7/30 天保留旧图并显示“正在更新”，错误统一走 `LoadError` 并提供“重试 / 回稿件”。`Stats.test.tsx` 覆盖骨架与失败重试。
- **“我的”概览加载时显示短横线、排行骨架没有可读状态。** 计数未返回时用浅灰闪烁占位，失败仍保留“– / 暂时读不到”；排行骨架加 `role="status"` 和名称，子行标记 `aria-hidden`。
- **手机表单输入字号小于 16px，iOS Safari 聚焦会自动放大页面。** 640px 以下文本类输入、`select`、`textarea` 统一 16px（排除勾选、滑块、取色），避免输入时页面跳动；桌面端保持原字号。
- **移动端设置索引横向滚动后当前分组可能跑出屏幕，并且没有当前项语义。** 当前分组变化时自动将索引按钮滚到可见区域中间（减少动效偏好下为瞬时），按钮加 `aria-current="true"`；桌面端无横向溢出时不做滚动。
- **懒加载路由挂起时整页被 Boot 替换，顶栏和导航消失造成闪屏。** Shell 内部增加 Suspense，使用标题区 + 卡片骨架的 `PageLoading` 承接页面 chunk，框架保持稳定；`Feedback.test.tsx` 覆盖新的骨架组件。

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

- **设置页私有列表旧响应覆盖新筛选。** `loadKeys`、`loadLogs`、`loadTriggers`、`loadLoginSessions` 都是异步回写 state；快速切换日志动作筛选或账号时，早发的慢响应会覆盖最新筛选结果，还可能提前结束 `logsBusy`。现在四个加载函数都用递增请求号，只接受最新响应，日志读取态和错误提示也只在最新请求结束时更新。Chrome 拦截实测：日志首屏请求延迟 900ms 返回“注册 / 1.1.1.1”，切换“登录”筛选后 60ms 返回“登录 / 2.2.2.2”，最终表格保持“登录 / 2.2.2.2”，旧响应没有覆盖，控制台无错误。

- **后台列表旧响应覆盖新搜索。** Admin 的 `load` 没有请求顺序保护，快速提交搜索或切换分类后，较早发出的慢响应会覆盖当前 tab 的列表、`total`、错误和 `loading` 状态。现在 `load` 用递增请求号只提交最新响应，也只有最新请求能结束读取态。Chrome 拦截实测：`/admin` 首屏用户请求延迟 900ms 返回旧用户/总数 7，搜索 `new` 的请求 60ms 返回新用户/总数 1，900ms 后旧响应未覆盖，表格仍是 `newuser`、分页为“共 1 条 · 第 1 / 1 页”，控制台无错误。

- **播放页系统分享成功仍提示“链接已复制”。** `react("share")` 无论走 `navigator.share` 还是剪贴板都显示“链接已复制”，移动端分享成功文案错误。现在系统分享成功显示“已分享”，剪贴板成功显示“链接已复制”，异常才显示“已记录转发”。Chrome 用注入 `navigator.share` 和 `navigator.clipboard` 实测两种路径分别显示对应文案，控制台无错误。

- **收藏页分组列表旧响应覆盖新分组。** `Library.loadGroups` 没有请求顺序保护；在收藏页首次分组列表尚未返回时来回切换收藏/点赞，旧的分组请求迟到会覆盖切换后的新分组。现在 `groupsRequest` 只接受最新请求，切到点赞也会作废在途请求。Chrome 拦截实测：首次分组请求延迟 800ms 返回“旧分组”，切点赞再切回收藏后新请求 50ms 返回“新分组”，旧响应释放后分组栏保持“新分组”，控制台无错误。

- **播放页连续切换弹幕设置会并发乱序。** `saveDanmakuSettings` 每次直接发 PATCH，快速切换弹幕开关/拖动透明度时多个请求并发返回，旧响应可能覆盖新设置并让本地开关回跳。现在把弹幕设置改动合并进队列按顺序发送，队列为空时才用最终响应更新账号，失败时清空队列、提示错误并刷新账号。Chrome 拦截延迟 PATCH 实测快速双击开关：依次发出 `{"danmaku_enabled":false}`、`{"danmaku_enabled":true}`，同时在途请求最大为 1，中间显示“弹幕关”、最终回到“弹幕开”，播放器视频元素保持不变，控制台无错误。

- **全站设置页旧画像配置覆盖新配置。** `AdminSettings.load` 在切换画像或当前账号变化时可能和旧请求并发，迟到的旧响应会覆盖新画像的 `values`、统计和 `loading`。现在用递增请求号只接受最新响应。Chrome 用临时画像实测：默认画像 `/api/admin/settings` 延迟 900ms 返回“旧画像配置”，临时画像延迟 60ms 返回“新画像配置”，切换后输入框保持“新画像配置”，900ms 后旧响应未覆盖，临时画像已删除。

- **搜索建议绕过黑名单。** 首页搜索列表会过滤屏蔽用户/关键词/来源域名，但 `/api/search/suggest` 原来没有可选登录态、不读黑名单，且前端发建议请求时没带 token/profile，屏蔽作者的标题仍会出现在搜索下拉建议里。现在路由加 `optionalAuth`/`optionalProfileScope`，新增 `SuggestionsFiltered` 复用同一套用户/关键词/域名过滤，前端请求带 token 和画像；匿名建议响应 `public, max-age=10` + `Vary`，登录态无缓存（认证中间件 `private, no-store`）。Go 测试补充黑名单建议和域名建议断言；Chrome 实测登录后未屏蔽时建议显示“示例：花开的时候”，加入屏蔽词“示例”后建议为空，恢复黑名单后回到原样。

- **播放页相关推荐绕过黑名单。** 相关推荐原来匿名请求 `/api/videos?limit=10`，不带 token/画像，屏蔽用户、关键词、来源域名都不会过滤相关推荐。现在请求带登录 token 和 `profileId`，并在账号/画像变化时重新加载。Chrome 实测临时加入屏蔽词“即时读取检查”后，`/v/1` 相关推荐首项“即时读取检查”消失、仍展示 4 条其他内容，恢复黑名单后还原。

- **首页继续观看绕过黑名单。** `/api/me/continue` 只按画像读 `watch_progress`，没有应用账号黑名单，屏蔽作者/关键词/来源域名后首页顶部仍显示对应续看卡片。新增 `ContinueWatchingFiltered` 复用同一套用户/关键词/域名过滤，handler 传入当前账号黑名单；Go 测试在 `watch_test.go` 覆盖三类屏蔽。Chrome 用临时画像和 API 写入视频 1 的 8 秒进度后实测：未屏蔽时首页续看条显示“示例：花开的时候看到 0:08”，加入屏蔽词“示例”刷新后续看区和标题都不再出现；临时画像及进度已清理，原黑名单已恢复。

- **自己空间取消关注后仍留在关注列表。** `Space.toggleRow` 成功只更新行内 `is_following`，在自己的“关注”页签取关后仍显示该用户和旧“已关注”按钮，顶部关注数也不变；在粉丝页关注/取关同样不更新自己的关注数。现在识别 owner 视角：取关后从关注列表移除并递减列表总数，同时按关注状态变化更新 `space.following` 供页签数字使用。Chrome 路由拦截实测：`/u/1` 关注页初始 2 行/“关注 2”，点 bob 取消后剩 carol 1 行/“关注 1”，控制台无错误。

- **首页清除搜索会丢掉内容类型筛选。** 搜索结果条里的“清除”链接固定跳 `/`，会把同时选中的视频/文字/图文筛选一起清掉。现在有 type 时跳 `/?type=<type>`，无筛选仍回 `/`。Chrome 实测 `/?q=示例&type=text` 点“清除”后地址变为 `/?type=text`，“文字”页签保持选中，搜索词条消失，控制台无错误。

- **封禁用户的私信列表与打开行为不一致。** `OpenThread` 通过 `otherAccountTx` 拒绝禁用账号，但 `ListConversations` 仍列出该会话，`MessageUnread` 也把其未读消息算进角标，导致点开会话 404 且未读无法清零。现在会话列表 `JOIN accounts` 加 `disabled_at IS NULL`，未读计数按会话对方账号状态过滤；解封后恢复。Go 测试在 `messages_test.go` 覆盖发送方禁用后列表为空、未读 0、打开对话失败、解封后恢复原未读数。

- **关注数/粉丝数仍统计被禁用账号。** `user_following_public`/`user_followers_public` 已排除禁用账号，但 `user_follow_stats` 没有，导致空间和页签显示“1 粉丝”但列表为空。新增迁移 `0032_follow_stats_active` 让粉丝计数排除禁用关注者、关注计数排除禁用目标账号，并保留原函数签名/授权；down 迁移恢复旧定义。Go 测试覆盖禁用关注者/禁用目标账号时 `FollowList` 和 `UserSpace` 计数都为 0，恢复后回到 1。本地 PGlite 预览库手动执行了 up SQL，CI 从零跑迁移验证。

- **后台删除顶层评论留下孤儿回复。** `AdminDeleteComment` 只更新目标评论的 `deleted_at`，顶层评论的回复仍为未删除状态，`video_local_stats` 和评论分页总数会继续统计这些不可见回复。现在更新时读取 `parent_id`，若是顶层评论则同步软删除其回复；Go 测试补了一条回复，删除顶层后断言回复 `deleted_at` 非空且后台搜索匹配评论为 0。

- **评论操作后合计统计不更新/删顶层少减回复。** 发表和回复评论原来只把 `local.comments` 加 1，不更新 `combined.comments`；删除顶层评论只减 1，即使回复也一起删除，统计数据会偏离实际。现在统一更新 local 并用 `combine` 重算 combined；删除后请求带时间戳参数的详情接口绕过 10 秒缓存获取服务端准确统计，失败时按本地已加载的顶层+回复数量回退。Chrome 实测视频 `/v/1` 创建一条顶层评论和一条回复后统计为“本站 2 / 合计 14”，点删除顶层并确认后统计变为“本站 0 / 合计 12”，顶层和回复都从列表消失，控制台无错误；测试评论已清理。

- **敏感账号接口缺少限流。** 修改邮箱和修改密码都会校验当前密码（argon2id），重发验证邮件会触发发信，但 `/api/me/email`、`/api/me/password`、`/api/me/verify-email/resend` 之前没有独立限流。现在分别挂 `rateLimit(..., 5)`，超限返回 429/`Retry-After: 60`；实测登录后连续调用 `resend` 前 5 次返回 400 `email_missing`，第 6 次返回 429 `rate_limited`。Go 测试通过。

- **非法编辑地址永久停在读取中。** `/publish/post/abc` 原来得到 `editID=NaN`，effect 提前返回但 `loading` 保持 true，页面永远显示“正在读取稿件”。现在校验编辑 ID 必须是正整数，非法时退出加载态并显示“稿件 ID 无效”，返回链接指向 `/publish/post` 而不是 `/v/NaN`。Chrome 实测 `/publish/post/abc` 显示错误提示和“去写一篇”链接，无控制台错误。

- **空间保存后默认视图仍显示旧简介。** `saveSpaceEdit` 原来用匿名请求刷新 `/api/users/:uid`，浏览器会命中 10 秒公开缓存；即使改成带 token 也可能被旧公开响应命中，Chrome 实测保存后默认视图仍显示旧 bio。现在给 `request` 增加 `cache` 选项，空间保存刷新请求带 token/profile 且 `cache: "no-store"`；`Watch` 删除评论后的统计刷新也改用 `cache: "no-store"`，不再依赖时间戳参数。Chrome 实测保存简介后默认视图立即显示新值、接口响应 `private, no-store`，恢复后原值正常；评论统计回归仍为删除后“本站 0 / 合计 12”。

- **空间首屏匿名请求导致关注按钮刷新后回退。** `Space` 加载 `/api/users/:uid` 时没带 token/画像，服务端 `is_following` 永远按匿名返回 false；关注后刷新或换画像，关注按钮又显示“关注”，而且公开 10 秒缓存还会让刚保存的空间资料短暂回退。现在首屏请求带登录 token 和 `profileId`（认证响应 `private, no-store`），并随账号/画像变化重载。Chrome 实测先让 preview 关注用户 2，再打开 `/u/2`，关注按钮和响应 `is_following` 均为已关注，缓存头 `private, no-store`，测试后已恢复未关注状态。

- **收藏分组移动后筛选列表不一致。** 在“未分组”或某个分组筛选下把收藏移到筛选外时，前端原来只改了 `group_id`，卡片仍留在当前筛选里；只做本地删除也会在稿件总数超过一页时留下缺位（第 1 页 23 条、总数 24 条，点“加载更多”永远没有新数据）。现在移出当前筛选时先移除卡片并减总数，再从服务端刷新第 1 页；移入当前筛选或“全部”下更新本地分组并刷新分组计数。分组移动失败会显示“移动分组失败，请重试”，并通过重新渲染让受控下拉恢复到原分组；按稿件记录请求序号，切换分组/账号/画像或更新请求迟到时不再写旧列表；收藏/点赞列表 effect 改为依赖 `token` 而不是整个 `current` 对象，避免账号刷新时把当前页重复追加。`Library.test.tsx` 新增筛选内移出和失败恢复两项（共 19 项），Chrome 路由拦截实测“未分组”筛选下移动到新分组后卡片 0、副标题“还没有内容”、空状态“还没有收藏”，确实重新请求了列表，控制台无错误。

- **分组计数把已隐藏稿件和已禁用账号算进去。** `Groups` 的收藏计数直接数 `profile_events`，没像 `LibraryFiltered` 那样过滤已删除、非公开或未到发布时间的稿件；关注计数也没排除已禁用目标账号，导致分组标签显示有内容、点进去却是空列表。现在收藏计数关联 `videos` 并应用与列表相同的可见性条件，关注计数关联 `accounts` 排除 `disabled_at` 非空账号。Go 测试在 `TestFavoriteAndFollowGroups` 里软删除分组内收藏后断言分组计数和筛选列表都为 0、恢复后计数回到 1；禁用关注目标后计数为 0、解封后回到 1。

- **播放失败遮罩盖住整页。** `.player-error` 用 `position: absolute; inset: 0`，但父级 `.player-frame` 没有定位，出错时遮罩会按更外层容器铺开，挡住弹幕栏、相关推荐和评论区，重试按钮位置也随页面布局偏移。给 `.player-frame` 加 `position: relative` 后，Chrome 拦截 `/v/1` 流请求触发错误，实测遮罩和播放器画框都是 1152×648、顶边 92，弹幕输入和相关推荐仍可点击，控制台无错误。

- **播放页切稿后的迟到响应和草稿串稿。** 之前异步成功分支检查稿件 ID，但失败分支直接把旧稿件的点赞、评论、删除、备用源错误写进新页面；弹幕发送成功也不判断是否已切稿，切稿时弹幕输入、备用源输入和举报目标没有清空；旧路由还在 loading 时 `activeVideoID` 仍指向旧稿件，守卫也会放行。现在增加路由 ID 与详情 ID 双重守卫，切稿递增弹幕请求序号并清空临时输入/举报状态，所有成功与失败分支只在当前路由和稿件匹配时更新。Chrome 拦截 `/v/1` 弹幕 POST 延迟，切到 `/v/8` 输入“新稿件草稿”，旧响应返回后输入保留、页面没有旧弹幕；拦截 `/v/8` 点赞返回延迟 503，切回 `/v/1` 后不显示旧错误，控制台无错误。

- **发布页旧解析结果覆盖新链接和重复提交。** 解析期间还能修改源链接或按回车再次解析，慢响应会把旧链接的标题、封面、作者填到新链接上；发布视频和文字稿提交没有同步忙碌守卫，连续回车或重复 submit 会发出多次写请求。现在解析请求按序号并校验当前 URL，修改链接会立即作废在途解析并恢复按钮；发布/创建/保存提交用 ref 加 state 双重忙碌守卫，发布中禁用源链接输入与解析，重复 submit 只生效一次。新增 `Publish.test.tsx` 两项（旧解析响应返回后仍保留新链接 B 的标题，重复提交只发一次 POST）和 `PublishPost.test.tsx` 一项（重复提交只发一次 POST），前端测试共 12 文件 22 项通过。

- **设置页切账号后新账号的全局开关不保存。** `patchGlobal` 的串行队列挂在组件 ref 上，但切换账号时旧的 PATCH 还在途，新账号点击开关只会把改动排进队列并复用旧 Promise；旧请求返回后发现账号不匹配直接退出，新账号的改动永远没有发送者，旧请求出错还会清掉新账号的待保存状态并弹旧错误。现在账号切换时清空队列、递增队列代号并释放旧 Promise，旧 runner 的成功/失败分支都检查账号是否仍匹配且只有代号匹配才清空 Promise。新增 `Settings.test.tsx`：旧账号 PATCH 未返回时切到新账号并切换“显示弹幕”，新账号立即用 `token-b` 发出请求；旧账号随后返回 503 不显示错误，新账号请求正常完成。前端测试共 13 文件 23 项通过。

- **全站设置的解析并发和公开接口限流保存了但不生效。** `ytdlp_concurrency` 只读启动配置，`ip_rate_limit` 完全没被限流中间件读取，后台改完后行为不变；数值项也只检查 JSON 类型，0、负数、非整数和越界端口都能写入，热度权重缺项在后台显示成 0，编辑任一项会把缺失的投币权重保存为 0。现在 `source.YTDLP` 用可调整的并发信号量，`ApplyRuntimeSettings` 启动时读取数据库设置，`UpdateSiteSettings` 保存后立即调整并发；公开接口限流改为 `rateLimitSetting` 按请求读站点缓存并更新上限，后台保存会失效缓存，下一次请求即生效。站点名会去首尾空白，日志保留（0 到 3650 整数或 null）、解析并发（1 到 100 整数）、公开限流（1 到 10000 整数）、半衰期（0 到 3650 正数）、端口（1 到 65535 整数）、热度权重（六个已知键非负）和默认模板 CSS 都做服务端校验；后台热度默认值补齐为 3/5/4/3/2/0.1。Go 测试覆盖动态信号量、限流上限变更、校验表和后台更新应用并发；curl 实测公开接口默认 `200/200/200/429`，后台改成 5 后下一次请求恢复 200、再两次 429，非法 0 返回 400“公开接口限流需为 1 到 10000 的整数”，测试后恢复为 3；Chrome 实测 `/admin/settings` 投币权重显示 3，填 0 保存显示同一错误且数据库未变。

- **私信发送失败提示和迟到响应串到新对话。** `submitMessage` 成功分支已按对话隔离，但失败分支无论当前打开哪个对话都写 `threadError`，切到别的对话后旧请求失败会把错误显示在新对话；切换账号时旧发送成功还会调用旧闭包的 `loadConversations`，用旧 token 的响应可能覆盖新账号列表。现在发送时记录目标账号和画像，成功、失败和刷新列表前都确认当前账号/画像未变，失败还要求仍停留在目标对话。`Messages.test.tsx` 新增用例：向 bob 发送消息挂起后切到 carol，bob 请求返回 503，carol 对话仍只显示自己的消息且不出现旧错误。前端测试共 13 文件 24 项通过。

- **通知页旧账号的已读操作污染新账号。** 点“全部已读”或未读通知后切到另一个账号，旧请求返回时仍会执行 `setItems`/`setUnread`，把新账号已加载的通知行标成已读并清零未读数；单条已读完成后还会把新账号导航到旧账号通知的目标页。现在这些操作记录目标账号和画像，返回时不一致就跳过状态更新、刷新角标和跳转；通知列表 effect 依赖 token/UID 而不是整个 `current` 对象，避免账号刷新时重复追加分页。新增 `Notifications.test.tsx` 两项：旧账号全部已读挂起时切到新账号，旧请求返回后新账号仍是“1 条未读”且行保持未读；旧账号单条已读挂起时切账号，返回后仍停在 `/notifications`。前端测试共 14 文件 26 项通过。

- **后台写操作完成后刷新错页面。** 删除评论、封禁、修改可见性、批量操作和处理举报的处理器原来在请求完成后调用旧闭包里的 `load()`；请求期间切到别的分类，返回后会重新请求旧分类，并用旧分类的 `total` 覆盖当前页分页条，还让当前分类正在进行的请求失效。现在用 `loadRef` 始终调用最新渲染的加载函数，加载 effect 只依赖 token 而不是整个 `current` 对象，批量操作成功会清空选择。新增 `Admin.test.tsx`：在评论页删除评论挂起时切回用户页，删除返回后最后请求的是用户列表，分页保持“共 90 条 · 第 1 / 3 页”，没有发出旧评论列表请求。前端测试 15 文件 27 项。

- **后台写操作先改数据再写审计，失败不回滚。** `AdminSetUserDisabled`、`AdminSetVideoVisibility`、`AdminBulkVideos`、`AdminDeleteComment` 和 `AdminResolveReport` 原来先通过 admin 连接执行 UPDATE，再单独调用 `LogAdmin`；审计写入失败时接口返回错误，但封禁、隐藏、删除评论或举报状态已经生效，批量操作也与“单事务”的承诺不符。现在每个操作都在 `Admin.Begin` 事务里完成业务更新和 `LogTx` 审计，最后一起提交，失败自动回滚。`TestAdminManageFlow` 用 `uuid.Nil` 作为审计画像触发外键失败，逐项验证视频仍公开、批量隐藏回滚、封禁未生效、评论仍可见、举报仍待处理，随后用真实画像执行成功。

- **空间编辑器整体背景预览缺失且修改体验偏表单。** 原预览根节点没有应用 `overall_bg`，上下层留空时整体背景色在预览里完全不显示；编辑空间只有文字输入和单色圆点，缺少可一眼选中的整体方案、移动端预览和误改恢复。现在预览根节点应用整体背景，上下层留空时透明透出，快速主题卡用缩略图展示六套浅色三层组合并带选中勾标，预览可在桌面/手机画框间过渡，手机画框收窄到 260px 且头部纵向重排；底部增加未保存状态、还原按钮和 `Ctrl/⌘ + Enter` 保存，保存用 ref 防止重复提交。参考了 YouTube Studio 的实时/移动预览思路和 Figma 主题变体卡片的缩略预览、选择环与一键套用，按本站白色极简体系重画，没有引入新依赖或放宽背景值校验。新增 `spaceThemes.test.ts` 3 项和 `Space.test.tsx` 覆盖主题、设备、草稿还原；Chrome 1440 实测主题应用后上部 `rgb(238, 243, 248)`、下部 `rgb(250, 252, 255)`，手机预览宽 260、桌面 421，青瓷主题根节点 `rgb(239, 246, 242)` 且上下层透明，还原后简介回到原值，`Ctrl+Enter` 保存后接口返回 `#f8f4ec` / `#fffdf9` 且默认视图立即更新，390 触控模拟下主题两列、弹窗宽 347、无横向溢出，控制台无错误；测试后预览账号背景已恢复。

- **播放页缺少专注观看布局。** 下方简介、统计和评论区长期被 296px 侧栏挤占，宽屏看评论和弹幕页时内容偏窄。参考 YouTube 剧场模式的信息取舍，在视频标题行右侧增加“剧场模式 / 退出剧场”胶囊按钮和快捷键 `T`：隐藏右侧清晰度、源信息和相关推荐栏，主栏从 816px 展开到 1152px，状态写入 `hili.theater.v1` 并在刷新后保留；输入框、弹窗内和带修饰键时不触发快捷键，`ShortcutHelp` 同步列项。Chrome 1440 实测按钮、`aria-pressed`、文案、主栏列宽和持久化均正确，按 `T` 可退出，弹幕输入框里输入 `t` 不误触；390 触控模拟下开启后侧栏隐藏、播放器宽 386、无横向溢出，控制台无错误。

- **稿件数据页图表只能看播放且缺少逐日交互。** 原来 `/v/:id/stats` 的柱状图固定显示播放量，只能靠浏览器原生 title 看单日值，值类型切换和键盘读取都做不到。现在图表提供播放、点赞、评论、收藏、投币、转发六个指标页签并支持左右键/Home/End，柱条改为可聚焦按钮，悬停或聚焦时头部读数显示该日期与对应指标值、柱条深色高亮，柱高随切换平滑过渡；数据请求依赖 token 而不是整个账号对象。新增 `Stats.test.tsx` 覆盖指标切换与悬停/聚焦读数；Chrome 实测 30 根柱条可切换点赞并聚焦第 3 天显示日期/数值，切到 7 天后为 7 根柱条，390 宽指标自动换行且无横向溢出，控制台无错误。前端测试共 18 文件 32 项。

- **设置页空间外观和编辑器体验脱节。** 空间页有六套快速主题，但设置页的“空间”区仍是纯输入框，想套同一套配色只能手输三个色值。现在把主题选择抽成共享 `SpaceThemePicker` 组件，空间编辑弹窗和设置页共用；设置页用紧凑两列卡片，点击一次同步上部、下部、整体三个输入框，当前匹配主题有选中态。新增 `Settings.test.tsx` 主题套用用例，确认“晨雾”初始选中，点击“暖砂”后输入框变为 `#f8f4ec` / `#fffdf9` / 空；Chrome 实测设置页套用“海盐”后输入框同步更新、无控制台错误，未点击保存不修改数据库。前端测试共 19 文件 33 项。

- **公开 API 只有建站信息，缺少原始需求里的统计和评论读取。** 原提示词要求不需要账号的 API 能直接读取点赞量、评论等公开数据，但 `/api/v1/public` 之前只有 `/site`，文档也承认统计、排行、搜索仍留在大全量的 `/api/*` 里。现在新增公开 v1：`GET /api/v1/public/videos`（搜索/列表，支持 q/type/limit/offset，返回 next_offset）、`/videos/:id`（复用公开详情，含 local/combined/source 统计）、`/videos/:id/comments`（分页和 new/hot 排序）、`/rank`（双榜和半衰期）；全部不读登录态、走公开 IP 限流和 `Cache-Control: public`，分页/排序/类型参数非法返回中文 400，未公开稿件返回 404。e2e 扩展 `TestHTTPRoutesEndToEnd`，在临时把 `ip_rate_limit` 调到 100 后断言列表能按标题找到新稿件、详情本地点赞 1/评论 1、评论返回“e2e 持久化评论”和 page_size、排行返回正半衰期、limit/type/sort 非法 400、缺失稿件 404，并在 defer 中恢复原限流值；docs/api.md 和 usage 同步完整契约。

- **后台用户列表缺少批量封禁和解封。** 规格要求后台用户支持和稿件一样的批量操作，但之前用户表只有逐行按钮，运营处理一批账号只能一个个点。现在新增 `AdminBulkSetUsersDisabled` 和 `POST /api/admin/users/bulk`：单次最多 100 个，重复 UID 去重，拒绝包含当前管理员自己，先确认所有 UID 都存在再更新，封禁递增 `token_version` 让旧令牌失效，更新与审计日志同一事务；封禁/解封只影响状态确实变化的账号并返回受影响数量。用户表增加复选框列和“全选用户”（当前管理员不可选），选中后出现批量封禁/解封条，成功后清空选择并调用 `loadRef` 刷新当前页。Go 测试覆盖重复 UID 批量封禁 2 个、自封拒绝、含不存在 UID 拒绝且不误改、空列表拒绝和批量解封后全部恢复；`Admin.test.tsx` 新增用例验证全选跳过管理员，提交 `{uids:[9,10],action:"ban"}`，刷新后显示“已封禁 2 个账号”并清空选择。

- **设置页切换账号后旧请求会污染新账号状态。** 密钥、日志、设备、触发规则、分组的加载器只比较组件内递增请求号；切账号后旧操作完成再调用旧闭包的加载器会拿到更大的请求号，用旧 token 响应覆盖新账号的列表。各保存操作失败/成功也没有账号检查，旧账号的删除密钥、添加表情、触发规则、画像弹窗或改密响应会改到新账号的本地状态，生成密钥弹窗甚至会继续显示旧账号明文密钥。现在所有加载器在开始和响应时都校验 `accountUIDRef`/`profileRef`，分组加载和刷新还校验当前 `favorite/follow` 页签及请求号；所有写操作在成功/失败分支都确认账号和画像未变才写本地状态、弹窗、提示或跳转；账号切换 effect 清空密钥明文、密码框、忙碌/错误状态和旧账号列表。`Settings.test.tsx` 新增“账号 A 删除密钥挂起时切到 B，旧请求返回后 B 备注不变且 A 只加载过一次密钥”的回归，测试用 confirm stub 关闭原生弹窗；前端测试共 18 文件 35 项。

- **只能手动填 URL 添加表情，不能从评论/私信收藏他人表情。** 原始需求希望用户看到别人发布的表情就能加到自己的收藏，但正文里的表情只是不可交互的图片，只能去设置页手抄名称和链接。现在 `CommentText` 在收到 `onAddEmoji` 时把非本人公开表情包成带“+”角标的按钮，点击调用现有 `POST /api/emojis` 保存一条私有表情副本，成功后更新当前表情列表并弹出提示；表情选择器立即能用，原公开表情按钮自动变成已拥有图片。`Watch` 和 `Messages` 都接入，保存请求校验当前账号和画像，失败/切账号不会串状态；`ListEmojis` 按名称去重并优先当前画像自己的副本，前端保存成功后也过滤同名旧项，避免选择器出现重复表情；`CreateEmoji` 把同名唯一索引冲突从原始数据库错误改为中文“已经有同名表情了”。Go 测试覆盖重复名称拒绝、另一账号复制公开表情和列表按名称只返回自己的副本；`CommentText.test.tsx` 覆盖点击回调及自己的表情不显示按钮，`Messages.test.tsx` 覆盖私信正文收藏、请求 `{name,url,is_public:false}` 和成功提示；Chrome 路由模拟实测点击后按钮消失、POST 体为私有副本并显示提示。前端测试共 18 文件 37 项。

- **观看页互动按钮可并发重复提交，后端点赞/投币也有竞态窗口。** 快速双击点赞/收藏会发出两次切换请求，后端两个事务都可能看到“未点赞”后同时插入，命中唯一索引返回 500 或把两次想取消的点击变成一次赞；并发投币也理论上能越过 2 枚上限。现在前端 `react` 用 ref 守卫并禁用四个互动按钮，请求期间忽略后续点击，切稿时递增请求代号避免旧 finally 解锁新稿；后端 `ToggleReaction` 事务开头对当前画像行 `FOR UPDATE`，同一画像的互动串行执行，点赞切换和投币计数都基于串行状态。Chrome 路由拦截延迟 POST 实测同步触发 like/like/favorite 三次点击只发出 1 次 `{type:"like"}`，期间四按钮 disabled，放行请求后点赞高亮并显示 7、按钮恢复；控制台无错误，`TestInteractionsFlow` 通过。

- **评论区没有展示作者位置，原始规格只做到用户主页。** 账号已有手动城市和 GeoIP 的 `ip_location`，空间页会展示，但评论和回复只返回作者名与时间。现在 `Comment` 增加 `author_location`、`author_ip_location` 两个可选字段，`CommentsPage` 在拿到当页顶层评论和回复后按去重的 UID 一次查询 `accounts` 并补上位置，避免 N+1，也不改表或 definer 函数；播放页评论元信息显示手动城市和“IP 属地：...”，`comment-meta` 支持窄屏换行。Go `TestInteractionsFlow` 把作者账号设为 `location_city=杭州`、`ip_location=英国 · 英格兰 · 伦敦` 后断言评论列表返回两项位置且其它流程不变；Chrome 路由模拟评论返回位置字段后可见“杭州”和“IP 属地：英国 · 英格兰 · 伦敦”，无横向溢出或控制台错误。

- **评论点赞按钮没有防重复，后端删除/插入也有竞态。** 同一评论快速双击会发两次 POST，两个事务都从删除和插入之间判断状态，可能把取消点成点赞；现在 `Watch` 用 `commentLikeBusy` Set 按评论 ID 拦截重复点击并禁用按钮，切稿清空忙碌集合；`ToggleCommentLike` 也在事务开头对当前画像行 `FOR UPDATE` 串行化。Chrome 路由拦截延迟 POST 实测同一评论连续触发两次点击只发送 1 次请求，期间按钮 disabled、数字保持 2，放行后按钮高亮并显示 5，控制台无错误；Go 评论测试通过。

- **关注作者只能进空间页操作。** 播放页作者行只有主页链接，想关注还要跳到空间再点一次；现在作者名旁增加“关注 / 已关注”胶囊按钮，仅登录用户且非本人稿件时显示。进入稿件时用带 token 和画像的 `/api/users/:uid`（`cache: "no-store"`）读取关注状态，点击调用关注接口并更新按钮，请求期间禁用，切稿递增请求号避免旧响应写进新稿件，失败通过 action-note 提示。Chrome 路由模拟把视频作者改成用户 2 并拦截关注接口：初始“关注”，请求中 disabled，放行后变“已关注”且 `data-active=true`，再次点击回到“关注”；无横向溢出、无控制台错误，没有改动预览数据库。

- **通知页只能翻全部通知，未读多时找起来费劲。** `App.Notifications` 没有未读过滤参数，列表排序也只按 `created_at`，同一时间戳的通知翻页顺序不稳定。现在新增 `NotificationsFiltered(ctx, limit, offset, unreadOnly)` 并在 API 支持 `unread=1/true`，`items` 和 `total` 只统计未读，`unread` 仍返回全局未读数；排序补 `n.id DESC`。前端“通知”页头部增加全部/未读标签并复用方向键切换逻辑，切换筛选回第 1 页清空旧列表；未读筛选下点“全部已读”清空当前列表并显示“没有未读通知”。Go 测试在标记一条已读后断言未读筛选总数和条目都为 3 且没有已读项；`Notifications.test.tsx` 新增用例确认切换到“未读”会请求 `unread=1`、列表只保留未读项，前端测试共 18 文件 38 项。

- **搜索和后台筛选把 `%`、`_` 当通配符。** PostgreSQL `ILIKE` 中用户输入的 `%` 会匹配任意内容、`_` 会匹配任意单字符，搜索“100%”可能把无关稿件全带出来；后台用户、稿件和评论筛选也有同样问题。现在统一用 `escapeLike` 转义反斜杠、百分号和下划线，并在首页/搜索、搜索建议、后台用户/稿件/评论查询里加 `ESCAPE '\'`；首页流、搜索建议、后台列表排序补 `id DESC` 兜底。Go `TestSearchOrderAndPaging` 新增“百分%号_后缀”和“百分X号Y后缀”两份稿件，确认搜索和搜索建议只返回字面匹配的那一份，原有排序和分页测试继续通过。

- **观看历史只能看不能管理。** 用户看过的视频只能一直留在 `/history` 和首页继续观看里，不能移除单条或一键清空。现在后端新增 `RemoveWatchHistory` 和 `ClearWatchHistory`，在同一画像事务里删除 `watch_progress` 并分别写 `watch.remove` / `watch.clear` 审计，保留 `profile_events` 里的播放统计；API 增加 `DELETE /api/me/history/:id` 和 `DELETE /api/me/history`。前端历史页头部增加“清空历史”确认按钮，卡片右上角增加可访问名称的移除按钮，操作成功更新本地计数并弹出提示，账号切换后旧响应不会改动新账号；Go `TestWatchHistory` 覆盖移除、重复移除返回错误、清空计数和列表归零，新增 `History.test.tsx` 覆盖单条移除、清空和提示，前端测试共 19 文件 39 项。

- **源评论作者头像接口有字段但界面没显示。** `SourceComment` 一直包含 B 站返回的 `avatar`，原页面只渲染作者名、时间和点赞数，和“源评论头像与名字最大还原”的要求差一半。现在源评论区每条改为 `AvatarImage` 头像 + 作者/时间/点赞元信息行，外链头像加载失败自动回退首字，正文缩进和元信息换行适配窄屏；没有新增接口请求，`CommentText`/评论数据逻辑不受影响。Chrome 路由模拟视频 4 源评论返回头像 URL 和空头像两条，确认头像图片和首字回退均渲染、元信息可换行、无横向溢出和控制台错误。

- **除评论和通知外，多处分页仍只按时间排序。** 同一事务或同一秒写入的多条观看历史、收藏、分组、私信会话、举报、日志、触发规则、空间投稿、弹幕、备用源和站点地图在没有次级排序键时，翻页可能重复或漏项。现在统一补稳定兜底：历史/继续观看 `video_id DESC`，收藏 `e.id DESC`，分组 `g.id ASC`，私信会话 `c.id DESC`，举报/日志/审计导出/触发规则/空间投稿/站点地图 `id DESC`，画像/备用源/弹幕 `id ASC`，会话 `created_at DESC, id DESC`；Go `internal/app` 和 `internal/api` 测试通过。

- **举报提交和通知全部已读缺少同步防重复。** 举报表单按状态禁用按钮但连续 submit 仍可能进入两次请求；“全部已读”在请求期间按钮可用，连续点击会发多次 POST，切账号后旧响应还可能清空新账号未读列表。现在 `ReportDialog` 增加 `submitBusy` ref，重复 submit 直接忽略；`Notifications` 增加 `readingAll` 状态、`readAllRequest` 请求号，请求中按钮禁用并显示“处理中”，返回时同时校验账号、画像和请求号。新增 `ReportDialog.test.tsx` 覆盖重复提交只发一次、请求体和关闭回调；`Notifications.test.tsx` 首屏全部已读用例补连续点击只发一次请求的断言；前端测试共 20 文件 40 项。

- **排行榜只给一个黑盒热度数字，用户看不到构成。** 双榜页面原来只有名次、封面、标题和热度条，无法判断排名来自哪些互动。现在每行增加热度构成展开按钮，展开后列出本站统计的点赞、评论、收藏、投币、转发、播放六项并说明本站榜/合计榜口径，带展开动画和旋转箭头，切换榜单自动收起；移动端明细三列换行。新增 `Rank.test.tsx` 验证按钮 `aria-expanded`、明细和说明展开/收起，前端测试共 21 文件 41 项。

- **密码可见性入口不统一且无障碍名称不随状态变化。** 登录和注册页各自实现眼睛按钮，显示密码后 `aria-label` 仍是“显示密码”，建站引导、设置页邮箱当前密码和修改密码弹窗则没有可见性开关。现在抽出 `PasswordInput` 组件，统一密码输入、眼睛图标和“显示密码/隐藏密码”的 `aria-label`、`aria-pressed`、`title`，登录、注册、建站引导、设置页邮箱密码和修改密码三处密码框全部复用；设置页邮箱密码加紧凑宽度避免挤压邮箱输入。`ui.test.tsx` 新增切换测试，Chrome 实测登录页和设置页修改密码弹窗切换 type 与按钮名称、无布局溢出；前端测试共 21 文件 42 项。

- **空间编辑有未保存改动时关闭会直接丢失。** 弹窗取消和 Esc 原来直接 `setEditOpen(false)`，改了简介或主题后误触关闭就没了；编辑中保存请求未完成时也允许关闭。现在 `closeSpaceEditor` 在有未保存改动时用确认框拦截，保存中直接忽略关闭并禁用取消按钮。`Space.test.tsx` 新增用例：修改简介后 confirm 返回 false 时弹窗保留，返回 true 时关闭；前端测试共 21 文件 43 项。

- **收藏和点赞列表没有搜索入口，内容多了只能翻页找。** 原来 `/api/me/library` 只有类型和分组筛选，前端也只有分组圆片。现在接口新增 `q` 参数，在标题、作者和简介上做转义后的字面 ILIKE 匹配，并与分组、分页共用同一过滤条件（列表和总数口径一致）；前端页面增加搜索框，输入停顿 220ms 自动请求，清空按钮、Esc 清空、账号或画像切换时复位，无结果时给出明确空态和“清除关键词”按钮，页头显示匹配数量。`TestLibrary` 覆盖命中和无结果，`Library.test.tsx` 覆盖搜索请求、空态、清除和 Esc；前端测试共 21 文件 44 项。

- **播放倍速每次打开新稿件都会回到 1x。** Video.js 和原生 HLS 播放器默认不持久化倍速，用户习惯了 1.5x 后每条视频都要重选。现在增加 `lib/playback.ts` 统一校验和读写本机 `hili.playback_rate.v1`，倍速变化时自动保存，播放器挂载后恢复，并在 `loadedmetadata` 再补一次防止被播放器初始化覆盖；回到 1x 时移除键，越界和损坏值回退 1x，不影响 DASH 清晰度记忆。`playback.test.ts` 覆盖范围校验、存取、清理和损坏值；前端测试共 22 文件 47 项。

- **令牌在使用中过期后页面只会不断报“请求失败”，不会回到登录页。** 原来只有应用启动时的 `/api/me` 刷新会处理 401，后续操作收到 401 只抛出错误。现在 `request` 在请求携带令牌且响应为 401 时广播 `hili:unauthorized`，会话层按令牌精确移除失效账号并回退到其他本机账号或未登录，受保护页面由路由守卫跳登录页；登录页读取一次性提示显示“登录已过期，请重新登录”。`api.test.ts` 覆盖带令牌广播和无令牌登录失败不广播；前端测试共 23 文件 48 项。

- **手机端搜索没有搜索建议和最近搜索，与桌面端不一致。** 桌面顶栏有防抖建议、最近搜索、上下键选择和清除，手机展开搜索条却只有纯输入框，建议只在桌面 `searchOpen` 为真时请求。现在建议请求同时响应手机搜索打开状态，手机搜索条下方渲染同一套建议/最近搜索面板，补独立 `mobile-search-option-*` ID、`role=combobox/listbox/option`、`aria-expanded`、`aria-activedescendant`，支持方向键、Enter 选中、Esc 关闭并回焦搜索按钮，最近搜索可清除；打开一侧会收起另一侧避免重叠。Chrome 390 触控模拟覆盖建议、键盘选择、跳转、最近搜索、清除和 Esc，无溢出和报错。

- **私信发送状态是一个全局布尔值，切换对话会被旧请求锁住。** 原来 `sending` 对所有对话共用，发给 A 的请求还没返回时切到 B，B 的发送按钮一直是“发送中”禁用，旧请求 finally 还会无条件把状态关掉；同一轮渲染内重复 submit 也缺少 ref 守卫。现在用账号、画像和目标用户组成发送键，`sendingRef` 拦住同一对话的重复提交，界面按当前对话的键计算禁用状态，每个请求结束时只移除自己的键。`Messages.test.tsx` 新增重复提交只发一次和旧对话挂起时仍可给新对话发送两项回归；前端测试共 23 文件 50 项。

- **从通知点进旧评论时，如果评论不在第一页就定位不到。** 通知链接带 `?comment=ID`，但播放页只拉第一页评论，目标评论在后面的页时滚动 effect 永远找不到元素，也没有提示。现在新增 `shouldLoadAnchorPage` 判定：当带目标评论、未找到、还有更多、未在请求中且页数小于 5 时自动调用加载更多，找到后滚动到视口中间并高亮；加载完或达到上限即停止，避免目标被删除时无限请求。`commentAnchor.test.ts` 覆盖已加载判定与各停止条件；Chrome 路由拦截实测自动请求第 2 页后目标评论出现并高亮。

- **未登录访客打开首页会被直接踢去登录页，无法浏览和搜索。** 路由守卫的白名单只包含认证页、播放页、空间、排行和关于，首页 `/` 被当成受保护页面，和“未登录不能互动但可以浏览”的定位冲突。现在把公开路径判断抽到 `lib/routes.ts`，首页加入公开白名单，投稿、收藏、私信、设置、后台等仍要求登录并带 `next` 回跳；`routes.test.ts` 覆盖公开与受保护路径。Chrome 无登录态实测首页信息流、匿名搜索、进入播放页和点投稿跳转登录均正常，无控制台错误。

- **未登录用户在公开播放页点举报，弹窗能填原因但提交被静默忽略。** `ReportDialog.submit` 在没有当前账号时直接 return，按钮仍可点，用户不知道要登录。现在弹窗检测到未登录时直接显示“登录后才能提交举报。”，提供取消和 `去登录` 链接，`next` 带上当前路径和查询参数，登录后回到原页面；已登录流程和重复提交防护不变。`ReportDialog.test.tsx` 新增游客态断言和回跳地址检查；前端测试共 25 文件 55 项。

- **评论框缺少键盘发送，回复失败提示出现在页面顶部的评论框下方。** 写评论只能点按钮；回复请求失败时 `setCommentError` 让错误显示在评论表单底部，回复表单位于评论区深处时用户看不到。现在评论与回复文本框支持 `Ctrl/⌘ + Enter` 提交（忽略输入法组合和长按重复），回复框支持 Esc 取消并把错误改为独立的 `replyError` 显示在回复表单内，切稿、取消、重新打开回复都会清空；快捷键帮助和评论工具栏补提示。Chrome 路由拦截实测顶层评论、带父评论 ID 的回复、回复内错误提示和 Esc 关闭，控制台无错误。

- **视频发布的覆盖标题、封面、作者和简介没有服务端长度与 URL 校验。** 文字稿有 120 字标题、300 字简介和 HTTP(S) 封面校验，但解析发布的覆盖字段直接 `pick` 入库，超长标题或 `javascript:` 封面会被写进稿件快照，并可能进入详情头图和 Open Graph。现在抽出 `normalizePublishOverrides`，统一 trim、空值回退源信息，限制标题 200 字、简介 5000 字、作者名 100 字、封面必须是 2048 内的 HTTP(S) 链接；`PublishVideo` 在解析前校验，`PublishParsed` 在事务前再校验。`TestPublishOverridesValidation` 覆盖合法 trim、空值回退、超长和非法封面；发布页输入补 `maxLength` 和简介字数显示。

- **源平台视频发布后无法再修改本站展示的标题、封面、作者和简介。** 文字/图文稿有编辑页，视频稿只有发布前的一次性覆盖；写错标题或想换封面只能重新发布。现在新增 `video_meta.go` 和 `GET/PATCH /api/videos/:id/manage`，仅稿件上传者可编辑视频稿件的四个展示字段，空封面/简介/作者回落已存源平台字段，校验和发布覆盖字段一致，并在同一 RLS 事务里写 `video.update` 审计。播放页自己的视频新增“编辑”链接，新页面 `/publish/video/:id` 提供源平台信息卡、一键恢复源信息、封面实时预览、撤销改动、未保存关闭确认和 `Ctrl/⌘ + Enter` 保存。Go `TestVideoMetaFlow` 覆盖字段保存、回落、非法值、越权和审计；`EditVideo.test.tsx` 覆盖加载保存、恢复源信息/撤销、重复提交和非法 ID；前端测试共 26 文件 59 项。

- **弹幕输入框连续回车会在请求期间重复提交。** 发送按钮虽然会禁用，但表单回车仍能再次 submit，两次请求都写入数据库，后一条还会让前一条响应因请求号过期被丢弃。现在增加 `danmakuBusyRef`，同一稿件发送中直接忽略重复提交，切稿重置忙碌标记且旧请求 finally 不会解锁新稿件；Chrome 路由拦截延迟实测两次回车只发一次 POST。

- **观看历史是一整块平铺卡片，看不出哪些是今天看的。** 历史接口返回 `updated_at`，前端却完全没用。现在新增 `groupHistoryByDay`，按本地日期把卡片分组并显示“今天 / 昨天 / 具体日期 / 更早”标题和细分隔线，保持接口返回顺序，单条移除后空组自动消失；`history.test.ts` 覆盖今天/昨天/跨年/非法日期标签和同天合并顺序，前端测试共 27 文件 61 项。

- **点通知要等已读接口返回才跳转，网络慢时像卡住。** `openItem` 原来 `await` 已读 POST 后才 navigate，接口慢或失败重试期间页面停在通知列表；若等待期间切走账号还会直接不跳。现在点击立即按通知类型跳转，已读请求在后台进行并用 `readingIDs` 防止重复提交，成功后才刷新徽标和列表状态，失败保持未读，不再有“已读响应决定跳不跳”的竞态。`Notifications.test.tsx` 改为 4 项，覆盖已读挂起时立即跳转、带正确令牌，以及已读失败仍打开目标；前端测试共 27 文件 62 项。

- **“加载更多”连续点击可能跳页或重复追加。** 列表按钮只在渲染后禁用，同一帧内双击会触发两次 `setPage/offset`，首页和列表可能直接跳过下一页，评论和源评论则可能重复请求同一页并追加重复项；切换筛选/排序时旧分页请求的 `finally` 还可能把新列表的加载状态提前关掉。现在首页/搜索、收藏/点赞、历史、通知、空间投稿/关注粉丝、播放页评论和源评论都加同步 ref 守卫，切筛选/账号/画像/排序/空间时复位，评论和源评论 finally 只在请求号/稿件仍匹配时解锁。`Library.test.tsx`、`History.test.tsx`、`Notifications.test.tsx` 新增双点只请求一次回归，Chrome 路由拦截实测首页和评论双点加载更多只发一次下一页请求；前端测试共 27 文件 65 项。

- **写文字或图文时刷新或误关页面会丢掉整篇未发布内容。** 评论和空间编辑都有本机草稿，唯有 Markdown 长文发布页没有。现在新建稿件自动把类型、标题、封面、简介、正文和定时时间同步写入 `hili.post_draft.v1.<uid>`，按账号隔离；进入页面自动恢复并显示提示，提供“丢弃草稿”，发布成功或“再写一篇”清掉本地草稿，编辑已有稿件不覆盖新建草稿。`PublishPost.test.tsx` 新增草稿恢复、编辑同步保存、丢弃和发布成功清理断言；前端测试共 27 文件 67 项。

- **空间里的关注、拉黑、分组和排序失败时没有任何提示。** 这些操作的 `catch` 全是空块或注释，用户点了关注或换了分组，失败后状态悄悄回退，看起来像操作没生效。现在空间页接入统一 toast：关注、行内关注、拉黑、分组保存、排序切换、投稿和关注/粉丝加载更多失败都会在仍停留当前空间/请求时为最新时显示服务端错误或中文兜底提示，排序失败仍恢复“最新”和上一页。`Space.test.tsx` 新增关注失败 toast 回归；前端测试共 27 文件 67 项。

- **关注、拉黑和分组的按钮只有渲染后才禁用，同一帧双击可能重复提交或乱序覆盖。** 空间顶部关注、行内关注、拉黑、分组保存和播放页作者关注都只是“state 更新后禁用按钮”，且部分响应只判断空间 UID，账号切换后仍可能写状态；分组下拉保存期间可继续切换，旧响应会把新选择覆盖。现在全部加同步 ref 守卫，关注请求返回与 finally 校验目标空间、账号、画像，拉黑和分组保存期间禁用对应控件，分组按目标跟踪进行中请求。`Space.test.tsx` 新增同一帧双点只发一次关注请求回归（4 项），Chrome 实测延迟关注请求下双点只发一次；前端测试共 27 文件 68 项。

- **通知列表只显示日期，当天的动态看不出先后。** 原来每行右侧统一 `toLocaleDateString`，今天的通知也只写日期。现在新增 `formatRelativeTime`，一小时内显示“刚刚/N 分钟前”，24 小时内显示“N 小时前”，再往前显示“昨天/月日/年月日”，`title` 保留完整本地时间；`time.test.ts` 覆盖各级时间边界、未来时间、跨年和非法输入。Chrome 路由拦截一条当前时间通知实测显示“刚刚”，桌面和 390 宽无溢出；前端测试共 28 文件 70 项。

- **设置页日志只翻译了早期 23 个动作，后来新增的视频、评论、关注、私信、弹幕、触发规则和后台审计都显示原始英文 key，筛选也选不到。** 例如 `video.update`、`comment.create`、`user.follow` 在表格里直接露出代码，日志筛选只有账号和少数管理动作。现在把后端全部 50 余个审计动作按“账号与安全 / 内容与互动 / 管理与站点”分组配置中文名，筛选下拉用 optgroup 展示全部动作；日志“对象”列把 `video/comment/user/trigger_rule/report/...` 翻译为中文。`Settings.test.tsx` 新增三组筛选、`admin.user_bulk_disable` 等选项和 `video.update` 行翻译断言；前端测试共 28 文件 71 项。

- **后台管理按钮没有全局忙碌守卫，双击会重复提交封禁、隐藏、删除或处理举报。** 多个后台写操作在请求返回前仍可再次点击，第二次可能触发重复审计、404 错误提示或重复导出。现在后台统一用同步 `runMutation` ref 守卫包住确认框和请求，所有写操作与导出一次只跑一个；全站设置保存也补 `saveBusy` ref，防止同一帧重复 PATCH。`Admin.test.tsx` 删除评论用例补连续点击只发一次 DELETE 的断言；前端测试共 28 文件 71 项。

- **评论时间用完整日期时间字符串，长且难扫读。** 播放页评论原来显示 `2026/12/19 12:00:00`，在窄屏元信息行里很占地方。现在本站评论和源评论复用 `formatRelativeTime` 显示“刚刚 / N 分钟前 / N 小时前 / 昨天 / 月日 / 年月日”，保留 `dateTime` 与完整本地时间 `title`，源评论仍保留“时间 · N 赞”；Chrome 路由拦截评论实测渲染相对时间和完整时间属性。

- **收藏/点赞页的搜索词和分组只在组件状态里，刷新或从详情返回就丢。** 页签已经同步到 URL，但搜索和分组没有，用户搜索后点开视频再后退又回到未筛选列表。现在 `q` 和 `group` 同步进查询参数：防抖后写回搜索词、点分组写回分组、切页签保留参数，浏览器前进后退和深链打开都会恢复输入框和筛选，切账号或画像清掉这两个参数。`Library.test.tsx` 新增深链初始值、搜索写 URL、分组写 URL 和清空搜索回归；Chrome 实测刷新保留和控件同步；前端测试共 28 文件 72 项。

- **文字/图文正文只有原始 Markdown 输入框，发布前看不到排版效果。** 服务端已有 goldmark + bluemonday 渲染链路，但前端只能盲写，图片和表格是否正常要发布后才知道。现在新增 `POST /api/posts/preview`，用与保存相同的 `markdown.Render` 过滤并限制 100KB，返回 HTML 和图片数量；发布/编辑页正文区加“编辑 / 预览”页签，预览 250ms 防抖、有更新中状态和错误提示，空正文有说明，预览 HTML 继续走 `.prose` 样式。Go `TestPreviewPostMarkdown` 覆盖脚本/事件属性过滤、图片计数、空正文和超长拒绝；`PublishPost.test.tsx` 覆盖预览请求、加载态、渲染和切回编辑；Chrome 实测真实接口下标题与加粗正确渲染、脚本标签被丢弃；前端测试共 28 文件 73 项。

- **核心页面加载态和错误态不一致，失败时只能刷新整页。** 首页有卡片骨架，但收藏、历史、通知和播放页只显示一行“正在读取”；读取失败时首页、收藏、历史、通知、空间、稿件详情和统计页只给一行错误文字或返回首页链接，没有重试入口，网络抖动后用户必须手动刷新。现在抽出 `Feedback.tsx`，统一 `CardGridSkeleton`、`ListRowsSkeleton` 和带 `role="alert"` 的 `LoadError`，首页、收藏、历史、通知、播放页、空间、统计页都接入对应骨架和原地重试；`Feedback.test.tsx` 和 `Library.test.tsx` 覆盖骨架、错误角色和重试恢复，Chrome 拦截首页 503 后点重试恢复列表。

- **Toast 错误没有 alert 语义、不能手动关闭，手机上还可能压住底部导航。** 错误提示原来是 `role="status"` 且 3.2 秒后才消失，小屏固定在底部 20px 与 58px 底部导航重叠。现在错误用 `role="alert"`、普通消息用 `role="status"`，新增“关闭提示”按钮和重新计时的自动隐藏，960px 以下 toast 固定在底部导航上方并左右留边；`ui.test.tsx` 覆盖角色和关闭，Chrome 实测关注失败 toast 的 `role=alert` 和关闭行为。

- **空间编辑器与设置页的背景输入只给出格式要求，没有实时校验和取色器，错误要到保存后才暴露。** 两层页面各自维护裸文本输入，用户不知道 `#fff`、`rgb()`、图片 URL 哪些会被后端接受，想改个颜色也只能手打。现在抽出 `isValidSpaceBackground` / `isSpaceImageBackground` / `normalizePickerColor` 与同一套服务端正则，空间编辑器和设置页的三个背景层都带色块预览、原生取色器、`aria-invalid`、就地格式错误提示，格式错误时保存按钮禁用；后台仍保留权威校验。`spaceThemes.test.ts`、`Space.test.tsx`、`Settings.test.tsx` 覆盖校验、3 位色值补全、图片切换和按钮状态，Chrome 实测无效输入禁用保存、`#abc` 取色器显示 `#aabbcc`、选色同步写回输入框。

- **收藏分组下拉在移动请求进行中仍可操作，连续选择可能乱序。** 原 `assignGroup` 只有请求序号防旧响应覆盖，下拉本身不锁定，用户连选两个分组会并发发出请求且没有成功反馈。现在请求期间禁用对应下拉并用同步 ref 拦住重复移动，成功后弹出轻提示，失败保留原位和错误文案；`Library.test.tsx` 新增挂起请求期间禁用和二次修改不发请求回归。

- **“我的”页概览计数失败后会永远显示“正在读取”，排行加载失败只能刷新整页。** `Me` 用 `Promise.allSettled` 但失败结果保持 `null`，界面分不清“加载中”和“失败”；`Rank` 错误只渲染一行红字。现在 `Me` 分别记录失败项，显示“暂时读不到”和“部分概览数据没有读到。”提示条及“重新读取”按钮，重试回到加载并刷新全部计数；`Rank` 接入 `LoadError` 重试。`Me.test.tsx`、`Rank.test.tsx` 新增失败与重试回归；前端测试共 30 文件 85 项。

- **首屏加载存在串行瀑布：会话要等 site 再等 me，首页还要等懒加载 chunk。** `SessionProvider` 串行 `await /api/site` 和 `/api/me`，渲染后才请求 Home chunk，再才请求列表；播放页也要等详情返回后才开始加载 282KB 的 Player chunk。现在 site/me 并行（Chrome 延迟实测开始差 2ms），Home 同步打包省掉单独请求，播放页进入即并行预取 Player chunk（详情延迟 700ms 时播放器 chunk 已开始），Shell 导航/铃铛/账号菜单在悬停、聚焦、触碰时预取路由 chunk，登录后空闲再预加载排行/投稿/私信/我的/设置，游客预加载排行/关于，并尊重 saveData；`preload.test.ts` 覆盖路由映射，Chrome 实测点击预加载后的排行约 196ms 出标题。

- **首屏封面全部懒加载，LCP 图片优先级不足。** `VideoCard` 所有封面都是 `loading="lazy"`，首屏前四张也延后；现在新增 `priority`，首页/收藏/空间前四张和首页继续观看首张以及榜单前三用 `eager` + `fetchPriority="high"`，其余保持懒加载；`VideoCard.test.tsx` 新增断言，Chrome 模拟 6 张卡片确认前 4 高优先、后 2 懒加载。

- **每次页面启动 `/api/site` 都执行一次账号表 count。** `SetupRequired` 先查 `SELECT count(*) FROM accounts` 再读设置，正常站点每次首屏都多一次数据库查询。现在先读缓存里的 `setup_completed`，已完成站点直接返回，仅在未完成或首次建站时计数；全量 Go 测试和建站接口保持不变。

## 仍然存在的风险

### 高

- **预览库不是安全验证环境。** PGlite 所有连接都是超级用户，RLS 被绕过。生产行为以 CI 的 Postgres 18 测试为准。
- **XSS 面剩 JWT 存储与样式边界。** Markdown 已在服务端渲染并过滤，空间自定义 CSS 已进 iframe 沙盒；JWT 仍在 localStorage，站点还允许内联样式，后续要评估收紧 CSP。
- **API Key 校验开销。** 每次调用两次 argon2id（约 100ms）。失败请求现在按 IP 计数，1 分钟 20 次失败后直接返回 429，不再进入 argon2，降低 CPU 消耗攻击面。
- **go-ytdlp 自动下载二进制。** go-ytdlp v1.6.1 固定 yt-dlp 2026.11.23 并默认校验下载文件；生产可设 `HILI_YTDLP_PATH` 指向预装二进制，完全跳过下载。

### 中

- **yt-dlp 代理防护依赖子进程遵守 `--proxy` 与环境变量。** 当前通过本地 `guardProxy` + 最小化环境强制其 HTTP/HTTPS 连接，常见提取器会走代理；若未来引入绕过代理的原生扩展，仍需在容器/网络层做出口隔离，且部署时不要把 `HILI_YTDLP_PATH` 指向不可信脚本。
- **限流是单实例内存窗口。** 账号/IP 限流在单进程内有效且 map 有上限；多实例部署需要 Redis 或网关层共享限流，否则总请求额度会按实例数放大。
- **`profile_comments` 和 `danmaku` 对 `hili_app` 是公开读。** 这是产品要求（未登录能看），但应用层查询必须继续按 `video_id` 过滤，不能列出全表。
- **`accounts` 的 UPDATE 授权已收窄。** `hili_app` 只能更新账号名、密码哈希、设置、空间字段等列，`uid`、`is_admin`、`created_at` 不可改。
- **搜索已使用 tsvector 召回和 trigram 索引。** 查询先把标点规范成空格再用 `plainto_tsquery('simple')` 匹配 `search_vec`，`ts_rank_cd` 在同层内排序；标题/简介/作者都补了 trigram 索引。中文没有分词词典时仍以字面包含为主，装了 zhparser 后可换词典不动接口。
- **无限流/分页上限。** 列表接口有 limit 上限 48；日志 100；评论 100。可以接受，但缺少基于游标的分页。
- **全局写超时已收紧。** `WriteTimeout` 设为 90 秒，`/api/stream/*` 和 `/api/manifest/*` 在请求内清除写期限；慢客户端仍建议由反向代理兜底。
- **解析预览缓存在内存里。** 10 分钟、账号绑定、一次性 token，单实例够用；多实例要换 Redis 或数据库。
- **依赖升级自动化。** 已有 `package-lock.json` 和 `npm ci`；新增 `.github/dependabot.yml`，每周检查 Go 模块、`web` npm 依赖和 GitHub Actions，minor/patch 分组减少 PR 噪音，主版本单独提 PR。CI 会继续跑 `govulncheck`、`npm audit`、测试和构建把关。

### 低

- **预览站用 PGlite 19.0。** 生产要求 PostgreSQL 16+，CI 用 18。版本差异不大，但不能把预览当兼容性证明。
- **背景值只允许颜色和 http/https 图片。** 渐变、base64、CSS 变量都不允许，避免样式注入。
- **评论只支持一层回复。** 二层回复直接拒绝；更深楼层需要改数据模型和展示方式，暂不做。
- **新表依赖 definer 函数读跨画像数据。** 通知、作者统计、评论点赞计数和关注列表都绕不开 RLS，读取必须带画像事务或走只返回计数的 definer 函数，否则结果会是 0。测试覆盖了两个画像和匿名读取。

## 性能观察

- 当前构建：入口 JS 约 320KB 原始 / 100.9KB gzip，全局 CSS 约 124KB / 22KB gzip；Watch 路由 chunk 约 37KB / 11.3KB gzip；Player 主 chunk 约 282KB / 81KB gzip（含 Video.js/中文语言包），其 CSS 约 86KB / 10KB gzip；DASH 适配器和 dash.js 按需拆成约 876KB / 260KB gzip，只在 DASH 稿件的播放页加载；hls.js 拆成约 597KB / 186KB gzip，只在 HLS 播放时加载。首屏 JS+CSS 约 123KB gzip，低于 200KB gzip 预算。
- 首屏关键路径：HTML 静态骨架先出画 → `boot.js` 预取 site/me/feed 或视频详情 → 主包执行 → 首页消费预取响应直接渲染；路由深链由服务端 manifest 注入 modulepreload 与主包并行。本地 Chrome 实测首页/设置页业务请求比上轮提前约 0.4–0.8s（慢网模拟首个 API 约 0.8s，静态骨架拦截主 bundle 1.1s 时 FCP 188ms）。外部封面图（picsum/B 站/YouTube）延迟仍主导 LCP 波动，属于第三方资源，后续可评估同源封面缓存。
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
