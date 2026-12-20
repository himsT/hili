# 开发进度与 TODO

状态标记：`[x]` 已落地并通过 CI；`[~]` 代码落地但缺真实环境验收；`[ ]` 未做。

## 当前能做

- 建站、注册、登录、多账号、画像、双密钥、设置、日志、后台配置。
- 发布源链接、解析、入库、公开详情、公开列表、搜索、MPD、受控流代理。
- 点赞、收藏、投币、转发、观看者状态、评论、相关推荐。
- 用户空间默认版：头像、简介、三层背景、投稿列表、编辑入口。
- B 站公开 API 兜底与 DASH SegmentBase；YouTube 直链解析。
- 白色极简前端，桌面侧栏 + 手机底部导航，Video.js 10 播放器。
- CI：Go 检查、Postgres 迁移、RLS、发布/互动/空间测试、前端构建。

## 安全专项（本轮审计）

审计发现先记录在此，按优先级修复并逐项验收：

- [x] 受信代理与真实客户端 IP：Gin 默认信任任意 `X-Forwarded-For`/`X-Real-IP`，可伪造 IP 绕过登录/公开接口/密钥失败限流并污染审计和会话 IP。新增 `server.trusted_proxies` / `HILI_TRUSTED_PROXIES`，默认不信任任何代理（`SetTrustedProxies(nil)`），仅信任显式 IP/CIDR；非法配置启动时安全回退为空；`c.ClientIP()` 只取直连 RemoteAddr 或受信代理链。验收：`config_test.go` 覆盖空/合法/非法配置与 env 覆盖；`security_http_test.go` 覆盖默认忽略伪造头、受信代理生效、伪造头无法绕过 429 限流。
- [x] 访问日志与 panic 日志脱敏：替换 Gin 默认 Logger（会记录完整 `?query`），`accessLog` 只记录方法、路径（截断、不含查询串）、状态码、耗时、请求 ID 和客户端 IP；`recoverPanics` 不再使用会 dump 全部请求头的 Gin Recovery，只记录方法/路径/panic/堆栈并返回统一 500。邮件验证/重置链接 token、查询词、API Key 和 Authorization 不再进日志。验收：`security_http_test.go` 覆盖 `/reset-password?token=secret` 日志无 token/查询、panic 日志不泄漏 Authorization/X-Api-Key/query；正常请求日志可读。
- [x] JSON 请求内容类型与 CSRF：`bind` 强制 `Content-Type: application/json`（也接受 `application/*+json`，允许参数），缺失或非 JSON 返回 415 `unsupported_media_type`，阻止跨站表单和 `no-cors` `text/plain` 对 `/api/setup`、认证和写接口的 CSRF；前端带 body 请求已统一发送 JSON 头。验收：`TestBindRequiresJSONContentType` 覆盖 text/plain、缺失、charset 和 +json；e2e 覆盖 `text/plain` 登录与表单 setup 返回 415、正常 JSON 登录与全部 API 测试通过。
- [x] 备用源接口补齐画像上下文：`/api/videos/:id/sources` 增删路由缺 `currentProfile` 解析，导致 App 收到 `uuid.Nil`，审计日志外键失败且日志无法归到正确画像。抽出 `resolveRequestProfile`（显式解析 `X-Profile-Id`，不在外部解析期间持有事务），publish/备用源增删共用，非上传者仍 404。验收：`TestHTTPRoutesEndToEnd` 新增 HTTP 级测试验证用 stub 源发布、添加/删除备用源成功且 `audit_logs` 落在默认画像；全量 Go 测试通过。
- [x] 外部源元数据 URL 与长度边界：统一 `source.SafeExternalURL`（仅绝对 http/https、禁止 userinfo、2048 上限）清洗 yt-dlp/B 站返回的封面、头像、音乐 URL 和全部流 URL，拒绝 `javascript:`、`data:`、`file:`；截断标题 200、简介 5000、作者 100、简介 500、ID/platform，B 站头像/封面同样清洗；`PublicVideo` 读取旧快照时再次过滤 source URL、author_avatar 和 music_url；前端新增 `lib/url.ts` 的 `isSafeHttpUrl`，Watch 对 `source_url`、`music_url`、`source.author_avatar` 做 http(s) 兜底。验收：`parse_test.go` 新增恶意 URL/超长文本/非法流用例，`bilibili_test.go` 覆盖 `httpsURL` 与源评论头像过滤，`url.test.ts` 覆盖前端安全 URL 判断。
- [x] 媒体代理响应头与 B 站 curl 加固：新增 `media.SafeMediaContentType`，`/api/stream` 只保留白名单音视频类型（video/mp4、webm、mp2t、ogg、quicktime、matroska 及对应 audio），`text/html`、`image/svg+xml` 等一律按 kind 回落，防止同源 HTML/SVG 注入；B 站 curl 兜底去掉 `-L`，加 `--proto =https`、`--max-redirs 0`、`--` 终止选项，Cookie 通过 stdin `-K -` 配置传入不出现在进程参数；短链解析前调用 `netguard.ValidateURL`。验收：`proxy_test.go` 覆盖内容类型允许/回落；`bilibili_test.go` 覆盖参数不含 `-L`/Cookie、配置转义和恶意 URL 过滤。
- [x] SSRF 特殊地址段与 yt-dlp 出口防护：`netguard.IsBlocked` 改为 IPv4/IPv6 CIDR 列表（新增 CGNAT、benchmark、文档、保留、组播、NAT64、6to4/Teredo、IPv4-mapped 等）并保留公网反例测试；新增 `source.guardProxy` 本地 HTTP/CONNECT 代理，所有 yt-dlp 请求经 `--proxy`、代理环境变量（禁用父环境继承）强制走 `netguard.SafeDialContext`，TLS CONNECT 和 HTTP 转发都拒绝内网/特殊地址，防 DNS rebinding 和重定向绕过。验收：`guard_test.go` 覆盖新网段和 `::ffff:127.0.0.1` 等绕过；`ytdlp_test.go` 覆盖 CONNECT 内网 403、阻塞 dialer 403、伪造可执行文件收到 `--proxy` 和强制代理 env。
- [x] 凭据回收：密码重置在撤销全部会话之外清空两把 API Key 哈希、备注和时间戳，审计只记录 `api_keys_revoked`；前端 `logout` 在清理本地状态前通过 `fetch(..., keepalive: true)` 调用 `DELETE /api/me/sessions/:session_id` 撤销当前服务端会话（设置页已自行撤销当前设备时传 `remote=false`，失败不阻塞本地退出）。验收：`TestEmailVerificationAndPasswordReset` 新增重置前签发并认证两把 Key、重置后认证失败且密钥元数据全部清空；类型检查与全量前端测试通过。
- [x] 权限与导出细节：`PATCH /api/v1/settings` 补 `requireVerifiedEmail`，邮箱变更未验证时 API Key 只可读不可改设置；`csvSafe` 检查前导空白/控制字符后的 `= + - @ \t \r` 并统一加 `'` 前缀防公式注入。验收：`TestEmailVerificationHTTP` 覆盖签发 Key→改邮箱未验证→v1 写设置 403 `email_unverified`；`audit_export_test.go` 覆盖危险单元格。
- [x] 滥用防护与配置：新增 `accountRateLimit` 按账号 UID 限流，解析 10/分钟，视频/文字发布 20/分钟，评论与弹幕 30/分钟，私信 30/分钟，举报 20/分钟，互动 120/分钟，响应 429 + `Retry-After: 60`；limiter map 上限 10000 key，超限先清理过期再淘汰并测试；`config.Validate` 校验 trusted proxies、`base_url` 为 http(s) 且无凭据/查询/片段，并拒绝 `release` 模式使用 `mail.mode=log`。验收：`middleware_test.go` 覆盖账号隔离限流与 map 上限，`config_test.go` 覆盖新校验；全量 e2e/Go 测试通过。
- [x] 密钥隔离与残留审查：HLS 签名使用 `sha256("hili-hls-signing-v1:" + jwtSecret)` 派生子密钥，不再直接复用 JWT 密钥；`PublicVideo` 和前端 Watch 的输出 URL 再做白名单过滤；检查确认安全头/CORS/no-store 保持，记录 HLS 签名 URL 切换后旧链接失效需由新清单重新签发的兼容影响，以及依赖扫描/Dependabot 残余风险。验收：`TestHLSKeyIsSeparatedFromJWTSecret` 与既有 HLS 测试通过，文档记录决策。

安全专项验证：Go `vet` 与全量测试通过（本机跳过 RLS，CI Postgres 18 覆盖），前端 34 文件 126 项测试、`tsc --noEmit`、`check-images`、`check-contrast` 通过；Chrome 实测 JSON Content-Type 拒绝、伪造代理头限流不可绕过、重置链接日志无 token、退出账号撤销服务端会话。未改动数据模型；HLS 签名子密钥切换会让旧签名链接失效，但播放页会重新拉取清单签发。

## 安全专项（第二轮审计）

继续按“先记录发现，再逐项修复和验收”推进：

- [x] 日志注入与请求 ID：`safeLogPath` 现在逐字符替换控制字符（含 percent-encoded 换行）并限制长度，`X-Request-Id` 只接受 1–64 位字母、数字、`.`、`_`、`-`，其余生成 UUID；访问日志和 panic 日志保持单行且不回显恶意请求 ID。验收：`TestRequestIDAndAccessLogSanitizeControlChars` 覆盖恶意请求 ID 和 `/boom%0Aforged` 单行日志。
- [x] 审计 IP 归一化：新增 `normalizeAuditIP`，`LogTx`/`LogAdmin`/建站/后台设置写 `audit_logs` 前统一 `net.ParseIP` 校验，非法值写 NULL；补 `TestNormalizeAuditIP`。
- [x] JSON 请求体严格解析：`bind` 在首个 JSON 值后继续 `Decode`，尾随第二个对象或垃圾返回 400 `invalid_body`，空白尾随仍允许；补 `TestBindRejectsTrailingJSONValues`。
- [x] 密码重置/建站防 CPU 放大与令牌回收：`ResetPassword` 先做便宜的令牌+启用状态检查，再计算 argon2，事务内消费令牌并检查账号 UPDATE 返回行，禁用账号不消耗令牌；`storeToken` 签发新验证/重置令牌时删除同账号同用途旧未用令牌；`ForgotPassword` 发信失败只记日志、清理未发令牌并返回通用成功，不暴露邮箱存在；`CompleteSetup` 先查建站状态，已完成站点不再哈希密码并返回 409。验收：`TestEmailVerificationAndPasswordReset` 覆盖重发作废旧验证/重置令牌、禁用账号拒绝且令牌保留、SMTP 失败不泄漏且无可用令牌；e2e 覆盖建站后重复 setup 返回 409。
- [x] 高成本/外部请求限流与缓存上限：API Key 签发 10/分钟/账号、备用源解析 10/分钟/账号、正文预览 30/分钟/账号、源评论/源弹幕各 60/分钟/IP、账号 API 120/分钟/账号；`sourceCache` 严格上限 256 并按过期/最早过期淘汰；解析预览 token 被其他账号提交时返回 forbidden 且不消耗原账号结果；补 `TestSourceCacheIsStrictlyBounded`、`TestParseCacheWrongAccountDoesNotConsumeToken`。
- [x] 评论/弹幕越权与可见性：`DeleteComment` 显式带 `profile_id = $2`；`ToggleCommentLike` 和目标为评论/弹幕/稿件的举报都要求所属稿件未删除、公开且已到发布时间。验收：`TestCommentThreadsAndLikes` 覆盖跨画像删除返回 404、私有稿件评论不可点赞、私有稿件及评论不可举报。
- [x] 空间设置与元数据输出兜底：`sanitizeSpaceSettings` 在账号读取和空间输出时丢弃未知键、非法背景、非法 CSS；`UpdateSpace` 合并旧数据前同样清洗；前后端背景正则同步禁止 `;`、`{}`、反斜杠；`backgroundStyle` 再做一次校验；`VideoMeta`/`SpaceMeta` OG image 与 `PublicVideo` cover/source_cover 过 `SafeExternalURL`，备用源输出过滤 source URL。验收：`TestSanitizeSpaceSettingsDropsInvalidLegacyValues`、`spaceThemes.test.ts` 覆盖。
- [x] HLS 签名规范化与大小边界：签名改为每个字段长度前缀编码，避免清晰度/URL 含 `|` 的字段歧义；payload 上限 4096 字节、签名长度上限 128；清单请求用 `LimitReader` 后确认不超过 4MB；无法解析为允许 http(s) 且不超长的 URI 不留在清单里，避免原生 HLS 播放器绕开代理直连。旧签名链接失效，由新清单重签。验收：`TestHLSSignatureFieldsAreUnambiguous`、`TestVerifyHLSRejectsOversizedPayloadAndSig`、`TestRewriteHLSManifestDropsUnsafeURIs` 及既有 HLS 测试通过。
- [x] 外部源解析字段与地址段加固：yt-dlp 的清晰度标签（40 字符）、codec（64）、B 站初始化/索引 range（64）、HTTP 头值（1024，去控制字符/CRLF）统一裁剪；`ResolveBilibiliWithCookie` 拒绝非 B 站域名；B 站弹幕时间拒绝 NaN/Inf/超过 24 小时；`netguard` 增补 `fec0::/10`、`2001:20::/28`、`3fff::/20`。验收：`TestParseDumpClipsHeaderValuesAndLabels`、`TestResolveBilibiliRejectsForeignHosts`、`TestParseBiliDanmakuRejectsInvalidTimes`、`TestIsBlockedAdditionalReservedIPv6` 通过。
- [x] 配置与响应头安全默认：`config.Validate` 校验 CORS origins 为无路径/凭据/查询/通配符的 http(s) origin，`release` 模式要求非空 `base_url`，并限制 `token_ttl_hours` 1–8760、解析并发 1–100、解析/socket 超时 1–600 秒；HTTPS base URL 或 TLS 请求补 `Strict-Transport-Security` 和 `X-Permitted-Cross-Domain-Policies: none`。验收：`TestConfigSecurityDefaults`、`TestSecurityHeadersAddsHSTSOnlyForHTTPS`。
- [x] 其它凭据/越权边界：JWT 解析拒绝超过 4096 字符的令牌，argon2 PHC 参数读取校验内存/时间/并行度/盐/输出长度范围，API Key 超过 512 字符直接拒绝并计入失败；管理员封禁在递增 `token_version` 同时撤销该账号所有未撤销会话；删除备用源的 `quality_label LIKE` 转义通配符，避免平台名含 `%`/`_` 误删其它源流；解析失败 host 小写并截断到 253 字符。验收：相关 auth/app 单测与 `TestAlternateSources` 通过。
- [x] 依赖与文档收尾：本地 `govulncheck@v1.11.0 ./...` 输出 `No vulnerabilities found`，`npm audit --omit=dev --audit-level=high` 输出 `found 0 vulnerabilities`；同步更新 `docs/security.md`、`docs/audit.md`、`docs/todo.md`、`docs/api.md`、`docs/usage.md`、`docs/development.md` 与 `config.example.toml`。残余风险：忘记密码仍同步发信，响应耗时会随邮件服务器有所差异；API Key 签发/删除只要求已登录会话和已验证邮箱，不强制再次输入密码；旧 HLS 链接在签名算法升级后失效。

## 安全专项（第三轮审计）

继续按“先记录发现，再逐项修复和验收”推进：

- [x] 重置/验证令牌生命周期：改邮箱或改密后旧重置令牌仍可能有效，重置令牌也未校验当前邮箱。`UpdateEmail` 事务内清空账号未用令牌，`ChangePassword` 作废未用重置令牌，单个/批量封禁清理未用令牌；`ResetPassword` 预检查与消费事务都要求令牌邮箱与账号当前邮箱一致（大小写不敏感）且账号启用。验收：`TestEmailVerificationAndPasswordReset` 新增改邮箱后旧重置令牌失效、改密后旧重置令牌失效、令牌邮箱不匹配拒绝；`TestAdminManageFlow` 验证批量封禁清空未用令牌。
- [x] 触发规则滥用防护：每画像触发规则补 50 条上限，创建/更新/删除共用账号 30 次/分钟限流，CEL 程序加 `cel.CostLimit(10000)`。验收：`TestTriggerRules` 增加超限拒绝断言，既有触发/冷却/通知流程通过。
- [x] 通知隐私：`Notifications` 左连视频条件补未删除、公开且已发布，视频转私有后通知保留但不再返回标题、封面和稿件 ID。验收：`TestNotificationsFlow` 在改为私有后断言通知 `video` 为空且总数不变。
- [x] 备用源先鉴权再解析：`AddAlternateSource` 在调用外部解析前用只读查询校验稿件归属与视频类型，非所有者直接 404，解析后事务内再复核；`TestAlternateSources` 断言非所有者不增加解析器调用次数。
- [x] 搜索与来源输入长度：公开搜索、建议和收藏搜索统一截断到 100 字符；`ValidateSourceURL` 拒绝空值或超过 4096 字节的来源 URL。验收：`TestClipSearchQuery`、`TestValidateSourceURLRejectsOversized`。
- [x] 高频写接口限流：关注 30/分钟/账号、观看进度 120/分钟/账号、表情创建 30/分钟/账号；既有账号限流隔离单测与全部 e2e/集成流程回归通过。
- [x] Host 与静态资源路径：`baseURL` 校验 `Request.Host` 形态，非法 Host（含路径/凭据/查询）回退 `localhost`，避免调试部署污染 robots/sitemap/RSS；`safeAssetURL` 拒绝 `//`、反斜杠、冒号、查询/片段、空白和控制字符。验收：`TestBaseURLRejectsMalformedHostFallback`、`TestSafeAssetURLRejectsAmbiguousPaths`。
- [x] B 站 curl 输出上限：新增 `runCurlLimited` 与 `readLimited`，curl 兜底与 Go 回落都按 8MB 上限读取，超限取消子进程/报错。验收：`TestBilibiliResponseReadersRejectOversizedOutput` 覆盖小输出、超限 curl 与超限 body。
- [x] 视频编辑输出 URL 兜底：`VideoDraft` 读取和更新返回时清洗旧封面与源封面 URL，非法值丢弃；`TestVideoMetaFlow` 写入旧 `javascript:` 源封面后确认草稿不返回。
- [x] 依赖与文档收尾：本地 `govulncheck@v1.11.0 ./...`、`npm audit --omit=dev --audit-level=high` 均 0 漏洞；更新 `docs/security.md`、`docs/audit.md`、`docs/todo.md`；Go 全量测试、前端 `tsc --noEmit`/检查/构建、Chrome 安全/体验回归后提交推送并等 CI。残余风险：自建空间自定义 CSS 可让访客浏览器加载外部图片/字体（已带 no-referrer/沙盒）；同步找回邮件仍可能有耗时差异；单实例内存限流；旧 HLS 签名链接失效。

## 安全专项（第四轮审计）

继续按“先记录发现，再逐项修复和验收”推进：

- [x] 普通请求误用 Admin 连接池：`RecordParseFailure` 改为 `BeginAccountTx` + App 池写入，不再在用户解析请求里绕过 `parse_failures` 的账号级 RLS；`TestParseFailures` 增加失败行归属账号断言，自检清单补“普通请求只使用 App 池”。
- [x] 触发规则并发上限：`CreateTriggerRule` 在同一事务先 `SELECT ... FROM profiles WHERE id = $1 FOR UPDATE` 锁当前画像，再统计 50 条上限，避免并发创建绕过；`TestTriggerRules` 超限用例与完整触发流程通过。
- [x] B 站评论解析与源缓存内存边界：`parseBiliReplies` 最多返回 200 条，`sourceCache` 增加 16MB 总字节预算（按过期/最早过期淘汰，超预算单值不缓存）；新增 `TestParseBiliRepliesCapsOutput`、`TestSourceCacheRespectsByteBudget`，既有缓存数量上限测试通过。
- [x] JSON 空字符输入：`bind` 解码后递归检查字符串中的 NUL（`\u0000`），返回 400 `invalid_body`，避免 PostgreSQL 拒 NUL 变成 500；`TestBindRejectsNULInStrings` 覆盖。
- [x] CSV 公式注入补强：`csvSafe` 使用 Unicode 空白/控制字符/`Cf` 格式字符（含 BOM、NBSP）前导裁剪后判断危险首字符；`TestCSVSafeEscapesUnicodePrefixes` 覆盖。
- [x] 公共头像输出兜底：新增 `sanitizeAvatarURL`，账号扫描、空间输出、关注列表、私信用户/会话和通知操作者头像统一重新校验 http(s) 与 500 字符上限，非法旧值清空；`TestSanitizeAvatarURL` 及空间/消息/通知集成测试通过。
- [x] 会话数量上限：新建会话后保留当前会话与最近 49 个未撤销会话，其余标记撤销；`TestDeviceSessions` 插入 60 个旧会话后登录断言活跃数恰为 50 且新会话有效。
- [x] 依赖与文档收尾：同步更新 `docs/security.md`、`docs/audit.md`、`docs/todo.md`，本地复跑 Go/前端/Chrome/依赖扫描并记录结果后提交推送等待 CI。残余风险：自建空间 CSS 外链资源给访客浏览器；同步找回邮件耗时差异；API Key 管理不二次输密码；单实例内存限流；旧 HLS 签名链接失效。

## 安全专项（第五轮审计）

继续按“先记录发现，再逐项修复和验收”推进：

- [x] HTTP 缓存键与 Vary 合并：新增 `addVary` 合并去重，gzip/CORS/空间/feed/建议全部使用；评论与表情匿名响应设 `public, max-age=10` + `Vary: Authorization, X-Profile-Id`，登录态保持 `private, no-store`。验收：`TestAddVaryCombinesValues`、e2e 覆盖匿名/登录评论与表情缓存头。
- [x] 账号写接口总闸：新增 `accountWriteRateLimit`，只对非 GET/HEAD/OPTIONS 方法按账号 UID 限流，作为发布/帖子/关注/互动/表情/评论/账号/私信/画像各组的 300 次/分钟兜底，保留现有更严格限额；`TestAccountWriteRateLimitSkipsReadsAndLimitsWrites` 验证读放行、写限流。
- [x] 用户名修改并发串行：`ChangeUsername` 事务内查询 `username_changed_at` 加 `FOR UPDATE`，避免并发改名同时通过 7 天冷却；既有改名流程回归。
- [x] 外部源文本 NUL 清理：`source.clipSourceText` 去除 NUL（B 站/yt-dlp 标题、简介、作者、ID 等），避免恶意源 JSON 让发布写库 500；`TestParseDumpStripsNULFromText` 覆盖。
- [x] 依赖与文档收尾：本地复跑 `govulncheck`、`npm audit`，同步 `docs/security.md`、`docs/audit.md`、`docs/todo.md`，跑 Go 全量、前端 `tsc`/检查/构建/测试与 Chrome 回归后提交推送并等 CI。残余风险：自建空间 CSS 外链资源给访客浏览器；同步找回邮件耗时差异；API Key 管理不二次输密码；单实例内存限流；旧 HLS 签名链接失效。

## 收尾专项（第六轮）

按 P0、P1 盘点并收尾剩余可自动完成的缺口：

### P0

- [x] 粉丝分组数据模型与 RLS：原规格要求收藏、关注、粉丝都能分组，但后端只实现了收藏/关注，`fan` 类型从未落地。新增迁移 `0033_fan_groups`，建立 `fan_group_members`（按画像 `ENABLE` + `FORCE ROW LEVEL SECURITY`，仅当前画像可读写，`group_id` 删除时 `SET NULL`，账号/画像删除时级联清理），新增只允许当前画像调用的 `profile_has_follower`、`fan_group_member_count`、`fan_group_assignments_current` definer 辅助函数；`TestProfileIsolation` 在 CI Postgres 角色下验证粉丝分组行隔离和跨画像函数拒绝，`TestFanGroups` 覆盖分组计数、非粉丝拒绝、禁用粉丝隐藏、取关隐藏/重关恢复、错类型分组拒绝、跨画像隔离和删组回落。
- [x] 粉丝分组后端接口：`validGroupType` 接受 `fan`；`GET /api/me/groups?type=fan` 返回粉丝分组及有效粉丝计数；新增 `GET /api/me/fan-groups` 与 `POST /api/me/fans/:uid/group`，要求当前粉丝且写入 `fan.group` 审计；非粉丝返回 400，接口受登录、画像、已验证邮箱与写总闸保护。`e2e_test` 覆盖 HTTP 创建/读取/拒绝非粉丝/删除粉丝分组。
- [x] 粉丝分组前端：设置页“分组”新增“粉丝分组”页签，可创建、改名、删除并复用原请求竞态/错误重试逻辑；空间页粉丝页签在主人视角显示粉丝分组下拉，加载 `type=fan` 与 `/api/me/fan-groups`，保存期间禁用、按空间/账号/画像守卫迟到响应并弹出失败提示，`fan.group` 日志动作已汉化。`Settings.test.tsx`、`Space.test.tsx` 新增回归；Chrome 实测创组、空间分配、接口计数 1 与归属一致。
- [x] 分页参数越界防护：`logs`、通知、评论、收藏/点赞、观看历史等手动解析 `page/page_size` 后直接 `(page-1)*limit`，超大整数可溢出为负偏移或触发 500；新增 `pageWindow` 统一回退/截断（`page` 最大 1000，`page_size` 按接口上限截断），公开 feed 的 limit/offset 也夹紧，源评论返回规范化页号；`TestPageWindowClampsAndAvoidsOverflow` 与 e2e 覆盖超大 `page=9223372036854775807&page_size=999999` 返回 200 不溢出。

### P1

- [x] 源解析总开关：合规清单要求解析层可整体关闭。新增迁移 `0034_parsing_setting`（`site_settings.parsing_enabled`，默认 true，缺失时也按 true 处理），后台“全站设置”新增“源解析”开关并校验布尔；关闭后 `PrepareParse`、`PublishVideo`、`PublishParsed`、`AddAlternateSource` 和 `RefreshVideoStreams` 返回 `403 parsing_disabled`（不记为源站解析失败），`/api/site` 暴露 `parsing_enabled`；发布页显示关闭提示并禁用源链接输入/解析按钮，播放页备用源区显示提示并隐藏添加表单，已发布内容播放不受影响。`TestParsingSwitchBlocksSourceWork`、`TestHandleErrMapsParseCodes`、`TestValidateSiteSettingValue`、e2e HTTP 403 和前端 AdminSettings/Publish 测试覆盖；Chrome 实测后台关闭后 `/publish` 禁用、切换持久化并恢复开启。
- [x] 合规与文档收尾：修正 `docs/compliance.md` 中“许可证待定”和“域名屏蔽未做”的过期条目，标明 MIT、举报入口、源解析总开关、域名黑名单和日志保留能力，将联系方式处理时限与备份恢复明确列为部署侧人工项；`/about` 补充举报入口与 MIT 许可说明；同步更新 README、api、usage、security、architecture。遗留的 `[~]` 真机/真实 B 站 Cookie 验收仍保留；Gorse 外部推荐服务、标签分类数据模型扩展和 YouTube 上游限速属于外部服务或后续数据模型事项，保留在 README/usage 的已知限制中。

### 验证

- Go 全量 `gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'` 通过（本机 PGlite 跳过 RLS，CI Postgres 18 覆盖 `TestProfileIsolation` 含粉丝分组）。
- 前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建和全量 Vitest 34 文件 130 项通过；Chrome 安全脚本、速度/设置/移动端回归和本轮粉丝分组/源解析开关实测通过。
- 本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。

## 推荐服务专项（第七轮）

### P0

- [x] 正向推荐信号：原实现的个性化只写入“不感兴趣”负权重，加入点赞、收藏、投币、转发、观看和关注都不影响排序。新增画像亲和度计算：最近 180 天的 `profile_events` 按收藏 8、点赞 6、投币 5、转发 4、评论 4、观看 1 计分，14 天半衰期衰减，分别汇总作者、源平台和内容类型（作者上限 30，平台上限 20 乘 0.35，类型上限 20 乘 0.25）；关注作者 +10，站内互动热度按对数最多 +6，当前画像已观看同一稿件 -6，再叠加原负权重。所有计算在画像 RLS 事务内完成，匿名和关闭个性化不受影响。
- [x] 评论进入推荐信号：评论和回复原来只写 `profile_comments` 和审计，没有 `profile_events`。现在同一事务补写 `comment` 事件，评论成为正向信号；`video_local_stats` 的评论数仍按 `profile_comments` 统计，不重复计数。
- [x] 首页推荐表达与设置说明：登录且开启个性化时首页标题从“最新发布”改为“为你推荐”，关闭个性化回到“热门”，匿名仍为“最新发布”；设置页隐私分组说明点赞、收藏、投币、评论、观看和关注会参与排序，清除“不感兴趣”只清负权重。

### P1

- [x] 相关推荐接口：原来播放页复用 `/api/videos?limit=10` 拉通用列表再在前端过滤当前稿件，没有稿件级相似度。新增 `GET /api/videos/:id/related?limit=4`，按同作者 12、同源平台 5、同内容类型 2.5 计算相似度，叠加画像亲和度、关注、已看降权和负权重，排除当前稿件并套黑名单；匿名 10 秒公开缓存带 `Vary`，登录态 `private, no-store`。播放页改用该接口，切换稿件自动取消旧结果。
- [x] 画像隔离与边界回归：新增 `TestRecommendationSignalsAndRelated`，用两个画像验证同一个“喜欢 + 关注”只影响当前画像，另一个画像仍按时间；验证相关推荐排除当前稿件、同作者靠前和黑名单过滤；e2e 覆盖匿名/登录缓存头、缺失 404 和非法 ID 400。搜索、空间、匿名首页和关闭个性化路径保持原有排序。

### 验证

- Go 全量 `gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'` 通过。
- 前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建和全量 Vitest 34 文件 131 项通过。
- Chrome 安全脚本、速度/设置/移动端回归和本轮推荐脚本通过：首页标题“为你推荐”、相关接口 `/api/videos/1/related` 返回且不含当前稿件、播放页相关列表排除当前标题、无控制台错误。
- 本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。
- 决策：继续使用数据库内的内置推荐服务，不引入外部 Gorse 进程或独立推荐库；接口形状和画像身份已按 Gorse 的 `user_id=profile_id` 设计，后续接入时保持前端契约不变。

## 内容标签与收尾（第八轮）

### P0

- [x] 稿件标签数据模型：新增迁移 `0035_video_tags`，给 `videos` 增加 `tags TEXT[] NOT NULL DEFAULT '{}'` 和 GIN 索引；旧数据默认空数组，不改已有字段。标签在写入前转小写、去重、去掉开头 `#`，每个 1 到 24 字、最多 10 个，拒绝空白和控制字符；`normalizeTags` 覆盖边界，`TestVideoTagsFlow` 覆盖发布、详情、筛选、标签云、草稿和编辑回写。
- [x] 发布与编辑接入：视频发布、文字/图文发布、文字/图文编辑、视频信息编辑都支持可选标签；文字/图文本地草稿保存和恢复标签；`GET /api/posts/:id` 和 `GET /api/videos/:id/manage` 返回标签；详情页 `GET /api/videos/:id` 的 `video.tags` 输出标签。
- [x] 首页标签筛选与标签云：`GET /api/videos` 支持 `tag` 参数，非法标签返回 `400 invalid_tag`；新增 `GET /api/tags?limit=20` 返回公开稿件热门标签（GIN 索引、缓存 30 秒）。首页内容类型圆片下新增热门标签圆片，点击筛选并写回 URL `?tag=`，再点取消；标题显示“标签 #xxx”，清除搜索时保留当前标签，继续观看只在无标签筛选时请求。
- [x] 详情展示：播放页/文字稿详情在作者行下展示标签链接，点击回到首页对应标签筛选；标签链接同样只允许规范化后的已存值。

### P1

- [x] 文档与验收：更新 README、api、usage、design-notes、architecture、security、todo/audit，移除“标签分类未做”的过期说明；e2e 覆盖带标签发布、标签筛选、非法标签 400 和标签云；前端 Home 测试覆盖标签圆片筛选，Publish/PublishEdit 测试保持通过。

### 验证

- Go 全量 `gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'` 通过；`TestNormalizeTags`、`TestVideoTagsFlow` 和 e2e 标签流程通过。
- 前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建和全量 Vitest 34 文件 132 项通过。
- Chrome 安全脚本、速度/设置/移动端回归和本轮标签脚本通过：首页标签圆片、`?tag=` 筛选标题、带标签稿件卡片、播放页标签链接、无控制台错误。
- 本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。

## 运维与边界加固（第九轮）

### P0

- [x] 写超时收紧：全局 `WriteTimeout` 从 0 改为 90 秒，新增 `allowLongStreamWrite`，仅 `/api/stream/*` 和 `/api/manifest/*` 清除本次请求写期限，长视频/清单不受影响；`TestLongStreamPathDetection` 覆盖路径判定和测试环境降级。验收：curl `/api/stream/1/720p/video` 在 90 秒写超时下返回 200，流仍正常。
- [x] 后台写限流：后台路由组补账号 `admin-write` 60 次/分钟兜底；审计导出 10 次/分钟、审计清理 5 次/分钟。e2e 提升测试账号为管理员后验证清理第 6 次、导出第 11 次返回 429，前序请求正常。
- [x] CORS 缓存键：请求带 `Origin` 时先合并 `Vary: Origin` 再判断是否允许；`TestCORSVariesOnDisallowedOrigin` 覆盖允许和拒绝来源。验收：curl 拒绝来源返回 `Vary: Origin, Accept-Encoding` 且无 `Access-Control-Allow-Origin`。

### P1

- [x] 公开 v1 标签筛选：`GET /api/v1/public/videos` 增加 `tag` 参数，复用标签规范化和筛选，非法标签返回 400；e2e 覆盖带标签公开列表和非法标签。文档同步公开接口契约。
- [x] 文档与审计：更新 security、architecture、api、audit、todo，把原“WriteTimeout=0 需要反向代理兜底”的风险改为“90 秒写超时 + 流清除期限”，并记录后台限流和 CORS Vary 行为。

### 验证

- Go 全量 `gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'` 通过。
- 前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建和全量 Vitest 34 文件 132 项通过。
- Chrome 安全脚本、速度/设置/移动端回归通过；curl 验证 CORS `Vary` 和长流写超时。
- 本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。

## 搜索检索补强（第十轮）

### P0

- [x] 使用 `search_vec` token 召回：查询先经 `normalizeSearchTSQuery` 把标点规范成空格，再通过 `plainto_tsquery('simple')` 匹配 `videos.search_vec`，和原有 ILIKE 分层召回并集；`ts_rank_cd` 在相同 ILIKE 层内排序。`TestSearchTokenFallback` 用 “go-lang” 匹配标题 “go lang” 覆盖标点/分词差异，`TestSearchOrderAndPaging` 的字面 `%`/`_` 用例保持。
- [x] 搜索索引：新增迁移 `0036_search_indexes`，给 `description` 和 `author_name` 补 GIN trigram 索引，配合已有 `search_vec` GIN 和标题 trigram 索引，减少字面包含的顺扫。
- [x] 边界与文档：空查询/纯标点查询不会构造空 tsquery 报错；架构、审计、todo 同步搜索实现和中文词典的后续方向。

### 验证

- Go 全量 `gofmt`、`go vet ./...`、`go test ./... -count=1 -p 1 -skip '^TestProfileIsolation$'` 通过。
- 前端 `tsc --noEmit`、`check-images`、`check-contrast`、Vite 构建和全量 Vitest 34 文件 132 项通过。
- Chrome 安全脚本、速度/设置/移动端回归通过。
- 本地 `govulncheck@v1.11.0 ./...` 无漏洞，`npm audit --omit=dev --audit-level=high` 0 漏洞。

## 体验专项（本轮系统梳理）

### 反馈与状态

- [x] 统一内容加载骨架：新增 `components/Feedback.tsx` 的 `CardGridSkeleton` 和 `ListRowsSkeleton`，首页/搜索、收藏/点赞、观看历史改用卡片骨架，通知列表改用行骨架，播放页详情加载改为 16:9 播放器和标题行骨架；骨架带 `role="status"` 和 `aria-label="正在读取"`，`prefers-reduced-motion` 下不闪动。验收：`Feedback.test.tsx` 校验数量和可访问名称；Chrome 首页加载与手机宽度无横向溢出。
- [x] 主要页面错误可重试：`LoadError` 统一空态错误卡片（`role="alert"` + 重试按钮），首页/搜索、收藏/点赞、观看历史、通知、播放页、空间页和数据统计页读取失败都能原地重试，保留返回首页/稿件入口。验收：`Library.test.tsx` 覆盖失败后点击重试恢复列表，`Feedback.test.tsx` 覆盖重试回调；Chrome 路由拦截首页 503 后点击重试恢复稿件。
- [x] 全局 Toast 反馈升级：错误 toast 使用 `role="alert"`、普通提示使用 `role="status"`，新增关闭按钮并重置自动隐藏计时；960px 以下 toast 抬到底部导航上方并左右留边，不再遮住导航。验收：`ui.test.tsx` 覆盖错误/普通角色与手动关闭；Chrome 路由拦截空间关注失败显示 `role=alert` 并可关闭。

### 空间与设置

- [x] 空间编辑器背景格式校验与取色器：复用服务端规则 `isValidSpaceBackground`，颜色值输入旁提供原生取色器（3 位十六进制自动补全为 6 位），背景图片地址显示图片预览不显示取色器；格式不支持时字段红框、`aria-invalid` 和错误文案，并禁用“保存空间”按钮防止无效提交。验收：`spaceThemes.test.ts` 覆盖校验与颜色规范化，`Space.test.tsx` 覆盖错误提示、取色器同步、图片切换和保存禁用；Chrome 编辑空间实测提示、禁用、取色和解除禁用。
- [x] 设置页空间背景与空间编辑器一致：设置页上部/下部/整体背景输入接入同一套取色器、实时背景色块和格式校验，保存按钮在任一背景格式错误时禁用，表单回车提交也有服务端前的前端兜底提示。验收：`Settings.test.tsx` 新增校验、取色器同步、保存按钮状态回归；Chrome 与编辑器共用 `spaceThemes` 规则。

### 加载与移动端打磨

- [x] 私信会话列表加载骨架与失败重试：初始加载不再先闪“还没有对话”，读取中显示 5 行会话骨架并隐藏会话计数；失败显示提示条和“重试”按钮，重试期间按钮禁用并显示“重试中”，已有会话不会被清空；切换账号/画像重置旧会话并重新读取，当前会话链接带 `aria-current="page"`。`Messages.test.tsx` 新增骨架不闪空态、失败重试恢复和 aria-current 回归（共 8 项），前端测试共 30 文件 93 项。
- [x] 稿件数据页骨架与错误重试：首次读取显示 6 张统计卡和柱状图骨架，不再先显示一排 0；已读取后切换 7/30 天保留当前图表并进入更新态（降低透明度 + “正在更新”），失败接入统一 `LoadError` 支持“重试”和“回稿件”。`Stats.test.tsx` 新增加载骨架和失败重试回归（共 3 项）。
- [x] “我的”概览读取中骨架：五项计数未返回时显示浅灰闪烁占位而不是“–”，失败项仍显示“–”和“暂时读不到”。`Me.test.tsx` 新增加载占位回归。
- [x] 排行加载骨架无障碍：骨架容器带 `role="status"` 和“正在读取排行”名称，子行 `aria-hidden`，加载中不会误报空榜；`Rank.test.tsx` 新增回归。
- [x] 手机表单防自动放大：≤640px 下文本类输入、下拉框和文本域统一 16px 字号（排除勾选、滑块和取色控件），iOS Safari 聚焦输入不再放大页面；纯 CSS 规则，Chrome 390 宽度复核主要页面无横向溢出。
- [x] 设置索引当前项同步：点击或滚动切换分组时，移动端横向索引用 `scrollTo` 把当前分组滚到中间（尊重 `prefers-reduced-motion`），当前按钮带 `aria-current="true"`；桌面端索引不滚动。`Settings.test.tsx` 新增索引切换与滚动回归。
- [x] 路由切换局部骨架：Shell 内层 Suspense 使用 `PageLoading`（标题区 + 4 张卡片骨架）承接懒加载页面，切换未缓存路由时顶栏、侧栏和底部导航保持不动，不再整页闪成 Boot；`Feedback.test.tsx` 新增 PageLoading 回归。Chrome 拦截延迟 Stats chunk 实测 Shell 保持显示并出现页面骨架。

### 后台与编辑器加载/错误态

- [x] 后台列表加载骨架与失败重试：首次进入、切换分类/搜索/分页时显示 7 行表格骨架（`role="status"` 名称“正在读取后台数据”），不再出现空白表体或旧错误；刷新已有数据时保留表格并降低透明度，失败用行内提示条原地重试；首次读取失败用 `LoadError` 取代空表格并支持“重试”。`Admin.test.tsx` 新增骨架、失败重试回归。
- [x] 后台选择与写操作状态：全选复选框在部分选中时显示 `indeterminate`，用户列表排除当前管理员、稿件列表按实际选中项判断；所有封禁/解封、可见性、删除评论、处理举报、批量操作和日志按钮在任一写请求进行中禁用，重复点击只发一次请求。`Admin.test.tsx` 新增用户/稿件半选与全选状态回归，删除用例补禁用断言。
- [x] 全站设置读取失败不再露出空表单：首次加载显示 6 行设置骨架 + 侧栏索引/统计条占位（`role="status"` 名称“正在读取全站配置”）；读取失败时整块替换为 `LoadError` 并提供“重试”和“返回后台”，避免把空值当可编辑表单误保存；读取成功后的刷新失败只在顶部显示行内错误并保留当前配置。`AdminSettings.test.tsx` 新增骨架、失败重试和保存失败保留编辑回归。
- [x] 全站设置校验就地反馈：保存前检查数字字段与 JSON 模板，非法值给字段本身加红框、`aria-invalid` 和就地错误提示并滚动到该设置项，不发送 PATCH；修改后的行带“待保存”标签和淡红底，离开页面前未保存有提示。`AdminSettings.test.tsx` 新增非法 JSON 阻止保存回归。
- [x] 稿件编辑页加载与失败恢复：视频信息编辑和文字/图文编辑读取时显示两张表单卡片骨架（标题、媒体、字段与输入框，名称“正在读取稿件”），失败用统一 `LoadError` 提供“重试”和返回入口，非法 ID 不显示重试。`EditVideo.test.tsx`、`PublishPost.test.tsx` 各新增骨架与失败重试回归。
- [x] 空间页加载与失败恢复：读取空间时显示头像/名称/元信息、页签和 4 张投稿卡片骨架（`role="status"` 名称“正在读取空间”），失败用 `LoadError` 显示原因和“重试 / 回首页”，404 不提供无意义重试。`Space.test.tsx` 新增骨架重试和 404 回归。
- [x] 设置索引顺序对齐页面：索引数组把“表情”移到“画像”前，与 DOM 中分组顺序一致，点击和滚动高亮不再跳序；`Settings.test.tsx` 新增索引与分组 id 顺序断言。Chrome 实测 390 宽 6 个相关路由无横向溢出，前端测试共 31 文件 106 项。

### 核心操作反馈

- [x] 收藏移动分组防连点：收藏/点赞页的分组下拉在请求进行中禁用，同步 ref 拦住同一稿件的重复移动，失败保留原有“移动分组失败，请重试”提示，成功后弹出“已移出分组 / 已移动到新分组”轻提示。验收：`Library.test.tsx` 新增挂起请求期间下拉禁用、二次修改不发请求、成功后更新下拉值和提示回归；前端测试共 29 文件 81 项。
- [x] “我的”页概览失败可恢复：每项计数独立记录失败状态，失败项显示“暂时读不到”而不是永久“正在读取”，页面显示“部分概览数据没有读到。”提示和“重新读取”按钮；重试会回到读取中并刷新全部计数。`Me.test.tsx` 新增失败提示、点击重试并恢复 7 条历史的回归。
- [x] 排行榜加载失败可重试：排行页接入统一 `LoadError` 和重试请求号，失败不再只有一行红色文字；`Rank.test.tsx` 新增失败后点击重试恢复榜单的回归。

### 加载速度与设置检索（本轮重点）

- [x] 首屏 HTML 静态骨架：`index.html` 的 `#root` 内直接放白底应用壳骨架（侧栏、顶栏、标题区、4 张卡片和可见“正在载入”，`role="status"`），`App.tsx` 的 `Boot` 使用同一套 DOM/CSS，CSS 加载后、主 JS 与会话返回前即可出画；Chrome 拦截主 bundle 延迟 1.1s 实测 FCP 188ms，React 接管后无控制台错误并只有一个 `h1`。验收：Chrome 1440 拦截主 bundle 延迟实测骨架可见、接管后无报错且只有一个 `h1`；`npm run check:contrast` / `check:images` 通过。
- [x] 首屏数据提前预取：新增 `public/boot.js`（经典脚本排在 module 入口之后，解析阶段先执行），读取本机当前账号/画像后并行发起 `/api/site`、`/api/me`、首页首屏 `/api/videos?limit=24&offset=0[&include=continue]` 或 `/v/:id` 详情请求，`lib/api.ts` 的 `request` 只消费一次匹配 GET 响应（带 token/profile 精确匹配，显式 `cache` 不走预取）；服务端为 `/boot.js` 提供 `public, max-age=300`、gzip 和 CSP 同源脚本许可，并加 `api.test.ts` 预取/回退/缓存选项回归及 Go e2e `/boot.js` 检查。验收：Chrome 资源列表 `/api/site`、`/api/me`、首页 feed、`/api/videos/1` 各只请求 1 次；慢网模拟（150ms 延迟、1.6Mbps、4x CPU）首屏首个 API 从约 1.8s 提前到约 0.8–0.9s。
- [x] 服务端按路由注入 modulepreload：`vite.config.ts` 开启 `manifest: true`；`internal/api/assets.go` 读取 `.vite/manifest.json`，按 URL 映射懒加载页面（`/v/:id`、`/v/:id/stats`、`/u/:uid`、`/settings`、`/messages/:uid`、`/publish/post/:id`、`/publish/video/:id`、后台/认证页等）递归收集静态依赖并注入 `<link rel="modulepreload">` 和路由 CSS，跳过入口文件与已注入样式；`main.tsx` 另在启动时按 `location.pathname` 提前 import 当前路由 chunk。验收：`assets_test.go` 覆盖路由映射、递归依赖、去重与入口跳过；Chrome `/v/1` HTML 含 Watch 及 7 个依赖 preload，Watch chunk 从约 149ms 提前到与主包并行约 37ms。
- [x] 移除首屏自动空闲路由预加载：原来登录后 `requestIdleCallback` 会在首屏立即拉取 Rank/Publish/Messages/Me/Settings 及其共享 chunk（单次约 16–20 个请求），与封面和首屏数据抢带宽；现在只保留悬停/聚焦/触碰预取和路由 manifest/module 预加载，`preload.test.ts` 补充 `/messages/:id` 映射。验收：Chrome 首页资源列表不再出现 Settings/Messages/Me/Publish/Rank 懒加载 chunk。
- [x] 首页“继续观看”并入首屏 feed 响应：`GET /api/videos` 新增 `include=continue`（登录、首页第一页且无搜索/筛选时有效），在同一请求里用当前画像和黑名单返回 `continue` 数组；`Home.tsx` 删除独立 `/api/me/continue?limit=8` 请求并同时写回两组数据，避免继续观看晚到插入造成布局位移。验收：Go e2e 覆盖 `include=continue` 返回 `continue` 数组；`Home.test.tsx` 覆盖首屏只发一次 feed 请求、搜索页不请求/不展示继续观看、主标题为 `h1`；Chrome 首页无重复 continue 请求。
- [x] 通知/私信角标合并与延迟加载：新增 `GET /api/me/badges`（`internal/api/badges.go`），一条 SQL 用相关子查询同时返回通知未读与私信未读；`Shell` 初次进入改用 `requestIdleCallback(timeout: 650ms)` 延后发一次请求，路由切换、窗口聚焦、可见性变化和 60s 轮询仍即时刷新；`Me` 页也复用该接口，去掉 `/api/notifications/unread` 与 `/api/messages` 两个首屏请求。验收：`TestDirectMessages` 覆盖 `BadgeCounts`，e2e 覆盖匿名 401/登录 200，Chrome 首页确认只出现 `/api/me/badges` 且晚于 feed 请求。
- [x] 设置页首屏渲染提速：`.setting-section` 启用 `content-visibility: auto; contain-intrinsic-size: auto 560px`，跳过首屏外分组布局；登录设备列表超过 5 台时只展示最近 5 台（当前设备始终保留），提供“显示全部 N 台设备 / 收起设备列表”展开收起。验收：`Settings.test.tsx` 新增展开/收起和当前设备保留回归；Chrome 实测设置页首屏业务请求从约 686ms 提前到约 294ms，无横向溢出。
- [x] 设置页搜索与定位：桌面左侧索引和手机顶部索引上方增加“搜索设置项” `combobox`，动态索引分组标题和每个 `.setting-row` 的标签/说明/按钮文案，支持方向键、Enter 跳转、Esc、清空、无结果空态与清空按钮；跳转时同步索引 `aria-current`、聚焦目标、让目标行高亮 1.8s（减少动效下不闪动），并临时渲染 `content-visibility` 分组的真实布局保证定位准确。顺带修复手机端 `.settings-search-field` 被顶栏 `.search{display:none}` 隐藏，以及 `.settings-layout` 移动端 `1fr` 被横向索引最小内容撑到 560px（现在 `minmax(0,1fr)` + `innerWidth=390` 无横向溢出）。验收：`Settings.test.tsx` 新增搜索键盘跳转、空态/ Esc 清空、动态密钥行索引共 3 项（文件共 12 项）；Chrome 1440/390 键盘跳转、索引跳日志分组、搜索结果面板与 sticky rail 无遮挡均通过。
- [x] 播放页外部源数据延后：B 站源弹幕和源评论改在 `requestIdleCallback(timeout: 1200ms)`（回退 250ms timeout）中读取，不再和详情、海报、播放器 chunk 争带宽；切换稿件/平台仍会取消旧任务并清空旧列表。验收：`Watch.tsx` 类型检查通过，Chrome `/v/1` 无控制台错误。
- [x] 通知“全部已读”失败反馈：失败时显示 `role=alert` 红色 toast 并保留未读计数，新增同步 `readAllBusy` ref 阻止同一帧重复 POST，切账号仍按请求号隔离。验收：`Notifications.test.tsx` 新增失败 toast、未读保留与按钮恢复回归（文件共 6 项）。前端全量 33 文件 125 项、`tsc --noEmit`、`check-images`、`check-contrast` 通过。

### 体验专项：下一批待办（已审计，待做）

- [x] 设置页次级列表加载失败不再伪装成空态：`/api/emojis`、`/api/me/triggers`、`/api/me/groups`、`/api/me/not-interested`、`/api/me/keys`、`/api/me/sessions`、`/api/logs` 读取失败时分别记录错误、加载态与上一次请求号，分组内显示 `InlineError` / “暂时读不到 + 重试”，不再在失败时显示“还没有规则/还没有分组”或把未读数量当 0；切账号/画像时忽略旧响应，重试中禁用按钮。验收：`Settings.test.tsx` 新增一条覆盖七类失败、空态隐藏、点击重试恢复与错误清除的回归，以及旧账号 triggers 迟到失败不覆盖新账号的回归（文件共 16 项）；Chrome 拦截 503 实测触发规则/表情显示错误、隐藏空态并可重试恢复。
- [x] 设置页内联表单未保存保护：账号名、邮箱、位置、空间、黑名单、弹幕屏蔽词六组表单分别计算 dirty 状态，改动后标签旁显示“未保存”小标签、保存按钮仅在 dirty 时可用，六组表单都提供“还原”（邮箱/位置/空间/黑名单/弹幕屏蔽词为新增），任意一组 dirty 时注册 `beforeunload` 离开提醒；保存成功后按服务端 trim 值回写状态并自动清除 dirty，切换账号/画像重置状态并隔离。验收：`Settings.test.tsx` 新增 dirty 标签、六组还原、无改动禁用、beforeunload 注册/卸载、切换账号清除草稿两项回归（文件共 16 项），`tsc --noEmit` 通过；Chrome 1440/390 实测空间/黑名单草稿出现“未保存”、启用保存、触发离开提醒、还原后恢复禁用且移动端无横向溢出。
- [x] 空间编辑器自定义 CSS 实时预览与校验：编辑器预览标题栏新增“默认 / 自定义 CSS”切换，自定义模式用 `sandbox=""` iframe + `srcdoc` 渲染当前草稿（真实头像/简介/投稿卡片 + 防关闭标签转义的自定义 CSS + CSP meta），输入 250ms 防抖刷新，手机/桌面预览框联动；共享 `validateSpaceCss` 与后端同样限制（8KB、`</style`、`@import`、`javascript:`），非法 CSS 在输入框下报错、禁用保存与预览，非法背景也阻止预览并提示，加载新草稿时显示“正在更新预览…”。设置页“空间自定义样式”复用同一校验并在保存前拦截。验收：`spaceThemes.test.ts` 新增校验规则覆盖，`Space.test.tsx` 覆盖 iframe 沙盒/CSP、草稿样式与转义刷新、非法 CSS/背景阻止预览与保存，`Settings.test.tsx` 覆盖设置页 CSS 拦截；Chrome 1440/390 实测草稿 CSS 在 iframe 中生效、转义正确、非法 CSS 隐藏预览并禁用保存、手机预览框跟随且无横向溢出。
- [x] 移动端触控目标与长页可达性：新增 `components/BackToTop.tsx` 挂到 Shell，滚动超过 640px 出现带 `aria-label="回到顶部"` 的轻量胶囊，点击按减少动效偏好平滑/瞬时回到顶部，聚焦输入、文本域、下拉框期间自动隐藏，移动端固定在底部导航上方并避让安全区；≤640px 将设置索引/搜索框/顶栏图标/账号按钮/首页类型圆片/排行与通知筛选/分组筛选/评论排序/评论操作/稿件操作等触控高度提升到 38–40px，同时把设置 sticky rail 增高后的分组 `scroll-margin-top` 调到顶栏 +120px。验收：新增 `BackToTop.test.tsx` 覆盖滚动显隐、输入聚焦隐藏/失焦恢复、点击平滑滚动与减少动效瞬时滚动；Chrome 390 触控模拟核对设置/首页/通知/播放页命中高度均达标、设置索引跳转不被增高后的 sticky rail 遮挡、无横向溢出，桌面回顶按钮位于右下并回到顶部。

## 加载速度优化

- [x] 首屏会话请求并行：`SessionProvider` 启动时把 `/api/site` 和已登录账号的 `/api/me` 用 `Promise.all` 并行发出，不再串行等待两次往返后再渲染；Chrome 拦截两者各延迟 350ms 实测请求开始时间差 2ms，页面在单次往返量级内完成首屏。
- [x] 首页路由改为同步引入：`Home` 不再经过 lazy 动态分包，构建产物不再生成单独的 Home chunk，省掉 `index.html → 主包 → 会话就绪 → Home chunk → 列表接口` 中的一次额外请求；Vite 构建确认 `assets/Home-*.js` 消失。
- [x] 路由预取：新增 `lib/preload.ts`，Shell 主导航、顶部投稿、通知铃铛、账号菜单常用链接在 `mouseenter` / `focus` / `touchstart` 时预取目标路由 chunk；视频卡片悬停/聚焦/触碰同时预取 Watch 路由和播放器 chunk，并尊重 `navigator.connection.saveData`。后续实测发现登录后自动空闲预加载会在首屏抢占带宽并拉取 16–20 个无关 chunk，已移除自动空闲预加载，改由服务端按路由注入 modulepreload + `boot.js` 首屏数据预取（见“加载速度与设置检索”）；`preload.test.ts` 覆盖路径到 chunk 映射。
- [x] 播放页播放器提前并行加载：`Watch` 复用 `loadPlayer` 共用 promise，进入播放页即与 `/api/videos/:id` 详情请求并行预取 Player chunk，不再等详情返回和 lazy 渲染后才发起；Chrome 拦截详情延迟 700ms 实测 Player chunk 在详情响应前已开始请求。
- [x] 首屏封面优先级：`VideoCard` 新增 `priority`，首页/收藏/空间前 4 张卡片和首页“继续观看”首张用 `loading="eager"` + `fetchPriority="high"`，后续仍懒加载；榜单前三封面同样高优先级。`VideoCard.test.tsx` 新增 eager/high 断言；Chrome 路由模拟 6 张卡片确认前 4 高优先、后 2 懒加载；前端测试共 30 文件 85 项。
- [x] `/api/site` 避免每次建站检查都查账号表：`SetupRequired` 先读缓存中的 `setup_completed`，已完成站点直接返回不再执行 `SELECT count(*) FROM accounts`，仅未完成或首次建站时查询；全量 Go 测试与建站 e2e 保持通过。

## P0 下一批：先把现有链路验完

- [x] 1440 宽无横向滚动：Chrome for Testing 实测首页、播放页、空间页、`/me`、设置页、私信页 6 个路由 1440/1024/390 三档均无横向溢出；WebKitGTK 另测过空间编辑弹窗。
- [x] 手机视口：Chrome for Testing 390×844 实测（含 isMobile、hasTouch、DPR 2）：首页单列封面宽 362px、底部固定 5 项导航、播放页评论框宽 362px、6 个主导航页无横向溢出，认证页均为极简卡片；真机走查仍可补。
- [x] B 站稿件 `/v/4`：本机补装 GStreamer libav/bad 插件后，WebKitGTK 支持 H.264；dash.js 发出 SegmentBase init/index 分片请求（`/api/stream/4/480p/video` 206），源刷新后 readyState 到 4，画面 853×480，约 12.9 秒起播到 1.07 秒，无错误遮罩。
- [x] YouTube 稿件 `/v/5`：把 dash.js 的 `fragmentRequestTimeout` 设为 0（原来 20 秒会中断慢速整段下载并无限重试）；Chrome 临时只保留 144p 流后，117.5 秒 `readyState` 到 4、画面 256×144 并开始播放，截图确认画面。上游 googlevideo 在当前环境仍限速，高清晰度整段起播会更慢。
- [x] 直链演示稿件 `/v/1`：`mode=direct` 走 `/api/stream/1/720p/video`，WebKitGTK 安装 H.264 解码后 readyState 4，画面 960×540，currentTime 正常前进并截到实际画面。
- [x] 在播放页点赞、取消、收藏、投币两次、评论、删除评论，确认状态还在；HTTP 测试覆盖到接口层，WebKit 实测点赞/收藏/投币/评论写入；Chrome 补测点赞/收藏切换、发评论、评论点赞、回复和删除顶层评论连带删除回复；转发成功提示区分“已分享”（系统分享）和“链接已复制”（剪贴板），取消或失败才提示“已记录转发”。
- [x] 我的收藏 / 点赞页，按互动时间倒序。
- [x] 修改空间头像/简介/上部背景，确认整体、上部、下部三层背景叠加正常；在临时空间实测。
- [x] 换一个不存在图片的头像，回退到首字；空间主头像和关注/粉丝列表都走同一个组件。
- [x] 未登录打开 `/v/4`：详情和评论可见，点赞跳到 `/login?next=/v/4`。
- [x] 未登录浏览首页与搜索：路由守卫把首页 `/` 纳入公开页面，匿名访客可以直接浏览首页信息流和搜索结果，投稿、私信、收藏、设置等账号页面仍跳转登录并带 `next` 参数；抽出 `isPublicPath`/`isAuthPath` 到 `lib/routes.ts`，新增 `routes.test.ts` 覆盖公开页和受保护页。Chrome 无登录态实测首页加载信息流、搜索“示例”出结果、可进播放页，点投稿跳登录页并带 `next=/publish`，控制台无错误。
- [x] 未登录举报提示：举报弹窗在未登录时不再显示可填写但提交无反应的空白表单，改为说明“登录后才能提交举报”，提供取消和带当前路径 `next` 的“去登录”按钮，登录后回到原稿件/空间。`ReportDialog.test.tsx` 新增游客提示和回跳链接回归，前端测试 25 文件 55 项。
- [x] 未登录打开 `/u/1`：空间 iframe 和投稿正常。
- [x] 评论分页不重复：接口按页取无重复；新增测试固定相同时间戳，验证按 ID 兜底排序。
- [x] 其余分页和列表稳定排序：观看历史/继续观看用 `updated_at DESC, video_id DESC`，收藏点赞 `created_at DESC, id DESC`，分组 `created_at ASC, id ASC`，私信会话/通知/举报/日志/审计导出/触发规则/会话/画像/空间投稿/弹幕/备用源/站点地图都补主键或业务键兜底，避免相同时间戳下翻页顺序漂移。

## P1 用户空间

- [x] 空间自定义 CSS：`space_settings.custom_css`，限制 8KB；默认 iframe 模板的灰字颜色同步为 AA 对比度色阶。
- [x] 自定义 CSS 放进 iframe sandbox，不加 `allow-same-origin`。
- [x] 空间提供“自定义 / 默认”切换，默认显示自定义版。
- [x] 全站默认空间模板：admin 在 `site_settings.default_profile_template.custom_css` 管理，用户无自定义时生效。
- [x] 空间背景图片下加可读性遮罩，深色文字压图时也能看清。
- [x] 空间分页：投稿超过 24 条时显示“加载更多”。
- [x] 空间排序：最新 / 最多播放；切换排序失败会回到“最新”并保留已加载的多页列表和页号，快速来回切换时旧请求结果不会覆盖当前列表，加载更多也会忽略过期的排序请求。Chrome 拦截 views 503 实测：最新页加载到 30 条后切 views 失败仍保留 30 条、页签为最新，再加载更多请求第 3 页得到 40 条。
- [x] 粉丝数、关注数、关注按钮；迁移 0032 让 `user_follow_stats` 排除已禁用账号和已删除画像，粉丝数/关注数与关注列表保持一致（列表本来已排除禁用账号）。Go 测试覆盖禁用粉丝、禁用目标账号时列表和计数都为 0，恢复后回到 1。
- [x] 空间首屏请求带当前账号 token 和画像，`is_following` 刷新后准确，登录态响应为 `private, no-store`，切换画像会重新加载空间状态。Chrome 实测先关注用户 2 再打开 `/u/2`，关注按钮显示“已关注”；测试后恢复未关注。

- [x] 关注关系表 `follows` 与公开计数函数。
- [x] 空间内的关注/粉丝页签与列表；切换关注/粉丝页签或账号时忽略旧页签迟到的分页响应，不会把旧列表追加到新页签；在自己的空间取消关注时该行立即移出关注列表并更新关注数，在粉丝页关注/取关也会同步“关注”页签数字。Chrome 路由拦截实测 `/u/1` 关注页 2 行，点 bob 的“已关注”取消后剩 carol 1 行、页签从“关注 2”变为“关注 1”。
- [x] 收藏分组：创建、改名、删除、筛选、移动稿件；Chrome 实测设置页新建、原地改名、删除、收藏页分组下拉移动和筛选，以及隐私区关键词黑名单保存和清空恢复；收藏页分组列表请求带请求号，快速切换收藏/点赞时旧分组列表响应不会覆盖新列表。
- [x] 收藏/点赞页查询参数同步：当前页签由 URL `kind` 参数决定，切换页签同步写入地址；从 `/library?kind=like` 点账号菜单“我的收藏”或浏览器后退能正确切回收藏/点赞，标题和高亮页签一起更新；新增 `Library.test.tsx` 覆盖初始查询、页签写回 URL、仅查询参数变化时更新页签。
- [x] 分页列表切换账号/画像重置：观看历史、收藏/点赞、通知在账号或画像切换时回到第 1 页并清空旧列表，收藏页同时把分组筛选复位为“全部”，避免旧画像第 2 页内容残留或把新画像第 2 页追加到旧列表。
- [x] 通知页异步操作切换账号隔离：旧账号的“全部已读”或单条已读请求迟到时，不会把新账号通知标成已读、清零未读数，也不会因旧通知已经读过而跳到旧账号目标页；通知列表请求只依赖 token 与账号 UID，不因账号对象刷新重复追加当前页。新增 `Notifications.test.tsx` 两项（旧全部已读不污染新账号、旧单条已读不触发跳转），前端测试 14 文件 26 项。
- [x] 通知点击立即跳转：点未读通知不再等待已读回执请求返回，先按类型跳到目标稿件/评论/私信/空间，后台再提交已读；成功后刷新未读徽标并更新当前列表，失败只保留未读；同一通知已读请求进行中重复点击不会发第二次。`Notifications.test.tsx` 更新为 4 项，覆盖已读挂起时立即跳转和已读失败仍跳转，前端测试 27 文件 62 项。
- [x] 通知时间相对显示：通知列表时间改为“刚刚 / N 分钟前 / N 小时前 / 昨天 / 月日 / 年月日”，保留 `dateTime` 和完整本地时间 `title` 方便悬停查看；新增 `lib/time.ts` 与 `time.test.ts` 覆盖分钟、小时、昨天、跨年、未来时间和非法输入，前端测试 28 文件 70 项。
- [x] 评论时间相对显示：播放页本站评论和源评论时间改用“刚刚 / N 分钟前 / N 小时前 / 昨天 / 月日 / 年月日”，保留 `dateTime` 和完整本地时间 `title`；复用 `lib/time.ts` 并保持源评论“时间 · N 赞”格式。Chrome 路由拦截评论时间实测显示相对时间与完整 time 属性。
- [x] 用户日志动作汉化与分组筛选：设置页日志动作表补全后端全部 50 余个审计动作（发布/编辑视频、稿件互动、关注、评论、弹幕、私信、分组、触发规则、后台管理与举报处理等），筛选下拉按“账号与安全 / 内容与互动 / 管理与站点”三组 optgroup 展示，日志表“对象”列把 `video`、`comment`、`trigger_rule` 等类型名翻译为“稿件、评论、触发规则”等中文。`Settings.test.tsx` 新增筛选分组、全部动作选项和日志行翻译回归，前端测试 28 文件 71 项。
- [x] 后台操作防连点：后台封禁/解封、稿件可见性、批量稿件、批量账号、删除评论、处理举报、清理日志和导出日志统一走同步 `runMutation` 守卫，确认框和请求进行中重复点击不会发第二次请求；全站设置保存也加 ref 守卫。`Admin.test.tsx` 删除评论用例补连续点击只发一次 DELETE 断言，前端测试 28 文件 71 项。
- [x] 收藏分组移动与筛选一致：在当前分组筛选下把收藏移到筛选外时立即移除卡片并减总数，再从服务端刷新第 1 页，避免有多页数据时只删本地卡片导致漏掉顺位补上来的稿件和“加载更多”卡住；移动失败显示“移动分组失败，请重试”并让下拉恢复原分组；迟到响应或切换分组/账号/画像后不再改动新列表。列表请求只依赖登录 token，不因账号对象刷新重复追加当前页。`Library.test.tsx` 增至 4 项（19 项前端测试），Chrome 路由拦截实测移动后卡片 0、副标题“还没有内容”、空状态“还没有收藏”且重新请求列表，控制台无错误。
- [x] 收藏/点赞搜索：`GET /api/me/library` 新增 `q` 参数，按标题、作者、简介做字面匹配（通配符转义），与分组筛选和分页同时生效；Go `TestLibrary` 覆盖命中与无结果。收藏/点赞页新增带搜索图标的输入框，输入停顿 220ms 后自动查询，支持清空按钮、Esc 清空、切换账号/画像复位，无匹配时显示搜索空态和清除关键词按钮，标题下方显示“N 条匹配 / 没有匹配内容”。新增 `Library.test.tsx` 搜索回归，前端测试 21 文件 44 项。
- [x] 收藏/点赞页搜索与分组同步到地址栏：`q` 和 `group` 写入 URL（搜索 220ms 防抖后用 `replace` 更新，切分组用 `replace`，切收藏/点赞保留参数），刷新、分享和从详情页返回能恢复搜索词与分组；浏览器前进后退时输入框和筛选跟随 URL，切换账号/画像清掉 `q`/`group`。`Library.test.tsx` 新增深链参数、搜索写回、分组写回和清空搜索回归（共 7 项），前端测试 28 文件 72 项。Chrome 实测深链恢复、修改搜索后刷新保留、切回全部和清空搜索同步地址栏。
- [x] 关注分组：设置页管理，空间关注列表可直接选分组。
- [x] 分组计数与列表一致：收藏分组计数只统计未删除、公开且已到发布时间的稿件，关注分组计数排除已禁用账号；被隐藏/删除稿件或封禁目标不再让分组标签显示有内容但筛选列表为空。Go 测试 `TestFavoriteAndFollowGroups` 覆盖软删除收藏后分组计数和列表都为 0、恢复后为 1，以及禁用关注目标后计数 0、解封后恢复 1。
- [x] 空间拉黑按钮：写入账号黑名单，首页、搜索和评论立即过滤。
- [x] 空间关注/拉黑异步响应按空间隔离：关注按钮、关注列表行内关注/拉黑请求返回时只在当前空间仍是目标用户才更新关注状态或粉丝数，避免切换空间后旧响应把新空间粉丝数/关注状态改掉。Chrome 拦截延迟 `/api/users/2/follow` 返回 99 粉丝，在 `/u/2` 点关注后 SPA 切到 `/u/1`，响应释放后 `/u/1` 仍显示 0 粉丝和“编辑空间”按钮。
- [x] 空间操作失败反馈：关注、关注/粉丝行内取关或关注、拉黑、关注分组保存、排序切换和加载更多失败时不再静默，统一弹出错误提示；排序失败仍回到“最新”并恢复上一页，关注类失败提示只在仍停留在目标空间时显示。`Space.test.tsx` 新增关注失败提示回归，前端测试 27 文件 67 项。
- [x] 关注与空间互动防连点：空间顶部关注、关注/粉丝行内关注、拉黑、关注分组保存和播放页作者行内关注都加同步 ref 守卫，连续点击只发一次请求；关注类请求返回和 finally 同时校验目标空间、当前账号和画像，切换空间/账号后旧响应不覆盖新状态，拉黑和分组保存期间禁用对应按钮/下拉并弹错误提示。`Space.test.tsx` 新增同步双点只发一次关注请求回归（共 4 项），前端测试 27 文件 68 项；Chrome 路由拦截延迟实测 /u/2 双点关注只发一次请求。
- [x] 空间、稿件、评论举报入口与后台处理。
- [x] 举报弹窗与“全部已读”防重复：`ReportDialog` 用 ref 拦住重复 submit，连续触发只发一次举报请求；通知页“全部已读”请求期间禁用按钮显示“处理中”，用请求号和账号/画像检查避免重复提交和切账号后旧响应清空新数据；`ReportDialog.test.tsx` 覆盖重复提交、请求体和成功关闭，`Notifications.test.tsx` 补连续点击只发一次 read-all 的断言，前端测试 20 文件 40 项。

## P1 播放与互动

- [x] 播放进度写入 `watch_progress`；首次记录写一条 `watch` 事件。
- [x] 首页显示“继续观看”，按画像读取最近进度；继续观看接口应用当前账号黑名单（用户/关键词/来源域名），屏蔽内容不会出现在首页续看条。Go 测试覆盖三类过滤，Chrome 用临时画像保存进度后实测：未屏蔽时显示“示例：花开的时候看到 0:08”，加屏蔽词“示例”后首页续看区消失且标题不出现。
- [x] 观看历史页 `/history`，包含已看完的稿件。
- [x] 观看历史可单条移除或清空：`DELETE /api/me/history/:id` 删除当前画像某条观看进度并写 `watch.remove` 审计，`DELETE /api/me/history` 清空全部进度并写 `watch.clear` 审计，播放事件统计不删；历史卡片右上角增加移除按钮，“清空历史”需确认并显示清空结果，账号切换后旧响应不污染新账号。Go `TestWatchHistory` 覆盖单条移除、重复移除 404、清空数量和历史归零；新增 `History.test.tsx` 覆盖单条移除与清空，前端测试 19 文件 39 项。
- [x] 观看历史按日期分组：历史页按观看时间分“今天 / 昨天 / 月日 / 年月日 / 更早”分组，每组上方显示日期标题和细分隔线，组内沿用原四列/两列/单列卡片网格和进度条；新增 `lib/history.ts` 与 `history.test.ts` 覆盖日期标签和同天合并顺序，前端测试 27 文件 61 项。
- [x] 继续观看链接带 `?t=`，播放器元数据加载后跳转。
- [x] 清晰度偏好从 `global_settings.player_quality` 读取并应用；直链/HLS/DASH 在播放器里选过的清晰度写入本机 `hili.quality.v1`，DASH 通过 videoRenditions 在下次打开时自动固定到同一档，选“自动”会清掉本机偏好。
- [x] 播放倍速记忆：播放器在倍速变化时把 0.25x–4x 的有效倍速写入本机 `hili.playback_rate.v1`，直链、DASH、HLS 三种播放器挂载后自动恢复，元数据加载后再补一次，避免被默认值覆盖；选回 1x 或存储值损坏时清理偏好，不影响清晰度记忆。新增 `playback.test.ts` 覆盖范围校验、存取和损坏值回退，前端测试 22 文件 47 项。
- [x] 登录失效自动清理：`request` 在携带令牌的请求收到 401 时广播 `hili:unauthorized`，会话层只移除令牌匹配的那一个本机账号并回退到其他账号或未登录；受保护页面随后跳到登录页，登录页通过一次性提示显示“登录已过期，请重新登录”。无令牌的登录失败不会误触发。新增 `api.test.ts` 覆盖带令牌广播、无令牌不广播，前端测试 23 文件 48 项。
- [x] 私信发送按对话隔离：发送中的锁定键改为“账号 + 画像 + 目标用户”，连续提交只发一次请求；切换对话后不被旧对话的发送请求锁住，旧请求结束也不会解锁或污染新对话的发送状态。`Messages.test.tsx` 新增连续提交去重和跨对话并发发送回归，前端测试 23 文件 50 项。
- [x] 自动播放设置应用到播放器。
- [x] 弹幕发送、拉取、Canvas 渲染、显示开关、透明度。
- [x] 弹幕发送防重复：发送请求进行中用 ref 拦住连续回车或重复提交，只发一条 POST；切换稿件时重置忙碌状态并让旧稿件 finally 不影响新稿件。Chrome 路由拦截延迟实测连续按两次回车只发一次弹幕请求，无控制台错误。
- [x] 弹幕按视频时间轴绘制，暂停/拖动后按当前时间重算。
- [x] 弹幕密度、屏蔽词和弹幕列表举报。
- [x] 播放器全屏：拦截 Video.js 内层容器全屏，改为外层 `.hili-player` 进入全屏；WebKit 实测 1440×1000 下视频和弹幕 Canvas 都铺满，真实弹幕绘制在画面上，退出按钮与 Esc 都能退出，图标和 aria-label 同步切换。
- [x] 评论回复：使用 `parent_id`，只允许一层回复；删顶层会连带软删除回复；播放页发表/回复评论同步更新“本站”和“合计”评论数，删除顶层评论后拉取最新统计（绕过 10 秒详情缓存）精确更新两个统计列。Chrome 实测创建顶层+回复后“本站 2 / 合计 14”，删除顶层后变为“本站 0 / 合计 12”，回复同时消失。
- [x] 通知深链定位历史评论：从通知进入 `/v/:id?comment=ID` 时，如果目标评论不在第一页，页面会自动继续加载后续评论页直到找到它（最多自动加载 5 页，已加载完、请求中或已经找到时停止），目标评论滚到视口中间并高亮。新增 `commentAnchor.ts` 和 `commentAnchor.test.ts` 覆盖定位判定与停止条件；Chrome 路由拦截实测第一页不含目标时自动请求第 2 页、目标评论出现在 DOM 且带高亮标记，无控制台错误。
- [x] 评论点赞：`comment_likes` 表、RLS、计数与本人状态走 definer 函数。
- [x] 评论排序：最新 / 最热（点赞数优先，再按时间）。
- [x] 评论草稿：按稿件 ID 存在本机，发送成功后清掉。
- [x] 评论与回复快捷键：评论框和回复框支持 `Ctrl/⌘ + Enter` 发送（忽略输入法组合态和长按重复，发送中不重复提交），回复框支持 `Esc` 关闭并清掉回复错误，快捷键帮助同步列出；评论框工具栏显示快捷键提示，手机上隐藏。回复失败的错误改显示在回复表单内部，不再只出现在页面顶部的评论框下方。Chrome 路由拦截实测 `Ctrl+Enter` 发顶层评论、`Meta+Enter` 发带 `parent_id` 的回复、错误出现在 `.reply-form` 内、`Esc` 关闭回复框，控制台无错误。
- [x] 播放页异步操作按稿件隔离：切换稿件后，旧稿件的点赞/收藏/投币/转发、评论提交/删除/点赞、备用源增删和评论“加载更多”响应不会写进新稿件；评论加载更多有读取中禁用态，切换排序或稿件时迟到的分页响应会被忽略。Chrome 拦截延迟分页实测：第一页 20 条点“加载更多”按钮禁用且只发 1 次请求，切到“最热”后旧分页响应返回，页面只保留最热的 1 条评论。
- [x] 互动按钮防重复提交与后端并发串行：观看页点赞/收藏/投币/转发请求期间禁用四个按钮并用 ref 守卫，切稿递增请求代号重置忙碌状态，旧请求 finally 不会解锁新稿按钮；后端 `ToggleReaction` 在事务开始用 `SELECT ... FROM profiles WHERE id=$1 FOR UPDATE` 锁定当前画像，串行同一画像的并发互动，避免双击唯一键冲突、投币超过 2 或开关错位。Chrome 路由拦截延迟实测同步连点 like 两次再点 favorite，只发送 1 次 `{type:"like"}`，请求中四按钮禁用，返回后“点赞 7”高亮且恢复可点；Go `TestInteractionsFlow` 通过。
- [x] 评论点赞防重复与并发串行：评论点赞按钮请求期间禁用，前端用按评论 ID 的 Set 守卫忽略重复点击；后端 `ToggleCommentLike` 同样在事务开头锁定当前画像行，串行同一画像的并发评论点赞，避免双击删除/插入交错导致状态错误。Chrome 路由拦截延迟实测同一评论连续点击两次只发送 1 次 POST，请求中按钮禁用，返回后高亮并显示 5 赞；Go 评论测试通过。
- [x] 播放页切换稿件后的迟到响应与草稿串稿：所有异步成功/失败分支都要求当前路由和稿件 ID 同时匹配，旧稿件点赞/评论/删除/备用源/操作失败提示不会落到新稿件；切稿清空弹幕输入、备用源输入和举报目标；弹幕请求带序号，旧响应迟到不会追加到新稿件或清掉新草稿。Chrome 拦截 `/v/1` 弹幕 POST 延迟，切到 `/v/8` 输入“新稿件草稿”后释放，输入保留且页面没有旧弹幕；拦截 `/v/8` 点赞延迟 503，切回 `/v/1` 后不显示旧错误，控制台无错误。
- [x] 播放页剧场模式：视频页标题行右侧新增“剧场模式 / 退出剧场”胶囊按钮，隐藏右侧清晰度/源信息/相关推荐栏并把下方简介、统计和评论区铺满内容宽度（Chrome 实测主栏从 816px 展开到 1152px），状态写入本机 `hili.theater.v1` 刷新后保留；支持快捷键 `T` 切换，输入框或弹窗内不触发，快捷键帮助同步列出；390 触控模拟下切换后无横向溢出。
- [x] 不感兴趣：播放页入口、按画像权重模型降权、不隐藏稿件，可在设置里清除；首页卡片封面叉号已移除。
- [x] 关注作者事件；播放页相关推荐使用登录态 `/api/videos?limit=10`，应用当前账号黑名单（用户/关键词/来源域名）和画像偏好。Chrome 实测给账号临时加屏蔽词“即时读取检查”后，`/v/1` 相关推荐不再出现该稿件，恢复黑名单后还原。
- [x] 播放页作者行内关注：视频作者行在登录且不是自己的稿件时显示“关注 / 已关注”胶囊按钮，首屏用登录态且 `cache: "no-store"` 的 `/api/users/:uid` 读取 `is_following`，点击调用 `/api/users/:uid/follow` 并更新状态，请求期间禁用按钮并用请求号防止切稿后旧响应改状态。Chrome 路由模拟实测初始“关注”，点击中禁用，返回后变“已关注”并高亮，再点恢复“关注”，无横向溢出和控制台错误。
- [x] 关注/粉丝列表接口分页；前端首屏 30 条，后续补加载更多。
- [x] 个性化响应缓存隔离：认证中间件成功后统一写 `Cache-Control: private, no-store`，覆盖用户空间、首页流、评论、表情、通知、私信、后台等；匿名访问空间/首页保持短缓存并带 `Vary: Authorization, X-Profile-Id`。Chrome 实测关注/取消关注后按钮与接口立即同步，不再读到 10 秒缓存的旧 `is_following`。


## P1 首页、搜索、排行

- [x] 首页与搜索分页，单次 24 条，“加载更多”追加；搜索结果的“清除”链接只清掉关键词并保留当前内容类型筛选。Chrome 实测 `/?q=示例&type=text` 点“清除”后跳到 `/?type=text`，“文字”页签保持选中且搜索词条消失。
- [x] 列表“加载更多”防连点与切换复位：首页/搜索、收藏/点赞、观看历史、通知、空间投稿与关注粉丝列表都加入同步 ref 守卫，连续点击只请求一次下一页；切换筛选、账号、画像、排序或空间时复位忙碌状态并让旧请求不覆盖新状态。空间投稿加载更多在切排序后 ignores 旧响应，观看页评论和源评论加载更多也加 ref 守卫并按稿件/排序隔离。`Library.test.tsx`、`History.test.tsx`、`Notifications.test.tsx` 各新增双点只请求一次回归，前端测试 27 文件 65 项。Chrome 路由拦截实测首页和播放页评论双点“加载更多”只发一次下一页请求。
- [x] 搜索结果按标题完全匹配、前缀、包含、作者/简介分层排序。
- [x] 搜索通配符按字面处理：首页/搜索、搜索建议和后台用户/稿件/评论查询统一用 `escapeLike` 转义 `\`、`%`、`_` 并配合 `ILIKE ... ESCAPE '\'`，搜索“100%”或“a_b”不会把通配符当成任意字符；列表排序补 `id DESC` 稳定兜底。Go `TestSearchOrderAndPaging` 新增含 `%` 和 `_` 的标题及相邻干扰标题，确认搜索和搜索建议只返回字面匹配项。
- [x] 最近搜索（本机最多 8 条，可清除）；桌面和手机搜索框都会记录最近搜索，手机搜索支持 Esc 关闭和 `enterKeyHint=search`。
- [x] 搜索建议（标题前缀优先，顶栏输入时出现）；顶栏搜索框支持上下键切换建议/最近搜索、Enter 选中、Esc 关闭，补 combobox/listbox ARIA。
- [x] 手机搜索建议与最近搜索：手机顶栏搜索不再只是纯输入框，展开后复用同一套搜索建议和最近搜索记录，支持上下键切换、Enter 选中、Esc 关闭并把焦点还给搜索按钮，建议列表有独立 `mobile-search-option-*` 选项 ID 和 combobox/listbox ARIA 属性，最近搜索可清除。Chrome 390 触控模拟实测输入“示例”出现建议、方向键选中并回车跳转、重开显示最近搜索、清除后本地记录为空、Esc 关闭后焦点回到搜索按钮，无横向溢出和控制台错误。
- [x] `robots.txt`、`sitemap.xml`、RSS `/feed.xml` 和 Web App Manifest；Manifest 带 192/512 PNG 图标和 maskable 用途，首页 HTML 带 apple-touch-icon。
- [x] 详情页和空间页注入 Open Graph 标题、简介、封面，链接预览不再显示占位标题。
- [x] 详情页源统计为空兜底：源快照缺失或 `source.stats` 为 null 时，播放页统计列显示 `--`，不再整页崩溃。

- [x] 全站排行：local_heat 与 total_heat 双榜。
- [x] 关闭个性化推荐后，首页退回按站内互动热度排序。
- [x] 热度公式读取 `site_settings.heat_weights` 与半衰期；`/api/rank` 返回榜单缓存使用的 `half_life_days`，排行页标题区显示实际天数，不再写死 7 天。
- [x] 排行结果缓存 60 秒，后台改权重后下一轮生效。
- [x] 排行热度构成展开：每行新增可展开按钮（`aria-expanded`），展开后显示本站统计的点赞、评论、收藏、投币、转发、播放六项数字和口径说明（本站榜只算站内互动，合计榜还含源平台），展开有淡入动画、按钮旋转，切榜自动收起；移动端明细三列排列。新增 `Rank.test.tsx` 覆盖展开/收起和说明文案，前端测试 21 文件 41 项。
- [x] 首页按内容类型筛选（视频 / 文字 / 图文）；标签分类已在第八轮补齐。
- [x] 黑名单过滤：屏蔽用户在首页、搜索、评论区和搜索建议中的可见性；`/api/search/suggest` 支持可选登录态，按当前账号的用户/关键词/来源域名黑名单过滤，匿名保持 10 秒公开缓存，登录态 `private, no-store` 且带 `Vary`。Go 测试覆盖建议过滤和域名过滤，Chrome 实测加入屏蔽词“示例”后搜索建议从“示例：花开的时候”变为空，恢复后还原。
- [x] 关键词过滤：评论、标题、简介。
- [x] 源域名屏蔽：账号级 `blacklist_domains`，首页与搜索生效。

## P1 管理与审计

- [x] 后台用户列表：UID、账号名、状态、注册时间、稿件数。
- [x] 后台列表请求竞态保护：用户/稿件/评论/受阻/解析/举报数据加载只接受最新请求，快速搜索或切换分类时旧响应不会覆盖新结果、分页总数、错误提示或读取态。Chrome 拦截首屏用户列表延迟 900ms 返回 `olduser/共7条`，搜索后 60ms 返回 `newuser/共1条`，旧响应释放后仍保持 `newuser` 和“共 1 条 · 第 1 / 1 页”。
- [x] 后台写操作完成后按当前页面刷新：封禁/解封、隐藏/恢复、批量操作、删除评论、处理举报完成时通过 `loadRef` 调用最新筛选/分页的加载函数，不会用旧分类的闭包覆盖当前列表和分页总数；批量操作成功后清空已选稿件。新增 `Admin.test.tsx` 覆盖评论删除挂起时切回用户页，删除返回后继续请求用户列表并显示“共 90 条 · 第 1 / 3 页”。
- [x] 后台封禁/解封，写 `disabled_at`、递增令牌版本与审计。
- [x] 后台批量封禁/解封账号：`POST /api/admin/users/bulk` 接收 `uids` 和 `ban/unban`，去重、最多 100 个、拒绝包含当前管理员、校验账号都存在，在事务里更新 `disabled_at` / `token_version` 并写 `admin.user_bulk_disable` / `admin.user_bulk_enable` 审计。后台用户表加复选框列和“全选用户”（自己不可选），选中后显示批量封禁/解封条，完成后清空选择并刷新当前页。Go 测试覆盖批量封禁/解封、自封拒绝、缺失 UID 回滚和空列表拒绝；`Admin.test.tsx` 新增全选跳过管理员并提交 `[9,10]` 的回归。
- [x] 后台稿件列表：状态、来源、播放量。
- [x] 后台批量隐藏/恢复/删除稿件，单事务。
- [x] 后台写操作与审计同事务：封禁/解封、单稿可见性、批量稿件、删除顶层评论连带回复、处理举报全部改为同一数据库事务内写业务数据和审计日志，日志失败或审计画像不存在时业务改动一起回滚。Go 测试在 `TestAdminManageFlow` 里用不存在的画像 ID 触发审计插入失败，逐项断言稿件可见性、评论、关注账号封禁和举报状态全部保持原值，正常画像操作仍成功。
- [x] 后台评论列表与软删除；删除顶层评论时同步软删除其回复，避免回复成为计数可见但列表看不到的孤儿评论。Go 测试覆盖删除顶层后回复 `deleted_at` 非空、后台评论搜索为 0。
- [x] 后台受阻统计：按稿件汇总受阻次数和受阻流数量。
- [x] 日志保留清理任务：每 6 小时跑一次，后台可手动触发。
- [x] 后台查看解析失败日志：只存主机名、错误码和次数。
- [x] 审计日志导出 CSV，仅 admin，防公式注入。
- [x] 后台举报列表显示被举报稿件标题、评论正文、用户名；评论可直接跳转定位；支持待处理/已处理/已忽略筛选。

## P2 解析层

- [x] HLS 源支持：`mode=hls`，hls.js 播放；服务端代理重写 m3u8，子分片用 HMAC 签名地址；清单请求忽略 Range 且接受上游 206，Chrome 用临时 Mux 测试流验证签名子请求和 320×184 播放；HLS 播放器隐藏原生全屏按钮并新增与 DASH/直链一致的容器全屏按钮，弹幕 Canvas 一起铺满。
- [x] 同一稿件多源合并：作者可给视频添加备用源，解析后流按 `平台-清晰度` 合并，可删除。
- [x] 直链刷新状态机：5 分钟内 2 次 403/410 且距上次刷新 20 分钟，异步重解析源并替换直链。
- [x] 播放失败时提示“源可能暂时不可用”并重试：DASH 通过 DashAdapter 的 `error` / `playbackError` 事件转发到播放器错误态，Chrome 模拟清单 502 和分片 503 均出现提示，点击重试后恢复播放；后端直链刷新状态机已接。
- [x] 播放失败遮罩限制在播放器画框内：`.player-frame` 补 `position: relative`，Chrome 拦截流请求触发错误后遮罩与播放器同为 1152×648、顶边 92，不再覆盖整页挡住弹幕栏、相关推荐和评论区，遮罩内重试按钮可见。
- [~] B 站登录 Cookie 配置：部署级 `parsing.bilibili_cookie` / `HILI_BILIBILI_COOKIE`，只用于 API 请求，不落库不打日志；真实登录 Cookie 的高清晰度效果还没实测。
- [x] 源音乐、作者头像、作者简介映射到详情页源信息。
- [x] 源评论正文与弹幕：B 站稿件读取公开评论第一页/分页和弹幕 XML，缓存 10 分钟；播放页显示源评论并合并源弹幕；Chrome 实测 `/v/4` 展示 3 条源评论且源弹幕接口失败时不影响本平台界面。
- [x] 源评论作者头像展示：`SourceComment.avatar` 原本已从 B 站公开接口返回但页面未渲染；播放页源评论区改为头像 + 作者名/时间/点赞行，使用统一 `AvatarImage` 组件，外链失败回退作者首字，窄屏元信息自动换行，正文与作者信息左对齐缩进。
- [x] 解析失败的结构化错误码，前端分别提示；Chrome 实测发布页非法链接返回 400 时显示中文提示并保留输入。
- [x] yt-dlp 版本由 go-ytdlp v1.6.1 固定为 2026.11.23，默认校验；可配置预装路径跳过下载。

## P2 账号与安全

- [x] 邮箱验证：SMTP 发信、一次性令牌、未验证限制发布/评论/互动等写操作。
- [x] 找回密码：邮件令牌、30 分钟有效、重置后旧登录全部失效。
- [x] 敏感账号接口限流：修改邮箱、重发验证邮件、修改密码每个接口按 IP 限制 5 次/分钟，超限返回 429 `rate_limited` 和 `Retry-After: 60`，避免登录态下暴力猜当前密码或反复发信；实测 `resend` 第 6 次返回 429。
- [x] 登录设备列表与单设备撤销：记录 UA/IP/最近活动，支持撤销单个设备或退出其他设备。
- [x] API Key 失败请求的 IP 限流：1 分钟 20 次失败后拒绝。
- [x] CSP：默认同源，图片/媒体白名单，禁止 object、base 和表单外跳。
- [x] Markdown 渲染：goldmark 渲染 + bluemonday 白名单过滤，原始 HTML 丢弃，外链加 nofollow。
- [x] 空间 CSS 沙盒。
- [x] `accounts` 列级 GRANT，只允许更新用户字段，不能改 `uid`、`is_admin`。
- [x] `package-lock.json` 提交，CI 改 `npm ci`。
- [x] 依赖升级自动化：`.github/dependabot.yml` 每周检查 Go 模块、`web` npm 依赖和 GitHub Actions，minor/patch 分组提 PR，主版本单独提。
- [x] `govulncheck` 与 `npm audit` 进 CI。
- [x] 账号与邮箱常见校验文案中文化：账号名/密码/邮箱格式、注册关闭、账号名或邮箱被占用、改名冷却、当前密码错误、邮箱验证与重置链接失效等后端 `Invalid` 文案改为中文，错误码和状态码保持不变。
- [x] 互动与社交校验文案中文化：评论/回复、弹幕、私信、举报、关注、分组、收藏、表情、画像和 API Key 的名称/长度/数量/重复等校验错误改为中文，错误码和状态码保持不变。
- [x] 投稿、空间、备用源、触发规则与后台校验文案中文化：文字稿/图文稿、空间头像简介背景与自定义 CSS、源链接与解析错误、备用源、触发规则条件/动作/JSON、后台设置和批量操作、站点名称等后端错误改为中文，错误码和状态码保持不变。
- [x] API 路由层常见错误文案中文化：未登录、无权限、服务器错误、内容不存在、请求 JSON 无效、各资源 ID 无效、画像不存在、邮箱未验证、限流和源站/HLS 拉取失败等响应错误改为中文，错误码和状态码保持不变。
- [x] 网站开源声明：新增 `/about` 页面，列出不使用媒体存储、源平台只读、版权合规三条原则和 15 个直接用到的开源项目、许可证与外链；登录/认证页底部、我的页和账号菜单都有入口，匿名可直接访问。
- [x] 依赖许可证清单：`docs/licenses.md`。
- [x] LICENSE（MIT）。

## P2 数据与统计

- [x] `video_stats_daily` 按天汇总：启动时和每 6 小时写已完成日期，统计接口优先读汇总。
- [x] 稿件统计接口：播放/点赞/评论/收藏时间序列。
- [x] 作者后台图表：`/v/:id/stats`，总计卡片与按天柱状图。
- [x] 稿件数据页交互图表：柱状图上方增加“播放 / 点赞 / 评论 / 收藏 / 投币 / 转发”六个指标页签，支持左右键/Home/End 切换；每个柱条是可聚焦按钮，悬停或聚焦时头部读数显示具体日期和值，柱条用深色高亮，柱高随指标平滑过渡。读取 effect 改为依赖 token，数据页在 1440/390 宽无横向溢出；新增 `Stats.test.tsx` 覆盖指标切换和悬停/聚焦读数，前端测试 18 文件 32 项。
- [x] 位置：手动城市和 GeoIP 自动 IP 属地（需部署 GeoLite2 City 数据库，未配置时自动跳过）；用 MaxMind GeoIP2 City 测试库实测 `81.2.69.160` 返回“英国 · 英格兰 · 伦敦”，非法 IP 返回空，新增可选 `HILI_TEST_GEOIP_DB` 测试。
- [x] 评论区作者位置：评论和回复列表按作者 UID 批量读取 `accounts.location_city` 和 `ip_location`，返回 `author_location` / `author_ip_location`（无值返回 null），播放页评论元信息在有值时显示手动城市和“IP 属地：...”，窄屏自动换行；不新增表或迁移，沿用账号公开位置字段。Go `TestInteractionsFlow` 覆盖评论作者设置为杭州和英国伦敦后列表返回两项位置。
- [x] 通知表与站内通知：回复、评论、关注、点赞；Chrome 实测未读通知行、未读数文案和“全部已读”按钮，点击后未读清零、按钮禁用且数据库写入 read_at。
- [x] 通知筛选与稳定分页：通知列表接口支持 `unread=1` 只返回未读项且 `total` 同步过滤，列表按 `created_at DESC, id DESC` 稳定排序；“通知”页新增“全部 / 未读”标签（支持方向键/Home/End），切换时回到第 1 页并清空旧列表，未读筛选下“全部已读”清空当前列表，空状态显示“没有未读通知”。Go 测试覆盖只读一条后未读筛选为 3 条；`Notifications.test.tsx` 新增未读筛选请求回归，前端测试 18 文件 38 项。
- [x] 触发任务 CEL：写入时 parse + check，点赞/收藏/投币/转发/评论时评估，支持日志和站内通知；Chrome 实测设置页创建、停用、启用、删除规则。
- [x] 定时发布调度器：每分钟扫描到点的定时稿件，给粉丝发一次 `publish` 通知；事务回滚后下一轮自动重试。
- [x] 表情包管理页与评论/私信选择器：设置页可添加公开/私有外链表情；评论和私信输入框有表情选择器，消息气泡会把 `:名称:` 渲染为表情图片。
- [x] 从评论和私信收藏他人表情：别人发布的公开表情在评论和私信正文中显示为带“+”角标的可点按钮，登录用户点击即复制名称和外链保存为自己的私有表情（`is_public: false`），保存后按钮变为普通已拥有表情并弹出“已添加表情 :名称:”提示；自己的表情不显示收藏按钮，账号切换/请求竞态不会把旧账号收藏写入新账号。`Emoji` 列表按名称去重并优先自己的副本，保存后前端同时过滤同名旧项避免选择器重复；`CreateEmoji` 把同名唯一索引冲突映射为中文“已经有同名表情了”。Go 测试覆盖重复名称拒绝、跨账号复制公开表情和列表去重；`CommentText.test.tsx` 覆盖点击回调与自己的表情不显示按钮，`Messages.test.tsx` 覆盖私信正文点击收藏、请求体和提示；Chrome 路由模拟实测按钮、POST 和提示。
- [x] 私信：一对一对话、未读计数、消息通知和设置门禁；按账号做 RLS。
- [x] 禁用账号的私信一致性：会话列表和未读计数都排除已封禁对方，避免出现无法打开的会话或清不掉的未读角标；对方解封后历史会话和未读恢复。Go 测试覆盖禁用后列表/未读为 0、打开对话被拒、解封后恢复。

## P1 文字稿与图文稿

- [x] `POST /api/posts`：`text` 与 `image_text`，标题、正文、封面、简介、定时发布校验。
- [x] 正文存 `body_md`，读取详情时渲染为 `body_html`。
- [x] 原始 HTML、脚本、`javascript:` 链接过滤；图片只放行 http/https。
- [x] 首页与空间包含文字稿；卡片区分视频、文字、图文。
- [x] 详情页文章版式：封面、标题、作者、正文、互动、评论。
- [x] 发布页 `/publish/post`：类型切换、Markdown 输入、定时发布；编辑地址中的非法稿件 ID（如 `/publish/post/abc`）不再卡在“正在读取稿件”，显示“稿件 ID 无效”并提供去写一篇入口。Chrome 实测错误提示、`/publish/post` 链接和加载态正常。
- [x] 发布页解析与提交竞态：解析请求带序号并校验当前链接，修改链接或重新解析后旧响应不会覆盖当前预览和表单字段；发布/文字稿创建和保存用 ref 加 state 双重忙碌守卫，发布中锁定源链接解析，重复 submit 只发一次写请求。新增 `Publish.test.tsx`（迟到的旧解析响应被丢弃、重复提交只有 1 次 POST）和 `PublishPost.test.tsx`（重复提交只有 1 次 POST），前端测试 12 文件 22 项。
- [x] 文字/图文发布本地草稿：新建文字或图文时标题、封面、简介、正文、定时时间和类型自动写入本机 `hili.post_draft.v1.<uid>`，按账号隔离；刷新或重进页面自动恢复并显示“已恢复上次未发布的草稿”提示和“丢弃草稿”按钮，发布成功后清除，重新写一篇和丢弃也会清掉本地草稿，空表单不留草稿。`PublishPost.test.tsx` 新增恢复/继续保存/丢弃和发布成功清除回归，前端测试 27 文件 66 项。
- [x] 文字/图文 Markdown 预览：新增 `POST /api/posts/preview`（需登录、画像、已验证邮箱），复用服务端 `markdown.Render` 和 100KB 限制返回过滤后的 HTML 与图片数量；发布/编辑页正文区新增“编辑 / 预览”页签，切到预览 250ms 防抖请求并显示“正在更新预览…”，用 `.prose` 排版渲染，空正文和错误有提示，返回编辑保留正文。Go `TestPreviewPostMarkdown` 覆盖安全过滤、图片计数、空正文和超长拒绝；`PublishPost.test.tsx` 新增预览请求、加载态、渲染和切回编辑回归（共 3 项），前端测试 28 文件 73 项。Chrome 实测真实接口渲染标题/加粗并丢弃脚本标签。
- [x] 稿件编辑与重新渲染（发布后修改标题/正文）。
- [x] 图文正文图片统计（详情和作者数据页）；前端给正文图片加懒加载和异步解码，外链加载失败标记为“图片加载失败”。

## 前端重设计

- [x] 认证页统一极简风格：注册、忘记密码、重置密码、邮箱验证都改用共享 `AuthFrame` 居中布局，去掉侧栏说明和源站列表。
- [x] 密码输入统一可见性切换：新增共享 `PasswordInput` 组件，登录、注册、建站引导、设置页邮箱当前密码和修改密码弹窗统一使用带眼睛图标的可见性按钮，按钮带“显示密码/隐藏密码”动态 `aria-label`、`aria-pressed` 和 `title`；设置页邮箱当前密码保持紧凑宽度。`ui.test.tsx` 新增可见性切换和输入回调测试，前端测试 21 文件 42 项。
- [x] 认证页补品牌标记、柔和背景、卡片进入动画和成功/错误提示框；重置密码成功和验证成功提供明确下一步。
- [x] 移动端首页恢复单列大封面，不再使用双列小卡；标题和元信息字号恢复可读大小。
- [x] 移动端封面去掉源平台文字标签和“不感兴趣”叉号；不感兴趣改为封面下方轻量文字操作，仍只影响当前画像推荐。
- [x] “我的”页桌面布局：顶部空间横幅与头像叠放、用户名/UID/属地/加入月份，右侧个人主页和设置按钮。
- [x] “我的”页真实计数：接入历史、收藏、点赞、私信未读、通知未读接口，不显示假数据；未读项带红点。
- [x] “我的”页最近观看：读取 `/api/me/continue`，显示封面、进度条和观看位置，可跳转继续播放。
- [x] “我的”页创作与账号双面板：保留发布视频、写文字稿、账号设置入口，并显示邮箱验证状态、画像数和注册时间。
- [x] “我的”页手机布局：3+2 指标网格、头像与按钮自适应、最近观看横向滑动，437px 宽无横向溢出。
- [x] 首页恢复原版：撤回单列大封面改写，恢复原网格间距、卡片字号、继续观看宽度和内容边距。
- [x] 首页封面去掉“不感兴趣”叉号：视频卡片不再渲染覆盖按钮，播放页仍保留不感兴趣入口。
- [x] “私信”页桌面双栏：左侧会话列表 + 搜索过滤，右侧对话区，整体高度随视口收紧。
- [x] “私信”页会话列表：头像、最后一条消息、时间、未读角标和当前会话高亮。
- [x] “私信”页聊天气泡：按日分隔、己方/对方气泡区分、时间显示，自动滚到底部。
- [x] “私信”页输入区：自适应高度输入框、Enter 发送、Shift+Enter 换行、字数统计和发送中状态。
- [x] “私信”页手机布局：列表与对话按路由切换，对话页提供返回按钮，437px 宽无横向溢出。
- [x] “私信”页加载/空/错误状态：骨架屏、空对话提示、打开失败可重新读取。
- [x] 私信发送竞态处理：发送请求返回时只在当前对话仍是目标用户时追加消息，切到别的对话后不会把上一条消息插进新对话，也不会清掉新对话里正在输入的内容。Chrome 拦截延迟发送实测从 bob 对话发送后立刻切到 carol 并输入草稿，延迟响应返回后 carol 对话无 bob 消息、草稿保留。
- [x] 私信发送失败与切换账号隔离：发送请求失败时只在当前对话仍是目标、当前账号和画像都没变时才显示错误，切到其他对话或账号后旧回复迟到不会写入新对话，也不会用旧账号 token 刷新会话列表；`Messages.test.tsx` 新增发送中切到 carol 对话后旧请求返回 503，carol 对话不显示旧错误的回归，前端测试 13 文件 24 项。
- [x] 私信会话列表请求竞态：`/api/messages` 多次刷新只让最后一次响应写入列表，较早的慢响应不会把刚发送后的“新预览/未读 0”覆盖回旧数据。Chrome 拦截首屏会话列表延迟 900ms、发送后刷新延迟 60ms，最终列表保持“new preview”且没有未读角标。
- [x] 空间编辑弹窗改为双栏可视化面板：左侧实时预览默认空间，右侧分组表单，底部固定保存和取消。
- [x] 空间编辑实时预览：头像、简介、上/下部/整体背景输入或点击预设色后立即反映在预览里。
- [x] 三层背景控制：每层带颜色预设、当前颜色块、清除按钮；被整体背景覆盖的空层显示提示。
- [x] 空间编辑手机布局：预览在上、表单在下，弹窗限制在视口内，底部按钮整行；437px 宽无横向溢出。
- [x] 空间编辑保存：Chrome 修改简介和上部背景预设后实时预览同步，保存后接口返回新值；自定义视图保存后 iframe URL 带版本参数重新拉取，避免 30 秒缓存显示旧内容。
- [x] 空间保存后默认视图立即显示新资料：保存后用带登录态且 `cache: "no-store"` 的 `/api/users/:uid` 请求刷新空间，避免浏览器复用初始 10 秒公开缓存导致保存后简介/背景仍是旧值；`request` 助手新增可选 `cache` 参数。Chrome 实测修改简介保存后默认视图立即显示新简介，`/api/users/1` 响应为 `private, no-store`，恢复原简介后正常。
- [x] 空间编辑器快速主题：新增“纸白 / 晨雾 / 暖砂 / 海盐 / 薄暮 / 青瓷”六套轻量主题卡片，每张带三层背景缩略预览和选中勾标；点击一次套用上部、下部、整体背景，选中状态按当前三层值实时匹配，仍可逐层改颜色、图片或清除。主题配色全部是浅色系，继续走现有背景值校验，不引入新依赖。
- [x] 设置页空间区复用快速主题：把主题卡片抽成 `SpaceThemePicker` 组件，空间编辑弹窗和“设置 → 空间”共用同一套六张主题卡；设置页紧凑模式两列显示，点击同步更新上部/下部/整体背景输入框和选中状态。`Settings.test.tsx` 新增主题套用回归，Chrome 设置页实测套用“海盐”后三个输入框与选中卡一致，未保存不写库。
- [x] 空间编辑器预览设备切换：预览标题区新增“桌面 / 手机”分段按钮，手机预览收窄到 260px 圆角画框，头部改为纵向堆叠、头像缩小、下部留白收紧，切换有过渡动画；手机端弹窗实测无横向溢出。
- [x] 空间编辑器草稿状态与快捷键：底部显示“有未保存的改动”提示和红点，新增“还原”按钮回到打开编辑器时的内容（未改动时禁用）；支持 `Ctrl/⌘ + Enter` 提交，并用 ref 防止保存中重复提交。
- [x] 空间编辑未保存关闭确认：编辑弹窗取消/关闭/遮罩触发时，如果有未保存改动会先确认“放弃未保存的空间修改？”，取消确认留在编辑器，确认后放弃并关闭；保存中禁止关闭和取消，避免请求返回时操作已卸载的弹窗。`Space.test.tsx` 新增未保存关闭测试，前端测试 21 文件 43 项。
- [x] 空间编辑器整体背景实时预览修正：预览根节点应用整体背景，上下层留空时显示透明让整体背景透出；Chrome 实测“青瓷”主题下根节点为 `rgb(239, 246, 242)`、上下层透明，保存“暖砂”后接口和默认视图都为 `#f8f4ec` / `#fffdf9`，随后恢复预览账号原值。
- [x] 空间编辑体验测试：新增 `spaceThemes.test.ts` 3 项覆盖主题匹配、大小写/空白和整体层主题，新增 `Space.test.tsx` 覆盖主题选择、设备切换、草稿状态与还原；Chrome 1440 和 390 触控模拟完成主题应用、设备切换、整体预览、快捷键保存和恢复，无控制台错误。
- [x] 弹窗组件支持 `size="xl"` 和独立头部样式，旧弹窗宽度不变。
- [x] 统一焦点反馈：全局 `:focus-visible` 红色描边，主按钮/发送按钮/预设色加大偏移，视频卡片焦点落在封面上。
- [x] 增加键盘“跳到主要内容”链接和 `main#main-content`，导航链接补 `aria-current="page"`。
- [x] 页面切换增加 220ms 淡入上移动画，外层使用 `.page-stage`，不改变各页面自身布局。
- [x] `prefers-reduced-motion`：基础样式全局缩短动画和过渡，各新组件单独关闭动画和过渡。

- [x] 登录页错误中文：账号密码错误时把后端统一的 `unauthorized` 文案显示为“账号名或密码不正确”，不改变后端不区分失败原因的响应。
- [x] 登录后回跳保留查询参数且防外跳：未登录访问受保护路由时 `next` 带完整 pathname+search+hash；已登录时 Auth 守卫也按 `safeNextPath` 回跳，修复登录完成与守卫竞争导致总是回首页的问题；`safeNextPath` 拒绝外部地址、`//`、反斜杠和控制字符，新增 2 项单元测试。Chrome 实测登录后回到 `/library?kind=like` 并显示点赞，观看页点登录保留 `t`/`comment` 参数，恶意 `/%5Cexample.test` 回首页。
## 前端导航与登录

- [x] 移动端排版调整：底部 5 项导航、内容留白收紧、首页 2 列卡片、播放区域适配安全边距、弹幕设置纵向布局。
- [x] 导航“设置”改为“我的”，新增 `/me` 页面：个人主页、观看历史、点赞、收藏、私信、通知、发布和设置入口。
- [x] 底部导航在“投稿”和“我的”之间加入“私信”，带未读角标。
- [x] 登录页改为极简居中样式，去掉侧栏说明。

## 画像切换

- [x] 右上角账号菜单列出当前账号的全部推荐画像，标出当前和默认画像，点击即可切换并关闭菜单；菜单内容过长时限制高度可滚动，不改设置页原有入口。

## 就地设置

- [x] 播放页弹幕栏直接展开弹幕设置：开关、透明度、密度、屏蔽词都就地保存，不再跳设置页。
- [x] 设置页保存单项不重置其他草稿：账号名、邮箱、位置只在对应账号字段或账号切换时同步到输入框，切换账号同时清空当前密码和报错；Chrome 实测在账号设置里填写未保存的账号名和邮箱草稿，再切换自动播放开关并恢复，两个草稿都保留。
- [x] 设置页全局开关乐观更新与串行保存：自动播放、显示弹幕、个性化推荐等开关点击后立即反映状态，连续快速点击会按顺序合并保存，不会用旧状态重复发送同一个值；保存失败会清掉未确认改动并重新拉取账号状态。Chrome 拦截延迟 PATCH 实测快速双击自动播放发出 `false` 后 `true` 两个串行请求、同时最多 1 个请求、最终开关回到开启；模拟 503 时显示错误并保持服务端状态。
- [x] 设置页切换账号后的全局设置队列：账号切换会重置保存队列和 Promise，并递增队列代号，旧账号迟到的响应或错误不会清空新账号的待保存开关或把新账号队列的完成回调清掉。新增 `Settings.test.tsx` 覆盖旧账号 PATCH 挂起时切到新账号再切换“显示弹幕”，新账号立即用自己的 token 发出 PATCH；旧账号随后返回 503 不显示旧错误，也不影响新账号保存；前端测试 13 文件 23 项。
- [x] 设置页异步操作与切换账号隔离：密钥、日志、触发规则、登录设备、分组这几个加载器在请求前后都检查账号和画像，旧账号迟到响应不会覆盖新账号列表；保存账号名/邮箱/空间/位置、改密码、撤销设备、画像增删、密钥操作、表情、分组、触发规则、清除不感兴趣等操作完成后只在原账号/画像仍匹配时更新本地状态、弹窗和提示。切换账号时清空密钥明文弹窗、密码输入、各类错误/忙碌状态和旧列表，分组刷新增加请求号并校验当前分组页签。`Settings.test.tsx` 新增用例：账号 A 删除密钥挂起时切到账号 B，旧请求返回后 B 的密钥备注保持不变；前端测试 18 文件 35 项。
- [x] 设置页私有列表请求竞态保护：密钥、操作日志、触发规则、登录设备列表只接受最新请求响应，失败提示和日志读取态也只由最新请求更新。Chrome 拦截日志首屏延迟 900ms、切换筛选后延迟 60ms 的两组请求，最终表格保持筛选后的“登录 / 2.2.2.2”记录，旧响应没有覆盖；旧请求不会提前解除读取态。
- [x] 播放页就地弹幕设置不重载播放器：保存弹幕设置触发的账号更新不再让稿件详情/评论/观看者请求重跑，播放器元素保持不变、播放进度继续；切换稿件/画像时观看者状态会先清空再读取。Chrome 实测 `/v/1` 播放中切换弹幕开关，视频元素未重建、进度从 0.14 秒继续到 1.78 秒，网络只保留首屏详情/评论/弹幕/观看者请求；弹幕设置保存串行合并，连续切换开关按顺序发送且播放器不重建。
- [x] 空间页作者点击“编辑空间”直接打开面板修改头像、简介、三层背景和自定义 CSS。

## P2 前端工程

- [x] 未读角标刷新：通知和私信未读数除了路由切换刷新外，窗口重新获得焦点、页面从后台恢复可见和每 60 秒可见状态下都会重新拉取，避免长时间停留后角标过期；打开私信对话或标记通知已读后会触发全局未读刷新事件，侧栏角标立即同步。
- [x] 路由滚动处理：SPA 前进/切换路由回到页面顶部，浏览器后退按 history key 恢复上次滚动位置；按 history key 存 sessionStorage，hash 跳转不覆盖，恢复时忽略页面切换瞬间的滚动钳制。
- [x] 路由级错误边界，页面懒加载，失败可重新加载。
- [x] 静态资源缓存头：带哈希的 `/assets/*` 返回 `Cache-Control: public, max-age=31536000, immutable`，图标/favicon 缓存 1 天，HTML 入口保持 `no-cache`；e2e 测试检查资源缓存头。
- [x] 响应 gzip：客户端发送 `Accept-Encoding: gzip` 时压缩 `/assets/*` 和 `/api/*` JSON，响应带 `Content-Encoding: gzip`、`Vary: Accept-Encoding` 并移除原 Content-Length；Range 请求、`/api/stream/*`、`/api/manifest/*` 不压缩，e2e 测试解压比对资源与 API 正文。


- [x] 首页骨架按真实卡片高度重排，标题两行加一条元信息。
- [x] 播放器 chunk 预加载：视频卡片悬停或聚焦时预取。
- [x] 播放器分包：DASH 适配器和 dash.js 拆成按需加载的独立 chunk，直链/HLS 播放页不再下载 DASH 代码；Player 主 chunk 从 1.14MB/336KB gzip 降到 268KB/76KB gzip。

- [x] 客户端页面标题：新增 `useDocumentTitle`，首页、排行、播放页、空间、我的、设置、私信、历史、收藏/点赞、通知、发布、数据、后台、认证页和建站引导随路由更新 `标题 · 站名`；站点信息返回后不再覆盖服务端注入的详情标题。
- [x] 弹窗焦点管理：打开时聚焦弹窗，Tab / Shift+Tab 在弹窗内循环，Esc 关闭并把焦点还给触发按钮；新增 `Modal.test.tsx` 覆盖，Chrome 实测空间编辑弹窗 28 个可聚焦控件与焦点回归。
- [x] 表情选择器键盘交互：按钮带 `aria-haspopup` / `aria-expanded`，方向键在表情网格中移动焦点，Esc 关闭并把焦点还给按钮；`EmojiPicker.test.tsx` 覆盖打开、方向键、点选和 Esc。
- [x] 账号菜单语义：11 个账号菜单项标记 `role="menuitem"`，支持方向键/Home/End 在菜单项间移动焦点，Esc 关闭后焦点回到账号按钮；Chrome 在 390 触控模拟下验证数量、展开状态、方向键焦点和 Esc 归焦。
- [x] 表单与链接无障碍名称：播放页弹幕输入和评论框、设置页空间/密钥备注/播放清晰度/弹幕屏蔽词/黑名单/日志筛选、后台搜索和全站配置、排行榜封面链接都补了 `aria-label`；Chrome 复扫 18 条路由无未命名字段、无未命名按钮/链接、无重复 ID。
- [x] 手机搜索无障碍：顶部搜索按钮补 `aria-expanded`/`aria-controls`，打开的搜索栏关闭按钮补 `aria-label="关闭搜索"`；按 Esc 或点关闭都把焦点还给搜索按钮。Chrome 390 触控模拟实测打开搜索栏焦点在输入框，关闭后回到 `mobile-search-btn`，各展开状态扫描无未命名控件。
- [x] 举报与评论回复输入框无障碍名称：举报弹窗原因框补 `aria-label="举报原因"`，评论回复框补 `aria-label="回复内容"`；Chrome 390 扫描举报弹窗、表情选择器、空间编辑弹窗和设置页均无未命名字段/控件，回复框聚焦且名称正确。
- [x] 键盘选项语义补齐：文字稿发布页的类型单选组用方向键在文字稿/图文稿之间切换并移动焦点，未选中项 `tabIndex=-1`；稿件数据页 7 天/30 天切换补 `role="tab"`、`aria-selected` 和左右键/Home/End 支持。Chrome 390 触控模拟实测方向键切换类型后封面字段出现，数据页方向键切到 30 天并刷新“近 30 天”标题。
- [x] 全站设置保存后立即同步站点信息：后台保存 `site_name` 等设置后重新拉取站点信息，侧栏站名和当前页面标题同步更新，无需刷新。Chrome 实测把站点名改为“临时预览站·测”保存后侧栏和标题立即变化，恢复原名后也立即恢复。
- [x] 全站设置页读取请求竞态保护：切换画像时旧的全站配置响应不会覆盖新画像的配置值、错误提示或读取态。Chrome 用临时画像和延迟路由拦截实测：默认画像配置延迟 900ms、临时画像 60ms，切换后输入框保持“新画像配置”，旧响应释放后未被覆盖。
- [x] 全站设置生效与校验：`ytdlp_concurrency` 改为可动态调整的并发信号量，启动时 `ApplyRuntimeSettings` 从数据库读取、后台保存后立即 `SetParseConcurrency`；`ip_rate_limit` 由公开接口限流中间件按请求读取站点缓存并更新限流上限，后台改完下一次请求即生效。后台校验站点名、日志保留天数、解析并发、公开接口限流、热度半衰期、服务端口和热度权重的类型与范围，并拒绝非法默认模板 CSS。修复后台热度权重缺少 `coin` 时显示 0 的问题，默认值改为与后端一致的 3。Go 测试覆盖动态信号量、限流上限变更、设置校验和后台更新应用并发；curl 实测默认公开接口 `200/200/200/429`，改成 5 后立即变为放行，非法 0 返回中文 400；Chrome `/admin/settings` 显示投币权重 3，填 0 保存显示“公开接口限流需为 1 到 10000 的整数”。
- [x] 标签页语义：首页稿件类型、收藏/点赞切换、设置分组类型、空间投稿/关注/粉丝和排序、后台分类与举报状态统一补 `role="tab"` 与 `aria-selected`，列表补 `aria-label`；所有 tablist 支持左右键、Home/End 切换并触发选中。
- [x] 图片懒加载与 `decoding="async"`，CI 检查所有 `<img>` 带异步解码。
- [x] 评论区虚拟化：评论项使用 `content-visibility: auto` 和固有尺寸占位，跳过屏幕外布局和绘制。
- [~] 移动端播放器全屏：全屏时在小屏请求横屏锁定，补了全屏铺满样式；真实手机横屏还没实测。
- [x] 键盘快捷键帮助弹窗：`?` 打开，播放器快捷键也列出来。
- [x] 播放器控件中文化：接入 Video.js 官方 `zh-CN` 语言包并用 `I18nProvider` 固定中文，直链和 DASH 播放器按钮/时间/菜单/投屏/画中画/全屏的无障碍标签和提示改为中文；Chrome 实测控件标签全中文，菜单显示“速度 1×”，全屏进入/退出标签在“全屏”和“退出全屏”之间同步且全屏元素仍是 `.hili-player`。
- [x] 白色页面文本对比度已调到 AA 并进 CI；Chrome 1440/1024/390 截图检查播放器圆角、白色页面边界和深色控制条对比度，未见黑边溢出或控件看不清。
- [x] 组件测试：VideoCard（链接/文字稿/封面失败回退）、AvatarImage 回退、CommentText 表情替换；CI 跑 `npm test`。
- [~] 视觉回归：Chrome 实测 1440/1024/390 宽 18 张主路由截图无横向溢出，WebKit `npm run visual` 另测 21 张（新增 `/about`）；390 为视口模拟，真实触屏设备仍待测。

## 文档同步

- [x] 更新 README、usage、architecture、security、design-notes、development、api：补齐认证/设备、空间自定义视图和可视化编辑、DASH/HLS 与刷新状态机、视频源/私信/举报/触发规则/定时发布、CSP/Markdown/沙盒、CI 检查项和当前限制。
- [x] 修正文档中过期的“未接入”描述：全屏弹幕、举报入口、对比度/边界检查、视觉脚本基线、npm ci 和性能预算。

## 已完成（按阶段）

### 基础

- [x] Go + Gin + pgx + golang-migrate + PostgreSQL 18。
- [x] 配置、日志、优雅关闭、统一错误、请求 ID、CORS、安全头。
- [x] 迁移 0001 到 0006。
- [x] 角色分离：`hili_app` 无 BYPASSRLS，`hili_admin` 有。
- [x] RLS + FORCE + NULLIF 事务级作用域。
- [x] CI 三段：Go、Postgres/RLS、前端构建。

### 账号

- [x] 注册、登录、argon2id、JWT、改密踢旧令牌。
- [x] 双 API Key、只显示一次、备注、删除、重生成。
- [x] 公开 API v1 列表与搜索：`GET /api/v1/public/videos?q=&type=&limit=&offset=`，匿名读取公开稿件，返回 `items/limit/offset/next_offset`，校验类型和分页范围，缓存 10 秒。
- [x] 公开 API v1 稿件详情：`GET /api/v1/public/videos/:id`，返回覆盖字段、源快照、本站/合计统计、流元数据和文章正文，未公开或不存在返回 404。
- [x] 公开 API v1 评论列表：`GET /api/v1/public/videos/:id/comments?page=&page_size=&sort=new|hot`，支持分页和排序校验，返回评论与总数。
- [x] 公开 API v1 排行：`GET /api/v1/public/rank?limit=`，返回双榜和实际半衰期；所有公开 v1 接口都走按 IP 的公开限流和公开缓存头。
- [x] 公开 API v1 端到端测试：e2e 覆盖列表搜索、详情统计、评论、排行、非法参数 400、未公开 404 和无登录访问，并在测试后恢复 `ip_rate_limit` 原值；文档同步公开接口契约。
- [x] 多账号本地切换。
- [x] 用户名 7 天冷却。
- [x] 画像 CRUD、默认画像、上限 20、软删除。
- [x] 审计日志：注册、登录、改名、改密、密钥、画像、设置、发布、互动、评论、空间。

### 内容

- [x] 源链接校验、SSRF 防护、并发闸门、超时、不重试。
- [x] yt-dlp 解析、统计 nil 映射、格式分类、直链/DASH。
- [x] B 站公开 API 兜底、DASH SegmentBase、curl 兜底。
- [x] MPD 生成、codec、音频 Content-Type。
- [x] 发布、定时发布、公开详情、公开列表、搜索。
- [x] 两步发布：先解析预览，再填覆盖字段发布。
- [x] 视频发布覆盖字段校验：后端统一 trim 并校验标题（200 字内）、封面 URL（仅 http/https，2048 内）、简介（5000 字内）和作者名（100 字内），空字符串回退到源信息；发布入口在解析源之前先校验，解析 token 发布入口也在开事务前校验，避免超长或危险封面进入快照和 Open Graph。前端对应输入框补 `maxLength` 和简介字数计数。新增 `TestPublishOverridesValidation` 覆盖 trim、空值回退、超长和非法封面。
- [x] 视频稿件信息编辑：新增 `GET/PATCH /api/videos/:id/manage`（需登录、画像、已验证邮箱），仅上传者本人可读取和修改视频稿件的标题、封面、作者名和简介；清空封面/简介/作者会回落到已保存的源平台字段，标题必填，复用 200/5000/100/2048 字数和 HTTP(S) 封面校验，写 `video.update` 审计。播放页作者自己的视频信息行新增“编辑”入口进入 `/publish/video/:id`，页面展示源平台信息卡和“恢复源平台信息”、封面实时预览、简介字数、撤销改动、`Ctrl/⌘ + Enter` 保存、未保存关闭提醒和保存成功状态。Go `TestVideoMetaFlow` 覆盖读取、覆盖保存、空值回落、非法输入、非上传者拒绝和审计；`EditVideo.test.tsx` 新增 4 项测试，前端测试 26 文件 59 项。
- [x] 受控流代理、Range、403 计数。
- [x] 点赞、收藏、投币、转发、观看者状态。
- [x] 评论发表、删除、公开列表、可选认证。
- [x] 用户空间默认版、头像/简介/三层背景。
- [x] Video.js 10：直链与 DASH 播放器。
- [x] 白色极简 UI、响应式导航、视频卡片流。
- [x] WebKit 无头截图验证首页、播放页、空间页 1440 宽。

### 测试

- [x] argon2id、JWT、用户名/密码校验。
- [x] RLS 画像隔离。
- [x] 发布流程、互动流程、空间流程。
- [x] 格式分类、MPD 转义、危险 URL、代理头部过滤。
- [x] CI 数据库测试与前端构建。
- [x] HTTP 路由端到端测试：健康、站点、匿名 401、登录、非管理员 403、公开流、搜索建议、CSP 头。

## 已知阻塞

- 本机 Postgres 无法启动，预览用 PGlite；生产验证靠 CI。
- 本机默认只有 WebKitGTK；已在 `/tmp` 临时安装 Chrome for Testing 完成 1440/1024/390 与 H.264 播放/全屏实测，未写入仓库。真实触屏手机仍缺。
- B 站匿名 API 只给 480p/360p。
- YouTube 部分源需要 PO Token 或登录 Cookie 才能稳定播放。

## 验收口径

每个功能至少要有：

1. 接口或页面能走到。
2. 失败路径有明确提示。
3. 写操作有审计。
4. 有数据库 RLS 或权限检查。
5. CI 能重复跑。
6. 文档同步。
