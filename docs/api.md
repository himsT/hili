# 接口

> 所有带请求体的 `POST`/`PATCH` 接口都必须带 `Content-Type: application/json`（可带 charset），否则返回 `415 unsupported_media_type`；这是无 Cookie 会话下的 CSRF 纵深防御。

所有接口返回 JSON。错误统一：

```json
{ "error": { "code": "invalid", "message": "账号名已被占用" } }
```

`message` 是给人看的，`code` 是给程序判断的。不要依赖 `message` 的措辞。

## 认证方式

### 浏览器

```http
Authorization: Bearer <JWT>
X-Profile-Id: <画像 UUID，可省略>
```

省略 `X-Profile-Id` 时使用默认画像。这个头只决定 RLS 作用域和推荐身份，不改变账号身份。

### 程序调用

```http
X-Uid: 1
X-Api-Key: hk1_...
X-Api-Key2: hk1_...
```

两把密钥必须同时正确。所有失败都返回：

```json
{ "error": { "code": "unauthorized", "message": "Unauthorized" } }
```

不区分是 UID 不存在、账号被禁用、密钥未生成、第一把错还是第二把错。账号级 API 不走 IP 限流，但按账号 UID 限制 120 次/分钟；密钥失败请求按 IP 限制 20 次/分钟。

## 限流

| 范围 | 限制 |
| --- | --- |
| `/api/auth/register`、`/api/auth/login` | 10 次/分钟/IP |
| `/api/auth/verify-email`、忘记/重置密码 | 5 次/分钟/IP |
| `/api/v1/public/*` | 3 次/分钟/IP，可在后台调整 |
| `/api/v1/*`（双密钥） | 120 次/分钟/账号；失败请求另按 IP 20 次/分钟 |
| 源评论 / 源弹幕 | 60 次/分钟/IP |
| 带账号的解析 / 备用源解析 | 10 次/分钟/账号 |
| 带账号的发布 / 预览 / 评论 / 弹幕 / 私信 / 举报 / 互动 | 见 `docs/security.md` 的账号级限流表 |
| 带账号的其余读取 | 不走 IP 限流 |

超限返回 `429`，带 `Retry-After: 60`。分页参数越界会回退默认值或截断，`page` 最大 1000，避免超大整数造成溢出或长偏移扫描。

## 站点与建站

### `GET /api/site`

不需要登录。

```json
{
  "site_name": "站点名",
  "registration_open": true,
  "personalized_feed_enabled": true,
  "email_verification_enabled": false,
  "parsing_enabled": true,
  "setup_required": false
}
```

### `GET /api/setup/status`

```json
{ "required": false, "site_name": "站点名" }
```

`required` 为 true 时，除 `/setup` 外的页面都会跳到建站引导。

### `POST /api/setup`

只在没有账号且 `setup_completed=false` 时可用。

```json
{
  "site_name": "站点名",
  "admin_username": "admin",
  "admin_password": "至少八个字符",
  "admin_email": ""
}
```

成功返回 `201`，body 与登录响应相同。建站完成后再调用返回 `409 conflict`。

约束：站名 1 到 40 字；账号名 2 到 24 字符；密码至少 8 字符。

## 注册与登录

### `POST /api/auth/register`

```json
{ "username": "user", "password": "至少八个字符", "email": "" }
```

成功返回 `201`：

```json
{
  "token": "<JWT>",
  "account": {
    "uid": 2,
    "username": "user",
    "email": null,
    "is_admin": false,
    "global_settings": {},
    "location_city": null,
    "created_at": "2026-12-12T01:00:00Z"
  },
  "profiles": [
    { "id": "uuid", "name": "默认", "is_default": true, "settings": {}, "created_at": "..." }
  ],
  "default_profile_id": "uuid"
}
```

注册关闭时返回 `400 invalid`。用户名重复或邮箱重复也返回 `400`，`message` 分别说明。

### `POST /api/auth/login`

```json
{ "username": "user", "password": "..." }
```

成功返回与注册相同的结构，额外带 `session_id`。JWT 里带会话 ID，撤销设备后旧令牌立即失效。失败一律 `401 unauthorized`。

### `POST /api/auth/verify-email`

```json
{ "token": "邮件里的令牌" }
```

验证成功返回 `200 {"verified": true}`。令牌过期、已用或邮箱已改时返回 `400 invalid_token`。

### `POST /api/auth/forgot-password`

```json
{ "email": "you@example.com" }
```

总是返回 `200 {"sent": true}`，不暴露邮箱是否注册。邮箱已注册时发一封 30 分钟内有效的重置邮件。

### `POST /api/auth/reset-password`

```json
{ "token": "邮件里的令牌", "password": "新密码" }
```

成功返回 `200 {"reset": true}`，同时递增令牌版本，所有旧登录失效。令牌无效或过期返回 `400 invalid_token`，密码不合规返回 `400 invalid`。

### `GET /api/site`

包含 `email_verification_enabled`。开启后未验证账号调用发布、评论、互动、举报、分组和生成 API Key 等写接口会返回 `403 {"error":{"code":"email_unverified","message":"..."}}`。登录、读取、修改账号设置和修改邮箱不受限制。

## 当前账号

以下接口需要 Bearer 令牌，且经过画像事务。

### `GET /api/me`

```json
{
  "account": { "...": "同上" },
  "profiles": [ "..." ],
  "default_profile_id": "uuid"
}
```

### `GET /api/me/triggers`

需要 Bearer 令牌和画像。返回当前画像的触发规则。规则条件用 CEL 编写，写入时解析并检查类型，输出必须是 bool。

```json
{
  "items": [
    {
      "id": 1,
      "name": "长视频点赞",
      "condition": "action == \"like\" && duration > 300.0",
      "action": "log",
      "action_config": {},
      "enabled": true,
      "video_id": null,
      "last_fired": null,
      "created_at": "..."
    }
  ]
}
```

可用变量：`action`（like/favorite/coin/share/comment）、`active`、`comment`、`title`、`author`、`platform`、`duration`（毫秒/秒，来自稿件秒数）、`views`、`likes`、`favorites`、`comments`、`coins`、`shares`、`position`、`progress`。只有启用的规则参与评估，同一规则命中后 1 分钟内不重复触发。

### `POST /api/me/triggers`

```json
{ "name": "长视频点赞", "condition": "action == \"like\" && duration > 300.0", "action": "log", "enabled": true }
```

`action` 为 `log` 或 `notify`。条件编译失败返回 `400 invalid_condition`。成功返回 `201 { "rule": { ... } }`。

### `PATCH /api/me/triggers/:id`

字段同创建，返回 `200 { "rule": { ... } }`，不存在的规则返回 404。

### `DELETE /api/me/triggers/:id`

删除自己的规则，返回 204。

### `GET /api/messages`

需要 Bearer 令牌和画像。返回当前账号的私信对话摘要和未读总数。

```json
{
  "items": [
    {
      "uid": 2,
      "username": "fan",
      "avatar_url": null,
      "last_message": "你好",
      "unread": 1,
      "updated_at": "..."
    }
  ],
  "unread": 1
}
```

### `GET /api/messages/:uid`

打开与某个 UID 的对话，返回用户信息和最近 200 条消息，并把对方发来的未读消息标为已读。没有对话时返回空消息数组。

### `POST /api/messages/:uid`

```json
{ "content": "你好" }
```

发送 1 到 2000 字私信；不能发给自己，目标不存在返回 404。需要已验证邮箱。成功返回 `201 { "message": { "id": 1, "mine": true, "body": "你好", "created_at": "..." } }`。

### `GET /api/me/sessions`

需要 Bearer 令牌和画像。返回当前账号未撤销的登录会话，按最近活动倒序。

```json
{
  "items": [
    {
      "id": "uuid",
      "user_agent": "Mozilla/5.0 ...",
      "ip": "203.0.113.10",
      "created_at": "...",
      "last_seen_at": "...",
      "current": true
    }
  ]
}
```

### `DELETE /api/me/sessions/:id`

撤销一个会话。返回 `200 {"revoked": true, "current": false}`。撤销当前会话后，当前令牌下一次请求返回 401。

### `DELETE /api/me/sessions`

撤销除当前会话外的所有设备。返回 `200 {"revoked": 2}`。

### `PATCH /api/me/email`

需要 Bearer 令牌和画像，同时填写邮箱和当前密码：

```json
{ "email": "new@example.com", "password": "当前密码" }
```

修改后 `email_verified_at` 清空；站点开启邮箱验证时会自动发送新的验证邮件。当前密码不对返回 `400 wrong_password`。

### `POST /api/me/verify-email/resend`

需要 Bearer 令牌和画像。给当前绑定的邮箱重发验证邮件。未绑定返回 `400 email_missing`，已验证返回 `400 email_verified`。

### `PATCH /api/me/username`

```json
{ "username": "新名字" }
```

每个账号 7 天内只能改一次。成功返回 `{ "account": {...} }`。旧名字立即释放。

### `POST /api/me/password`

```json
{ "old_password": "...", "new_password": "..." }
```

成功返回 `{ "token": "<新 JWT>" }`。旧令牌因 `token_version` 递增而失效。客户端必须替换保存的令牌。

### `PATCH /api/me/location`

需要 Bearer 令牌和画像。设置展示用城市，最多 40 字，留空清除。空间页会显示。

```json
{ "city": "杭州" }
```

### `PATCH /api/me/settings`

浅合并，值为 `null` 时删除该键。

```json
{
  "player_quality": "720p",
  "danmaku_opacity": 0.6,
  "blacklist_keywords": ["剧透"],
  "blacklist_domains": ["bad.example"]
}
```

成功返回 `{ "account": {...} }`。整个对象上限 32KB，单次最多 64 个键。

### `PATCH /api/me/space`

更新空间资料与三层背景。需要 Bearer 令牌和画像。

```json
{
  "avatar_url": "https://...",
  "bio": "简介",
  "space_settings": {
    "upper_bg": "#f6f6f7",
    "lower_bg": "https://...",
    "overall_bg": "#ffffff",
    "custom_css": ".space { padding: 40px; }"
  }
}
```

- `upper_bg`、`lower_bg`、`overall_bg` 只接受颜色值或 http/https 图片地址，最多 500 字符。空字符串会删除该键。
- `custom_css` 最多 8KB，只允许 CSS。包含 `</style`、`@import` 或 `javascript:` 时返回 `400`。
- 空间设置整体上限 12KB。
- `custom_css` 非空时，空间默认显示自定义版；访问者可以切回默认界面。
- 自定义版在 `/u/:uid/frame` 提供的独立文档里渲染，iframe 不加 `allow-same-origin`。

## 画像

### `GET /api/profiles`

```json
{ "profiles": [ { "id": "uuid", "name": "默认", "is_default": true, "settings": {}, "created_at": "..." } ] }
```

### `POST /api/profiles`

```json
{ "name": "学习" }
```

成功 `201`，返回 `{ "profile": {...} }`。上限 20 个；同名（大小写不敏感）返回 `400`。

### `PATCH /api/profiles/:id`

```json
{ "name": "新名字" }
```

默认画像也可以改名，但不能删除。

### `DELETE /api/profiles/:id`

成功 `204`。软删除。删除默认画像返回 `400`。删除后该画像的互动不再属于任何活动画像。

## API 密钥

密钥槽位只有 1 和 2。

### `GET /api/me/keys`

```json
{
  "keys": [
    { "slot": 1, "present": true, "note": "手机脚本", "created_at": "..." },
    { "slot": 2, "present": false, "note": null, "created_at": null }
  ]
}
```

不会返回哈希，也没有任何接口能再次返回明文。

### `POST /api/me/keys/:slot`

生成或替换。成功 `201`：

```json
{ "slot": 1, "key": "hk1_..." }
```

这是明文唯一一次出现。旧密钥立即失效。

### `PATCH /api/me/keys/:slot`

```json
{ "note": "备注，最多 120 字" }
```

空字符串清空备注。成功 `204`。

### `DELETE /api/me/keys/:slot`

成功 `204`，立即失效。槽位原本为空返回 `404`。

## 日志

### `GET /api/logs?page=1&page_size=30&action=account.login`

按当前画像过滤。需要 Bearer 令牌。

```json
{
  "logs": [
    {
      "id": 12,
      "action": "account.login",
      "target_type": "account",
      "target_id": 1,
      "detail": {},
      "ip_address": "127.0.0.1",
      "created_at": "2026-12-12 01:02:03+00"
    }
  ],
  "total": 1,
  "page": 1
}
```

`page_size` 最大 100。`action` 为空表示全部。

## 后台

需要 `is_admin=true`。

### `GET /api/admin/stats`

```json
{
  "accounts": 2,
  "profiles": 3,
  "videos": 0,
  "comments": 0,
  "blocked_streams": 0,
  "blocked_events": 0
}
```

### `GET /api/admin/settings`

```json
{
  "settings": [
    { "key": "site_name", "value": "站点名", "updated_at": "..." }
  ],
  "effective_port": 8080
}
```

`effective_port` 是进程当前监听的端口，`settings.server_port` 是数据库里的待生效值。

### `PATCH /api/admin/settings`

```json
{
  "registration_open": false,
  "heat_half_life_days": 10
}
```

只接受白名单键：`site_name`、`registration_open`、`email_verification_enabled`、`audit_log_retention_days`、`personalized_feed_enabled`、`parsing_enabled`、`ytdlp_concurrency`、`ip_rate_limit`、`heat_weights`、`heat_half_life_days`、`default_profile_template`、`server_port`。`parsing_enabled` 为 `false` 时，解析、视频发布和添加备用源返回 `403 parsing_disabled`，已发布内容播放不受影响。

类型不对返回 `400`。成功 `204`。写入会立刻让设置缓存失效。

## 稿件

### `POST /api/videos/parse`

需要 Bearer 令牌。只解析，不写库。成功后返回预览和一个一次性 `parse_id`，10 分钟内有效。前端用它填覆盖字段。

失败时返回 `{"error":{"code":"...","message":"..."}}`：

| code | HTTP | 含义 |
| --- | --- | --- |
| `invalid` | 400 | 链接为空或其他校验失败 |
| `unsafe_url` | 400 | 指向内网、本机或不允许的协议 |
| `playlist` | 400 | 是合集/播放列表，暂不支持 |
| `no_formats` | 422 | 源站没有可播放的直链 |
| `parse_timeout` | 504 | 源站响应超时 |
| `parsing_disabled` | 403 | 部署者关闭了源解析 |
| `parse_failed` | 502 | 其他解析失败 |


```json
{ "url": "https://www.bilibili.com/video/BV..." }
```

```json
{
  "parse_id": "opaque-token",
  "expires_at": "2026-12-13T08:40:00Z",
  "platform": "bilibili",
  "video_id": "BV...",
  "source_url": "https://www.bilibili.com/video/BV...",
  "title": "源标题",
  "description": "源简介",
  "cover_url": "https://...",
  "author_name": "作者",
  "author_avatar": "https://...",
  "author_bio": "作者简介",
  "duration_seconds": 99,
  "stats": { "view": 1000, "like": 100, "comment": 10, "share": 2, "favorite": 5, "coin": null },
  "streams": [
    { "quality": "480p", "mode": "dash", "height": 480, "width": 852, "has_audio": true }
  ]
}
```

`streams` 只返回摘要，不返回源站直链与请求头。

### `POST /api/videos`

需要 Bearer 令牌。先解析源链接，再在一个事务里写入稿件、源快照和流地址。解析在事务外进行，慢源不会占着数据库连接。

```json
{
  "parse_id": "opaque-token",
  "title": "可选覆盖标题",
  "cover_url": "可选覆盖封面",
  "description": "可选覆盖简介",
  "author_name": "可选覆盖作者名",
  "tags": ["教程", "golang"],
  "publish_at": "2026-12-20T12:00:00Z"
}
```

推荐先调 `/api/videos/parse`，把返回的 `parse_id` 带进来。这样发布不会再次请求源站，用户在预览里改的字段直接生效。也兼容直接传 `url`，但不推荐。

`title`、`cover_url`、`description`、`author_name` 为空或省略时使用源平台的值。`tags` 可选，最多 10 个，每个 1 到 24 字，会转小写、去重并去掉开头的 `#`。`parse_id` 只能使用一次，过期或被使用后返回 400，需要重新解析。`publish_at` 为空表示立即发布；未来的时间表示定时发布，到期前公开详情返回 404。

成功 `201`：

```json
{
  "video": {
    "id": 1,
    "uploader_uid": 1,
    "content_type": "video",
    "title": "标题",
    "cover_url": "https://...",
    "source_platform": "bilibili",
    "source_video_id": "BV...",
    "source_url": "https://www.bilibili.com/video/BV...",
    "duration_seconds": 123.5,
    "publish_at": null,
    "created_at": "..."
  }
}
```

同一 `(source_platform, source_video_id)` 重复提交返回 `409 already_published`，同时给出已存在的 `video_id`。

链接被拒绝返回 `400 invalid`：只允许 http/https，回环、私有、链路本地和带凭据的地址都会被拦下。解析失败返回 `400`，不会写入半条稿件。

### `POST /api/posts`

需要 Bearer 令牌和 `X-Profile-Id`。发布原创文字稿或图文稿，不需要源链接。正文存 Markdown，读取详情时由服务端渲染并过滤。

```json
{
  "content_type": "text",
  "title": "标题",
  "body_md": "## 小标题\n\n正文 **加粗**。",
  "cover_url": "",
  "description": "可选简介，最多 300 字",
  "tags": ["随笔"],
  "publish_at": "2026-12-20T12:00:00Z"
}
```

- `content_type` 只能是 `text` 或 `image_text`；图文稿必须带 `cover_url`。
- 标题最多 120 字，正文最多 100KB。
- `cover_url` 必须是 http/https 外链。
- 正文里的原始 HTML 不会输出。脚本、内联事件和 `javascript:` 链接会被过滤，外链自动加 `rel="nofollow noopener"`。
- `publish_at` 为空表示立即发布，未来时间表示定时发布。
- `tags` 可选，规则和视频发布一致。

成功返回 `201 { "video": { ... } }`，结构与视频发布一致，`content_type` 为 `text` 或 `image_text`。

### `GET /api/posts/:id`（编辑草稿）

需要 Bearer 令牌和 `X-Profile-Id`。只有稿件上传者能读，返回 Markdown 原文，用于编辑。

```json
{
  "post": {
    "id": 12,
    "content_type": "text",
    "title": "标题",
    "body_md": "正文 Markdown",
    "cover_url": "",
    "description": "简介",
    "tags": ["随笔"],
    "publish_at": null
  }
}
```

### `PATCH /api/posts/:id`

需要 Bearer 令牌和 `X-Profile-Id`。字段和发布一致，但 `content_type` 不可改；只允许上传者编辑 `text` 和 `image_text` 稿件，源视频不能走这个接口。保存后详情按新的 Markdown 重新渲染。

成功返回 `200 { "video": { ... } }`。不是自己的稿件或稿件已删除时返回 404。

### `GET /api/users/:uid`

公开空间。带有效令牌和画像时返回 `is_following`。

```json
{
  "user": {
    "uid": 1,
    "username": "preview",
    "avatar_url": "https://...",
    "bio": "简介",
    "space_settings": { "upper_bg": "#f6f6f7" },
    "location_city": null,
    "created_at": "..."
  },
  "videos": [],
  "video_count": 4,
  "followers": 1,
  "following": 0,
  "is_following": true
}
```

### `GET /u/:uid/frame`（模板）

`site_settings.default_profile_template` 是对象，支持 `"custom_css"` 字符串。用户没有自己的 `custom_css` 时，frame 使用这份全站模板；用户自己的 CSS 优先。模板 CSS 和用户 CSS 走同一套过滤和 iframe 沙盒。

### `GET /u/:uid/frame`

公开 HTML，不是 JSON。返回空间的自定义版文档，供 `/u/:uid` 的 iframe 加载。

- 响应 CSP：`default-src 'none'`，只放行图片、字体、媒体和行内样式，不允许脚本和表单。
- `custom_css` 写进文档的 `<style>`，用户资料和稿件标题由 `html/template` 转义。
- 响应头带 `X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`，缓存 30 秒。

### `GET /api/users/:uid/videos?sort=latest&page=1&page_size=24`

公开。返回该用户某一页公开投稿，`sort` 为 `latest` 或 `views`。空间页用它做“最多播放”排序和加载更多。

### `GET /api/users/:uid/following?page=1&page_size=30`

公开。返回该用户关注的人；带令牌时返回 `is_following`。

### `GET /api/users/:uid/followers?page=1&page_size=30`

公开。返回关注该用户的人。

### `POST /api/users/:uid/follow`

需要 Bearer 令牌。切换关注状态，不能关注自己。

```json
{ "following": true, "followers": 1, "following_count": 0 }
```

### `GET /api/videos?limit=24&offset=0&q=关键词&type=video&tag=标签`

公开列表。`q` 为空时是首页流；有值时匹配标题、作者名、简介，标题完全匹配、前缀匹配、包含匹配依次靠前，然后按时间倒序。`type` 可限定 `video`、`text`、`image_text`。`tag` 可选，只返回带该标签的稿件，非法标签返回 `400 invalid_tag`。`offset` 用于翻页，单次最多 48 条。返回 `{ "items": [...] }`。

带有效令牌且开启个性化时，首页按当前画像的推荐分排序：

- 正向亲和度来自最近 180 天的互动：收藏 8、点赞 6、投币 5、转发 4、评论 4、观看 1，按 14 天半衰期衰减，分别汇总作者、源平台和内容类型（作者最高 30，源平台最高 20 并乘 0.35，内容类型最高 20 并乘 0.25）。
- 已关注作者 +10；站内互动热度按对数最多 +6；当前画像已观看过同一稿件 -6。
- 叠加“不感兴趣”的负权重：同稿件 -50、同作者 -10、同源平台 -2、同内容类型 -1。
- 搜索请求仍先按相关度排序，不套个性化；匿名用户按发布时间倒序，空间页始终按投稿时间排序。账号关闭个性化后按站内互动热度排序。

带有效令牌时按账号的 `blacklist_users`、`blacklist_keywords` 和 `blacklist_domains` 过滤：屏蔽账号的稿件不出现，标题或简介命中关键词的稿件不出现，源站域名命中的稿件也不出现。匿名请求不过滤。空间页不套这层过滤，作者自己的投稿始终可见。

### `GET /api/videos/:id/related?limit=4`

公开。返回当前公开稿件的相关推荐，`limit` 为 1 到 12，默认 4，不包含当前稿件。匿名时按同作者、同源平台、同内容类型和站内互动热度排序；带有效令牌和画像时再叠加当前画像的正向亲和度、关注、已看降权和“不感兴趣”负权重，并同样套黑名单。缺失或未公开稿件返回 `404`。匿名响应 `Cache-Control: public, max-age=10` 并带 `Vary: Authorization, X-Profile-Id`，登录态 `private, no-store`。

### `GET /api/tags?limit=20`

公开。返回公开稿件的热门标签，`limit` 为 1 到 50，默认 20，响应缓存 30 秒：

```json
{ "items": [ { "tag": "golang", "count": 3 } ] }
```

### `GET /api/search/suggest?q=关键词`

公开。按标题前缀优先、包含其次返回最多 6 条建议，只返回 `id` 和 `title`。

```json
{ "items": [ { "id": 4, "title": "标题" } ] }
```

### `GET /api/rank?limit=50`

公开接口。返回两个榜单，单次最多 100 条，结果缓存 60 秒。

```json
{
  "local": [
    {
      "id": 4,
      "content_type": "video",
      "title": "标题",
      "cover_url": "https://...",
      "author_name": "作者",
      "source_platform": "bilibili",
      "duration_seconds": 99,
      "created_at": "...",
      "stats": { "likes": 3, "comments": 1, "favorites": 2, "coins": 0, "shares": 0, "views": 15 },
      "local_heat": 24.5,
      "total_heat": 320.5
    }
  ],
  "total": [],
  "half_life_days": 7
}
```

- `local` 只算本站互动：`like*3 + comment*5 + favorite*4 + coin*3 + share*2 + view*0.1`。
- `total` 在同样的互动数上再加源平台统计。
- 两边都按 `0.5 ^ (age_days / half_life_days)` 衰减，默认半衰期 7 天。
- 权重和半衰期读 `site_settings.heat_weights` 与 `heat_half_life_days`，后台可改；响应的 `half_life_days` 返回当前缓存榜单使用的半衰期，排行页标题区按它显示。

### `GET /api/videos/:id`

公开接口。只返回 `visibility='public'` 且已到发布时间的稿件。

```json
{
  "video": { "...": "同上" },
  "source": {
    "author_avatar": "https://...",
    "author_bio": "源作者简介",
    "music_url": "https://...",
    "stats": {
      "view": 1000,
      "like": 200,
      "comment": null,
      "share": 4,
      "favorite": 50,
      "coin": null
    },
    "fetched_at": "...",
    "status": "ok"
  },
  "local": {
    "likes": 3,
    "comments": 1,
    "favorites": 2,
    "coins": 0,
    "shares": 0,
    "views": 15
  },
  "combined": {
    "likes": 203,
    "comments": 1,
    "favorites": 52,
    "coins": 0,
    "shares": 4,
    "views": 1015
  },
  "streams": [
    { "quality": "1080p", "mode": "dash", "available": true, "has_audio": true, "height": 1080 }
  ],
  "body_html": "<h2>小标题</h2><p>正文 <strong>加粗</strong>。</p>"
}
```

`source.stats` 的缺失键是显式 `null`，不是 0。`combined` 只负责相加，源平台数字不会回写。

文字稿和图文稿的 `streams` 为空数组，`body_html` 是已经过滤过的 HTML 片段。视频稿没有 `body_html`。

### `GET /api/manifest/:id.mpd`

公开接口。返回服务端生成的 DASH 清单，`BaseURL` 指向本站代理。视频不存在、未发布或没有可用流时返回 404。

### `GET /api/stream/:id/:quality/:kind`

公开接口。`kind` 只能是 `video` 或 `audio`。按数据库里登记的地址转发，支持 Range。只转发固定的请求头，Cookie 和 Authorization 不会进入源站请求。

- 源站返回 403 或 410：计一次受阻，返回 `503 source_blocked`。5 分钟内累计 2 次且距离上次刷新超过 20 分钟时，后台异步重解析源链接并更新直链；失败保留旧流。
- `manifest_mode='hls'` 时，m3u8 清单里的变体、分片、密钥和 init map 地址会改写成带 HMAC 签名的同源代理地址；子分片也先验签再请求。
- 目标地址解析到内网：返回 `502`。
- 流内容不落盘，直接转发。

### `GET /api/videos/:id/source-comments?page=1`

公开接口。B 站稿件读取源站公开评论第一页或分页，结果缓存 10 分钟；其他平台或缺少源快照时返回空数组。源站失败返回 `502 source_error`，不影响本站评论。

```json
{ "items": [ { "id": 1, "author": "用户", "avatar": "https://...", "content": "评论", "likes": 3, "created_at": "..." } ], "page": 1 }
```

### `GET /api/videos/:id/source-danmaku`

公开接口。返回 B 站源弹幕（`time_seconds`、`mode`、`color`、`content`），缓存 10 分钟；非 B 站稿件返回空数组。

### `POST /api/videos/:id/sources`

需要 Bearer 令牌、邮箱验证，且是稿件作者。给视频添加一个备用源链接：

```json
{ "url": "https://www.bilibili.com/video/BV..." }
```

解析后把流的清晰度标签加平台前缀（例如 `bilibili-720p`）合并进稿件，返回 `201 { "source": { ... } }`。重复源返回 `400`，非作者返回 `404`。

### `DELETE /api/videos/:id/sources/:sourceID`

作者删除备用源；对应的平台前缀流一起删除。返回 204。

### `POST /api/videos/:id/reactions`

需要 Bearer 令牌。`type` 为 `like`、`favorite`、`coin`、`share`。

- `like`、`favorite` 是开关，返回 `active`。
- `coin` 每次加一枚，最多两枚。
- `share` 只追加事件。

```json
{ "type": "like" }
```

```json
{ "active": true, "local": { "likes": 1, "comments": 0, "favorites": 0, "coins": 0, "shares": 0, "views": 0 } }
```

### `GET /api/videos/:id/viewer`

需要 Bearer 令牌。返回当前画像对这条稿件的状态。

```json
{ "liked": true, "favorited": false, "coins": 0 }
```

### `GET /api/videos/:id/danmaku`

公开。返回按时间升序的弹幕，最多 3000 条。

```json
{
  "items": [
    { "id": 1, "time_seconds": 1.5, "content": "第一条弹幕", "color": "#ffffff", "mode": "scroll", "created_at": "..." }
  ]
}
```

### `POST /api/videos/:id/danmaku`

需要 Bearer 令牌。正文 1 到 100 字，颜色 `#rrggbb`，模式 `scroll`、`top`、`bottom`。

```json
{ "time_seconds": 12.4, "content": "好", "color": "#ffffff", "mode": "scroll" }
```

成功 `201`，返回 `{ "danmaku": {...} }`。

### `POST /api/videos/:id/watch`

需要 Bearer 令牌。播放器每 10 秒左右上报一次，按当前画像保存。第一次记录会写入一条 `watch` 事件用于播放计数，之后只更新进度。

```json
{ "position_seconds": 30, "duration_seconds": 99 }
```

成功 `204`。

### `GET /api/me/groups?type=favorite`

需要 Bearer 令牌和画像。返回当前画像的收藏、关注或粉丝分组，`type` 为 `favorite`、`follow` 或 `fan`。粉丝分组只能整理当前关注该账号的粉丝。

```json
{ "items": [ { "id": 1, "group_type": "favorite", "name": "稍后看", "count": 3 } ] }
```

### `POST /api/me/groups`

```json
{ "group_type": "favorite", "name": "稍后看" }
```

名字 1 到 20 字，同类型同名返回 400，单类型最多 20 个。

### `PATCH /api/me/groups/:id`

```json
{ "name": "晚上看" }
```

### `DELETE /api/me/groups/:id`

删除分组，里面的内容回到未分组。成功 `204`。

### `POST /api/me/library/:id/group`

把已收藏的稿件移到某个分组，`group_id` 传 `null` 表示移出分组。

```json
{ "group_id": 1 }
```

### `POST /api/me/follows/:uid/group`

把已关注的用户移到关注分组，同样接受 `null`。

### `GET /api/me/fan-groups`

需要 Bearer 令牌和画像。返回当前画像下仍然有效的粉丝分组归属，`items` 为 `{ "uid": 2, "group_id": 9 }`。

### `POST /api/me/fans/:uid/group`

把当前粉丝移到粉丝分组，`group_id` 传 `null` 表示移出分组。对方未关注当前账号时返回 `400`。

### `POST /api/posts/preview`

需要 Bearer 令牌、画像和已验证邮箱。把文字/图文正文 Markdown 渲染为经过 sanitize 的 HTML 片段，不落库，用于编辑页预览。请求体正文最多 100KB：

```json
{ "body_md": "# 标题\n\n**加粗**" }
```

返回：

```json
{ "html": "<h1>标题</h1><p><strong>加粗</strong></p>", "image_count": 0 }
```

### `GET /api/videos/:id/manage`

需要 Bearer 令牌、画像和已验证邮箱。仅稿件上传者可以读取自己视频稿件的可编辑信息和源平台快照字段，用于编辑页回显：

```json
{
  "video": {
    "id": 8,
    "title": "本站标题",
    "cover_url": "https://...",
    "description": "简介",
    "author_name": "作者",
    "tags": ["golang"],
    "source_platform": "bilibili",
    "source_title": "源标题",
    "source_cover_url": "https://...",
    "source_description": "源简介",
    "source_author_name": "源作者"
  }
}
```

非上传者、文字/图文稿或不存在返回 `404`。

### `PATCH /api/videos/:id/manage`

需要 Bearer 令牌、画像和已验证邮箱。修改自己视频稿件的本站展示信息，请求体：

```json
{
  "title": "新标题",
  "cover_url": "https://...",
  "description": "新简介",
  "author_name": "新作者",
  "tags": ["golang"]
}
```

标题必填且最多 200 字；封面可为空或 HTTP(S) 链接（2048 以内）；简介最多 5000 字；作者名最多 100 字；`tags` 规则和发布一致。封面、简介或作者名传空字符串会回落到源平台字段。写 `video.update` 审计，返回更新后的同一结构。

### `GET /api/me/library?kind=favorite&group=all&q=&page=1&page_size=24`

需要 Bearer 令牌和画像。返回当前画像收藏或点赞的公开稿件，按互动时间倒序。`kind` 为 `favorite` 或 `like`；`group` 为 `all`、`none` 或分组 ID；可选 `q` 按标题、作者或简介做字面包含搜索（`%`、`_` 按普通字符处理），可与分组筛选和分页组合。

```json
{ "items": [ { "id": 4, "title": "标题", "saved_at": "..." } ], "total": 1, "page": 1 }
```

### `GET /api/me/history?page=1&page_size=24`

需要 Bearer 令牌和画像。返回所有有播放进度的稿件，包括看完的，按最近观看时间倒序。

### `DELETE /api/me/history/:id`

从当前画像的观看历史移除一条稿件记录，成功 `204`；没有该记录返回 `404`。只删除观看进度，不删除已累计的播放事件。

### `DELETE /api/me/history`

清空当前画像的全部观看历史，返回 `{ "cleared": 1 }`。

### `GET /api/me/continue?limit=12`

需要 Bearer 令牌。返回当前画像最近观看、未看完的稿件。

```json
{
  "items": [
    {
      "id": 4,
      "title": "标题",
      "cover_url": "https://...",
      "author_name": "作者",
      "position_seconds": 31,
      "duration_seconds": 99,
      "progress": 0.31,
      "updated_at": "..."
    }
  ]
}
```

### `GET /api/videos/:id/stats?days=30`

需要 Bearer 令牌，只有稿件作者能读。返回全量总计和按天序列，`days` 取 1 到 90。

```json
{
  "video": { "id": 4, "content_type": "video", "title": "标题", "cover_url": "https://..." },
  "totals": { "likes": 3, "comments": 1, "favorites": 2, "coins": 0, "shares": 0, "views": 15 },
  "days": [
    { "date": "2026-12-01", "views": 2, "likes": 1, "comments": 0, "favorites": 0, "coins": 0, "shares": 0 }
  ]
}
```

序列通过 definer 函数统计，不返回任何画像或账号信息。别人读时返回 404。

### `GET /api/me/not-interested`

需要 Bearer 令牌和画像。返回当前画像的“不感兴趣”条数。

```json
{ "count": 2 }
```

### `DELETE /api/me/not-interested`

清除当前画像的全部“不感兴趣”记录，返回 `{ "cleared": 2 }`。其他画像不受影响。

### `POST /api/videos/:id/not-interested`

需要 Bearer 令牌和 `X-Profile-Id`。记录一次“不感兴趣”，同画像重复调用只保留一条。成功 `204`。

这条信号只属于当前画像：降权只影响这个画像的首页排序，其他画像、其他账号和访客都不受影响。

个性化推荐开启时，负向权重为同稿件 -50、同作者 -10、同源平台 -2、同内容类型 -1；正向亲和度由收藏、点赞、投币、转发、评论、观看和关注计算，首页按综合推荐分排序。稿件仍然可见，搜索也不受影响。清除“不感兴趣”只移除负向权重，不清除正向互动历史。关掉个性化推荐后不参与排序。

### `GET /api/videos/:id/comments?page=1&page_size=20&sort=new`

公开。`is_mine` 和 `liked` 只在带有效令牌和画像时可能为 true。只分页顶层评论，每页附带这些顶层评论的回复（一层）。`sort` 为 `new`（默认）或 `hot`（点赞多的在前，再按时间）。

带有效令牌时按账号的黑名单过滤：屏蔽账号的评论和命中关键词的评论不返回，`total` 也是过滤后的数量，翻页不会对不上。

```json
{
  "comments": [
    {
      "id": 1,
      "parent_id": null,
      "content": "第一条评论",
      "author_uid": 1,
      "author_name": "preview",
      "is_mine": true,
      "likes": 2,
      "liked": false,
      "parent_id": null,
      "created_at": "..."
    }
  ],
  "total": 3,
  "page": 1
}
```

`total` 是过滤后的全部评论数（含回复）。回复项的 `parent_id` 指向顶层评论。

### `GET /api/emojis`

公开。返回公开表情和当前画像的私有表情。带令牌和 `X-Profile-Id` 时 `is_mine` 才可能为 true。

```json
{
  "items": [
    { "id": 1, "name": "wave", "url": "https://...", "is_public": true, "is_mine": false }
  ]
}
```

### `POST /api/emojis`

需要 Bearer 令牌和画像。名字限字母、数字、下划线、中文，1 到 32 字；图片必须是 http/https 外链；单画像最多 100 个。

```json
{ "name": "wave", "url": "https://...", "is_public": true }
```

### `DELETE /api/emojis/:id`

只能删自己添加的表情。成功 `204`。

评论正文用 `:名字:` 引用表情，例如 `:wave:`。前端按表情表替换成图片，未知名字保持原文。

### `POST /api/videos/:id/comments`

需要 Bearer 令牌。正文 1 到 1000 字。带 `parent_id` 时是回复，只允许回复顶层评论，二层回复返回 `400`。

```json
{ "content": "说点什么", "parent_id": null }
```

成功 `201`，返回 `{ "comment": {...} }`。

### `POST /api/comments/:id/like`

需要 Bearer 令牌和画像。切换点赞，返回新状态与总数。

```json
{ "liked": true, "likes": 3 }
```

### `DELETE /api/comments/:id`

需要 Bearer 令牌。只能删当前画像自己的评论。成功 `204`。

### `POST /api/reports`

需要 Bearer 令牌和画像。举报稿件、评论或用户。

```json
{ "target_type": "video", "target_id": 4, "reason": "写清楚问题" }
```

`target_type` 为 `video`、`comment`、`danmaku` 或 `user`；理由 1 到 500 字。同一账号对同一目标只能有一条待处理举报，重复返回 400。

## 通知

### `GET /api/notifications?page=1&page_size=20&unread=1`

需要 Bearer 令牌和画像。返回当前账号的通知，按时间倒序。传 `unread=1`（或 `true`）时 `items` 和 `total` 只统计未读通知，`unread` 仍返回账号全部未读数。

```json
{
  "items": [
    {
      "id": 1,
      "kind": "reply",
      "read": false,
      "created_at": "...",
      "actor": { "uid": 2, "username": "fan", "avatar_url": null },
      "video": { "id": 4, "title": "标题", "cover_url": "https://..." }
    }
  ],
  "total": 1,
  "unread": 1,
  "page": 1
}
```

`kind`：`reply`、`comment`、`follow`、`like`、`trigger`、`publish`、`message`。自己对自己的操作不会产生通知。`publish` 是关注的人定时稿件到点发布；`trigger` 是自己设置的触发规则命中。

### `GET /api/notifications/unread`

返回 `{ "count": 3 }`。

### `POST /api/notifications/:id/read`

标记一条已读，成功 `204`。

### `POST /api/notifications/read-all`

全部标记已读，成功 `204`。

## 后台管理

以下接口需要 `is_admin=true`。

### `GET /api/admin/users?page=1&page_size=30&q=`

返回账号、邮箱、稿件数、画像数、封禁状态。

### `POST /api/admin/users/:uid/ban` / `unban`

封禁会同时递增 `token_version`，已登录的令牌立即失效。不能封禁自己。

### `POST /api/admin/users/bulk`

```json
{ "uids": [9, 10], "action": "ban" }
```

`action` 为 `ban` 或 `unban`，单次最多 100 个账号，重复 UID 自动去重。封禁会递增令牌版本；不能包含当前管理员自己的 UID；不存在的账号返回 404。账号状态更新和 `admin.user_bulk_disable` / `admin.user_bulk_enable` 审计日志在同一事务提交，返回 `{ "affected": 2 }`。

### `GET /api/admin/videos?page=1&page_size=30&q=`

返回稿件 ID、标题、作者、可见性、播放量。只列未软删除的稿件。

### `PATCH /api/admin/videos/:id`

```json
{ "visibility": "private" }
```

### `POST /api/admin/videos/bulk`

```json
{ "ids": [1, 2, 3], "action": "hide" }
```

`action` 为 `hide`、`restore`、`delete`，单次最多 100 条，单事务。

### `POST /api/admin/audit/cleanup`

仅 admin。按 `site_settings.audit_log_retention_days` 删除过期审计日志，返回 `{ "deleted": 12 }`。设置为 null 或 0 时保留全部。服务进程每 6 小时也会跑一次。

### `GET /api/admin/audit/export?action=`

仅 admin。导出审计日志 CSV，最多 10000 条，支持按 `action` 过滤。以 `=`、`+`、`-`、`@` 开头的单元格会加前导单引号，避免表格公式注入。

### `GET /api/admin/reports?status=open`

仅 admin。列出举报，按时间倒序。`status` 可为 `open`、`resolved`、`dismissed`。

每条举报带目标上下文：`target_label` 是稿件标题、评论前 80 字、弹幕前 80 字或用户名；评论和弹幕举报另有 `target_video_id`，用于跳到详情页定位。稿件已删除时标题可能为空，目标 ID 仍然保留。

```json
{
  "items": [
    {
      "id": 1,
      "reporter_uid": 2,
      "reporter_name": "fan",
      "target_type": "comment",
      "target_id": 34,
      "target_label": "评论正文",
      "target_video_id": 4,
      "reason": "不合适",
      "status": "open",
      "created_at": "..."
    }
  ],
  "total": 1
}
```

### `PATCH /api/admin/reports/:id`

```json
{ "status": "resolved" }
```

`status` 为 `resolved` 或 `dismissed`，只能处理待处理的举报。

### `GET /api/admin/parse-failures`

仅 admin。按域名和错误码汇总解析失败次数与最近一次时间，只保留主机名，不保存完整 URL 或请求头。

```json
{ "items": [ { "host": "bad.example", "error_code": "timeout", "count": 3, "last_seen": "..." } ] }
```

### `GET /api/admin/blocked`

返回有受阻记录的稿件，按受阻次数倒序。只统计代理请求源站返回 403/410 的次数。

```json
{
  "items": [
    { "video_id": 4, "title": "标题", "uploader_uid": 1, "source_platform": "bilibili", "blocked": 5, "streams": 2, "last_refreshed": "..." }
  ],
  "total": 5
}
```

### `GET /api/admin/comments?page=1&page_size=30&q=`

### `DELETE /api/admin/comments/:id`

软删除评论。

## 账号级 API

### `GET /api/v1/me`

与 `GET /api/me` 相同的结构，用 UID + 双密钥认证。需要 `X-Profile-Id` 时照常传。

### `PATCH /api/v1/settings`

与 `PATCH /api/me/settings` 相同。

## 公开 API

`/api/v1/public/*` 不需要账号、不读取登录态，按 IP 限流（默认 3 次/分钟，后台 `ip_rate_limit` 可调），响应带 `Cache-Control: public`。写入永远不在这一组。

### `GET /api/v1/public/site`

与 `GET /api/site` 相同。

### `GET /api/v1/public/videos?q=&type=&limit=24&offset=0`

公开稿件列表和搜索。`q` 匹配标题、作者名、简介；`type` 可为 `video`、`text`、`image_text`；`limit` 为 1 到 48，`offset` 为 0 到 10000。返回：

```json
{
  "items": [ "FeedVideo" ],
  "limit": 24,
  "offset": 0,
  "next_offset": 24
}
```

`next_offset` 在还有下一页时为数字，到底时为 `null`。参数非法返回 `400 invalid_limit`、`invalid_offset` 或 `invalid_type`。

### `GET /api/v1/public/videos/:id`

公开稿件详情，结构同 `GET /api/videos/:id`：稿件覆盖字段、源快照、`local` 本站统计、`combined` 合计统计、流清晰度元数据和文章正文。未公开、未到发布时间或已删除返回 `404`。缓存 10 秒。

### `GET /api/v1/public/videos/:id/comments?page=1&page_size=20&sort=new`

公开评论列表，`sort` 为 `new` 或 `hot`，`page_size` 为 1 到 100。返回：

```json
{
  "comments": [ "Comment" ],
  "total": 12,
  "page": 1,
  "page_size": 20
}
```

非法排序或分页参数返回 `400 invalid_sort`、`invalid_page_size`、`invalid_page`。缓存 10 秒。

### `GET /api/v1/public/rank?limit=50`

返回 `local` 本站互动榜、`total` 合计榜和当前 `half_life_days`，结构与 `GET /api/rank` 相同。`limit` 上限 100，缓存 30 秒。

## 站内公开读取接口

浏览器页面还使用以下不带版本的公开接口；外部程序建议优先调用上面的公开 v1：

- `GET /api/videos?q=&type=&tag=`：首页流和搜索，匿名可读，登录可带画像降权，`tag` 按标签筛选。
- `GET /api/rank`：local_heat 与 total_heat 双榜。
- `GET /api/search/suggest?q=`：搜索建议。
