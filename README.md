# hili

[![CI](https://github.com/himsT/hili/actions/workflows/ci.yml/badge.svg)](https://github.com/himsT/hili/actions/workflows/ci.yml)

不储存媒体文件的视频聚合平台。用户提交源平台链接，平台解析后在站内播放；点赞、评论、收藏、弹幕都记在本站，源平台保持只读。

仓库名 `hili` 是代号。站名不写死在代码里，首次启动时由建站引导写入 `site_settings.site_name`，界面从接口读取。

## 现在能做什么

### 内容

- 解析 B 站、YouTube、Vimeo 等 yt-dlp 支持的站点，视频流走本站代理，源站直链不出现在页面里。
- 视频、文字稿、图文稿三种稿件；文字和图文正文用 Markdown，服务端渲染并过滤，发布后可编辑并重新渲染。
- 两步发布：先解析出标题、封面、简介、作者、作者头像和音乐，改完再发布，源值留在快照里。
- 同一视频可挂多个平台源；备用源解析后和主源流合并，清晰度面板统一选择。
- 定时发布、公开详情、列表、搜索、搜索建议、MPD 清单、Range 代理。
- 首页“为你推荐”、继续观看、按当前稿件和画像生成的相关推荐、全站热度榜、视频/文字/图文筛选。
- 我的收藏、点赞、收藏分组。
- 作者稿件数据：总计和近 7/30 天播放趋势；历史日期读按天汇总表，今天实时算。

### 播放与互动

- Video.js 10，直链、DASH 和 HLS（hls.js，清单与分片同源代理）；清晰度偏好、自动播放跟随账号设置。
- 弹幕发送、拉取、Canvas 叠加、开关、透明度、密度、屏蔽词、弹幕列表和举报；B 站稿件可合并源弹幕。
- 播放失败时给出提示和重试按钮；5 分钟内 2 次 403/410 且距上次刷新 20 分钟时后台重解析源直链。
- 评论一层回复、评论点赞、最新/最热排序、评论表情；B 站稿件可查看源评论。
- 点赞、收藏、投币、转发、关注、黑名单、不感兴趣。
- 内置推荐服务按当前画像的收藏、点赞、投币、转发、评论、观看和关注计算正向亲和度（14 天半衰期），叠加不感兴趣负权重、互动热度和已看降权，不隐藏稿件；关闭个性化后退回热度排序。
- 触发规则：用 CEL 条件订阅点赞、评论等事件，命中后写审计日志或发站内通知。
- 站内通知：回复、评论、关注、点赞、触发规则、定时稿件发布和私信，顶栏未读角标。
- 私信：一对一对话、未读计数，空间页可直接发起。

### 账号与管理

- 注册、登录、多账号切换、画像、双 API 密钥、审计日志、邮箱验证、找回密码、登录设备管理与单设备撤销。
- 空间默认版与自定义 CSS；admin 可设全站默认模板，用户可覆盖。自定义版在 iframe 沙盒里渲染。
- 空间资料可设置城市，展示在用户名下方；配置 GeoIP 数据库后登录会记录 IP 属地；访问他人空间可以直接拉黑或举报。
- 关注/粉丝列表，收藏、关注和粉丝分组。
- 后台：用户封禁、稿件隐藏/批量、评论删除、举报处理、源站受阻统计、解析失败汇总、审计 CSV 导出和过期清理、全站配置（含源解析总开关）；Chrome 实测全站设置保存与恢复。

### 前端

- 白色极简主题，桌面侧栏、手机底部导航、平板过渡布局。
- 路由级懒加载、首屏 HTML 静态骨架与 `boot.js` 数据预取、按 Vite manifest 注入路由 modulepreload、错误边界、与真实卡片对齐的骨架屏、图片异步解码、卡片悬停预取播放器、最近搜索、分组筛选、设置项搜索与定位、快捷键帮助、组件测试、可选 WebDriver 视觉走查脚本、`robots.txt`、`sitemap.xml`、RSS `/feed.xml`、Web App Manifest 与详情页 Open Graph 预览。
- Chrome 实测 1440/1024/390 三档 18 张主路由截图无横向溢出，390 触控模拟通过；WebKitGTK 另验证过 H.264 播放、弹幕全屏和空间编辑弹窗。页面标题、跳转主内容链接、弹窗焦点循环和表单可访问名称已补齐。

## 技术栈

| 组件 | 版本 | 用途 |
| --- | --- | --- |
| Go | 1.27.5+ | API、解析调度、鉴权 |
| Gin | 1.12 | HTTP 路由与中间件 |
| pgx | 5.13 | PostgreSQL 驱动和连接池 |
| PostgreSQL | 16+（CI 用 18） | 业务库、RLS |
| golang-migrate | 4.20 | 数据库迁移 |
| React | 19.3 | 前端 |
| Vite | 7 | 构建 |
| Video.js React | 10.3 | 直链与 DASH 播放器 |
| yt-dlp | go-ytdlp 1.6 | 源站解析 |
| argon2id | x/crypto | 密码与密钥哈希 |

## 快速开始

```bash
cp config.example.toml config.toml
# 修改数据库、JWT secret 等配置

go run ./cmd/hili migrate
go run ./cmd/hili
```

首次打开站点会进入 `/setup`，设置站名并创建 UID 为 1 的管理员。

前端开发：

```bash
cd web
npm ci
npm run dev
```

生产构建：

```bash
cd web
npm ci
npm run build
# 把 web/dist 交给后端，或设置 HILI_STATIC_DIR 指向它
```

环境变量可以覆盖配置：`HILI_DATABASE_URL`、`HILI_DATABASE_ADMIN_URL`、`HILI_JWT_SECRET`、`HILI_PORT`、`HILI_STATIC_DIR`、`HILI_DATABASE_MAX_CONNS`、`HILI_YTDLP_PATH`、`HILI_BILIBILI_COOKIE`、`HILI_CORS_ORIGINS`、`HILI_TRUSTED_PROXIES`、`HILI_GEOIP_DB`、`HILI_MAIL_MODE`、`HILI_SMTP_HOST`、`HILI_SMTP_PORT`、`HILI_SMTP_USERNAME`、`HILI_SMTP_PASSWORD`、`HILI_MAIL_FROM`。设置 `HILI_YTDLP_PATH` 指向预装二进制后不再自动下载。

## 文档

- [接口](docs/api.md)
- [使用说明](docs/usage.md)
- [开发进度与 TODO](docs/todo.md)
- [审计记录](docs/audit.md)
- [依赖许可证](docs/licenses.md)；站内 `/about` 也能直接查看开源项目清单和合规说明

## 还没做与已知限制

- 外部 Gorse 推荐服务尚未接入；当前使用数据库内的内置推荐服务，按画像隔离计算，不依赖额外进程或推荐库。
- 首页标签分类需要扩展数据模型，目前只按视频/文字/图文筛选。
- B 站匿名 API 只给 480p/360p；登录 Cookie 可配置，真实账号的高清晰度效果还没在线验收。
- YouTube 部分源需要 PO Token 或登录 Cookie；整段 SegmentList 文件大时受上游带宽影响起播很慢（已取消 20 秒分片超时，避免无限重试）。
- 只有白色主题；真实触屏手机横屏锁定和 B 站登录 Cookie 清晰度仍待真机/真实账号验收。

## 已知阻塞

- 本机 Postgres 起不来，预览用 PGlite；RLS 行为以 CI 的 PostgreSQL 18 为准。
- 真实触屏手机不可用，当前用 Chrome 390×844 `isMobile`/`hasTouch` 模拟。

## 许可

MIT，见 [LICENSE](LICENSE)。
