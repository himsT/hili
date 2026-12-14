# hili

[![CI](https://github.com/himsT/hili/actions/workflows/ci.yml/badge.svg)](https://github.com/himsT/hili/actions/workflows/ci.yml)

不储存媒体文件的视频聚合平台。用户提交源平台链接，平台解析后在站内播放；点赞、评论、收藏、弹幕都记在本站，源平台保持只读。

仓库名 `hili` 是代号。站名不写在代码里，首次启动时由建站引导写入 `site_settings.site_name`，所有界面从接口读取。

当前进度：基础设施、认证、画像、API 密钥、设置、日志、建站引导、后台配置已经可用。解析、发布、播放、弹幕、评论、通知、收藏、稿件数据、排行、空间、表情包和后台管理都已接通。还剩推荐算法、私信、触发任务、位置和邮箱验证。逐项状态见 [docs/todo.md](docs/todo.md)。

## 现在能跑什么

- 建站引导 `/setup`：设置站名，创建 UID 为 1 的管理员。
- 注册、登录、多账号切换。一个浏览器可以同时存多个账号的令牌。
- 画像的创建、改名、切换、软删除；默认画像不可删，单账号上限 20。
- 双 API 密钥：两个槽位，各自 argon2id 哈希，明文只显示一次，可备注、可删除、可重生成。
- 设置页：账号、空间、画像、API、表情、播放、隐私、日志，八组一页展示。
- 审计日志：注册、登录、改名、改密、密钥操作、画像操作、后台配置，分页可查。
- 后台全站设置：站名、注册开关、邮箱验证开关、日志保留、解析并发、限流、热度权重、半衰期、端口待生效值。
- 响应式前端：桌面侧栏、手机底部导航、平板过渡布局。
- 解析层：yt-dlp JSON 映射、视频/音频轨分类、direct 与 DASH 流选择、MPD 生成、危险 URL 拦截。
- 稿件：提交链接、源快照、流地址入库、公开详情、公开列表、标题/作者/简介搜索、MPD 清单、受控流代理。
- 文字稿与图文稿：`/publish/post` 写 Markdown，正文最多 100KB；服务端用 goldmark 渲染、bluemonday 按白名单过滤，原始 HTML 丢弃。
- 详情页按内容类型切换：视频出播放器，文字和图文出文章版式，评论与互动共用。
- 首页卡片区分视频、文字、图文；文字稿不出播放量，改为显示稿件类型。
- 互动：点赞、收藏、投币、转发、观看者状态、本平台评论、相关推荐。
- 评论：一层回复、点赞、最新/最热排序，顶层删除会连带隐藏回复。
- 表情包：公开与私有表情，设置页添加删除，评论里用 `:名字:` 调用。
- 通知：回复、评论、关注、点赞，顶栏未读角标，`/notifications` 列表。
- 我的收藏与点赞：`/library` 两个页签，按互动时间倒序。
- 收藏分组：设置页创建、改名、删除；收藏页按分组筛选，卡片上直接移动。
- 稿件数据：作者可看总计与近 7/30 天播放趋势。
- 黑名单：按账号名和关键词过滤首页、搜索与评论，设置页可编辑，匿名请求不过滤。
- 不感兴趣：播放页和首页卡片都有入口，只对点击者当前画像降权；不删除、不隐藏稿件，其他画像和访客不受影响。设置里可清除。
- 全站排行 `/rank`：本站热度与源加本站合计双榜，权重和半衰期由后台配置，结果缓存 60 秒。
- 弹幕：发送、拉取、Canvas 叠加、显示开关、透明度跟随账号设置。
- 播放进度：按画像保存，首页继续观看，详情页从上次位置接着播。
- 用户空间：头像、简介、三层背景、投稿列表、关注/粉丝数，登录后可编辑和关注；空间内可切关注列表与粉丝列表，投稿可排序和加载更多。
- 空间自定义 CSS：最多 8KB，在独立 iframe 里渲染，不加 `allow-same-origin`；访问者可在自定义与默认界面之间切换。
- 后台管理：用户封禁/解封、稿件隐藏/恢复/批量、评论删除、源站受阻统计。
- 白色极简前端：左侧导航、搜索、视频卡片流、播放页、发布页、设置页。
- 两步发布：先解析预览，把源站标题、封面、简介、作者填进覆盖字段，改完再发布。
- 发布页 `/publish` 与 `/publish/post`，详情页 `/v/:id`。播放器用 Video.js 10，直链走原生引擎，DASH 走 dash.js 适配器。
- MPD 带视频/音频 codec 与 SegmentBase 范围，dash.js 才能正确建 SourceBuffer。
- B 站走公开 API 兜底：视频页对机房 IP 常返回 412，API 仍然可用。
- GitHub Actions：Go 检查、Postgres 迁移与 RLS 测试、前端生产构建、数据库流程测试。

## 现在还不能跑什么

- 个性化推荐算法；现在只有时间流、黑名单和降权。
- 私信。
- 触发任务 CEL、定时调度器、位置数据源。
- 邮箱验证发信、找回密码。

## 技术栈

| 组件 | 版本 | 用途 |
| --- | --- | --- |
| Go | 1.27 | API、解析调度、鉴权 |
| Gin | 1.12 | HTTP 路由与中间件 |
| PostgreSQL | 18（要求 16+） | 业务库，行级安全 |
| pgx | 5.13 | 连接池与事务 |
| golang-migrate | 4.20 | 迁移，SQL 内嵌进二进制 |
| argon2id | x/crypto | 密码与 API 密钥哈希，m=64MiB t=3 p=2 |
| JWT | jwt/v5 | 无状态登录令牌，多账号切换 |
| React | 19.3 | 前端 |
| Vite | 7 | 构建 |
| Lucide | SVG 图标 | 全站图标，无 emoji |
| yt-dlp（计划） | 最新 | 阶段 3 的解析核心 |
| Gorse（计划） | 0.5.x | 阶段 5 的推荐引擎 |

## 快速开始

### 1. 准备数据库

```bash
sudo -u postgres psql <<'SQL'
CREATE ROLE hili_app LOGIN PASSWORD 'change-me';
CREATE ROLE hili_admin LOGIN BYPASSRLS PASSWORD 'change-me-too';
CREATE DATABASE hili OWNER hili_admin;
SQL
```

两个角色必须分开。运行时不带 `BYPASSRLS`，后台写入才用 `hili_admin`。迁移由 `hili_admin` 执行，它同时是表 owner，所以数据库里开了 `FORCE ROW LEVEL SECURITY`，owner 也要过策略。

也可以用仓库自带的脚本，密码取自环境变量：

```bash
HILI_APP_PASSWORD=... HILI_ADMIN_PASSWORD=... ./scripts/dev-db.sh
```

如果本地没有 Postgres，`docker compose up -d db` 会起一个 18。

### 2. 配置

```bash
cp config.example.toml config.toml
```

至少改这三处：

- `database.url`：`hili_app` 的 DSN。
- `database.admin_url`：`hili_admin` 的 DSN。
- `auth.jwt_secret`：至少 32 字符，`openssl rand -base64 48` 生成。

环境变量可以覆盖：`HILI_DATABASE_URL`、`HILI_DATABASE_ADMIN_URL`、`HILI_JWT_SECRET`、`HILI_PORT`、`HILI_BASE_URL`、`HILI_CORS_ORIGINS`。

### 3. 迁移并启动

```bash
go run ./cmd/hili migrate
go run ./cmd/hili
```

打开 `http://localhost:8080`。第一次会跳到 `/setup`。建站完成后 `/setup` 不再写入，`accounts` 表有数据时接口直接返回冲突。

### 4. 前端开发

生产模式下 Go 直接服务 `web/dist`：

```bash
cd web
npm install
npm run build
```

开发模式用 Vite，代理 `/api` 到 8080：

```bash
cd web
npm run dev
```

### 5. 测试

```bash
go test ./...
go vet ./...
```

RLS 验收测试需要真实数据库：

```bash
HILI_TEST_DATABASE_URL='postgres://hili_app:...@127.0.0.1:5432/hili?sslmode=disable' \
HILI_TEST_ADMIN_URL='postgres://hili_admin:...@127.0.0.1:5432/hili?sslmode=disable' \
go test ./internal/database -run TestProfileIsolation -v
```

它验证四件事：画像 A 只看到自己的事件；向画像 B 写入会被 `WITH CHECK` 拒绝；画像按账号过滤；事务结束后作用域自动消失，未设置作用域的事务看不到任何行。

## 目录

```
cmd/hili            入口，serve 与 migrate 两个命令
internal/api        Gin 路由、中间件、处理器
internal/app        业务逻辑：账号、画像、密钥、设置、日志、后台
internal/auth       argon2id、JWT、API 密钥、输入校验
internal/config     TOML 配置与环境变量覆盖
internal/database   连接池、事务作用域、迁移执行
migrations          全部 DDL、RLS、索引、种子
web                 React 19 + Vite 前端
docs                架构、接口、安全、设计、合规、进度
scripts             本地数据库与启动辅助
```

## 安全要点

- 每个请求一个事务，`set_config(..., true)` 把画像身份固定在事务里。连接池换手不会把上一个用户的行带过来。
- 画像级表全部 `ENABLE` 加 `FORCE ROW LEVEL SECURITY`。策略里用 `NULLIF(current_setting(..., true), '')::uuid`，未设置和重置后都落到“不匹配任何行”。
- 运行时角色与后台角色分开。`hili_admin` 有 `BYPASSRLS`，只由 `/setup`、`/admin` 和迁移使用。
- 两把 API 密钥必须同时正确。所有失败返回同一个 `Unauthorized`，不区分是 UID 错、第一把错还是第二把错。
- 密钥哈希用 argon2id，明文只在生成响应里出现一次，数据库不存明文，也没有“查看”接口。
- 登录失败时对不存在的用户名也跑一次 argon2，避免用响应时间枚举账号。
- 密码修改会递增 `token_version`，旧令牌立即失效；当前设备拿到新令牌。
- 审计日志与业务写入在同一个事务里，动作失败不会留下假日志。

细节和威胁模型见 [docs/security.md](docs/security.md)。

## 文档

- [架构](docs/architecture.md)
- [使用说明](docs/usage.md)
- [接口](docs/api.md)
- [安全](docs/security.md)
- [设计决定](docs/design-notes.md)
- [合规声明](docs/compliance.md)
- [开发进度与 TODO](docs/todo.md)
- [审计记录](docs/audit.md)
- [开发与部署](docs/development.md)

## 开源项目

现在用到的：

- [Gin](https://github.com/gin-gonic/gin)
- [pgx](https://github.com/jackc/pgx)
- [golang-migrate](https://github.com/golang-migrate/migrate)
- [golang-jwt](https://github.com/golang-jwt/jwt)
- [Argon2 / x/crypto](https://pkg.go.dev/golang.org/x/crypto/argon2)
- [React](https://react.dev)
- [Vite](https://vite.dev)
- [Lucide](https://lucide.dev)
- [BurntSushi/toml](https://github.com/BurntSushi/toml)

计划中使用：

- [yt-dlp](https://github.com/yt-dlp/yt-dlp) 与 [lrstanley/go-ytdlp](https://github.com/lrstanley/go-ytdlp)
- [Video.js](https://videojs.com) 与 dash.js
- [Gorse](https://github.com/gorse-io/gorse)

设计阶段参考过 [pbakaus/impeccable](https://github.com/pbakaus/impeccable) 与 [Leonxlnx/taste-skill](https://github.com/Leonxlnx/taste-skill) 的方法，不复制其资产。参考记录写在设计文档里。

## 合规

本项目不储存媒体文件，但解析与代理第三方内容仍可能受到当地法律和源平台条款约束。解析层默认开启，部署者自行承担合规责任。上线前请阅读 [docs/compliance.md](docs/compliance.md)，准备版权投诉渠道，并确认目标站点允许此类访问。

## 许可证

待定。在确定许可证之前，仓库内容不构成授权。
