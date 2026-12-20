# 开发与部署

## 本机依赖

- Go 1.27.5+
- Node 22+
- PostgreSQL 16+（开发和迁移在 18 上验证）
- Git

## 数据库角色

两个角色必须分开，不能偷懒用一个超级用户跑全部。

```sql
CREATE ROLE hili_app LOGIN PASSWORD '...';
CREATE ROLE hili_admin LOGIN BYPASSRLS PASSWORD '...';
CREATE DATABASE hili OWNER hili_admin;
```

- 迁移用 `hili_admin`。它是表 owner，所以迁移里给每张画像表都开了 `FORCE ROW LEVEL SECURITY`。
- 应用运行时用 `hili_app`。它没有 `BYPASSRLS`，也没有表所有权。
- `/setup` 与 `/admin` 写入走 `hili_admin` 池，常规请求拿不到。

本地脚本：

```bash
HILI_APP_PASSWORD=dev-app HILI_ADMIN_PASSWORD=dev-admin ./scripts/dev-db.sh
```

脚本可重复执行，角色和库存在就跳过创建，只重设密码。

## 配置

```bash
cp config.example.toml config.toml
```

关键项：

| 键 | 说明 |
| --- | --- |
| `database.url` | 运行时 DSN，必须用 `hili_app` |
| `database.admin_url` | 迁移与后台 DSN，必须用 `hili_admin` |
| `auth.jwt_secret` | 至少 32 字符，不要提交 |
| `auth.token_ttl_hours` | 1 到 8760 小时 |
| `server.base_url` | 公开 http(s) 源，`release` 模式必须填写，不能带路径/查询/凭据 |
| `server.port` | 进程端口；后台里的 `server_port` 只是待生效值 |
| `server.static_dir` | 前端构建产物目录，默认 `./web/dist` |
| `server.trusted_proxies` | 仅在反向代理后填写可信 IP/CIDR，默认不信任转发头 |
| `http.cors_origins` | 完整 http(s) origin，不带路径、通配符或凭据 |
| `parsing.*_timeout_seconds` | 1 到 600 秒；`ytdlp_concurrency` 1 到 100 |

环境变量覆盖：`HILI_DATABASE_URL`、`HILI_DATABASE_ADMIN_URL`、`HILI_JWT_SECRET`、`HILI_PORT`、`HILI_BASE_URL`、`HILI_MODE`、`HILI_STATIC_DIR`、`HILI_CORS_ORIGINS`、`HILI_TRUSTED_PROXIES`。

## 迁移

```bash
go run ./cmd/hili migrate
```

迁移文件在 `migrations/`，通过 `embed` 打进二进制。新增迁移：

```bash
migrate create -ext sql -dir migrations -seq add_something
```

只做 DDL。RLS 策略与建表放在同一个迁移里，不要留到应用启动时再补。

回滚：

```bash
migrate -path migrations -database "$HILI_DATABASE_ADMIN_URL" down 1
```

`cmd/hili migrate` 只向上，不提供 down，避免生产误操作。

## 启动

```bash
go run ./cmd/hili
```

首次访问 `/setup`。建站完成后接口拒绝再次写入。

前端：

```bash
cd web
npm ci
npm run dev      # http://localhost:5173，代理 /api 到 8080
npm run build    # 产物到 web/dist，由 Go 直接服务
```

## 代码风格

- Go：`gofmt`、`go vet`。提交前跑。
- 注释解释“为什么”，不复述“做了什么”。
- 导出的类型和函数写一句完整的话，不以小写开头。
- 前端：TypeScript strict，组件一个文件一个主导出，样式类名用短横线。
- 不使用 emoji 作为图标或文案。
- 用户可见文案写“发生了什么”，不写“请进行相关操作”。

## 测试

```bash
go test ./...
```

不需要数据库的部分：argon2id、JWT、用户名与密码校验。

需要数据库：

```bash
HILI_TEST_DATABASE_URL='postgres://hili_app:...@127.0.0.1:5432/hili?sslmode=disable' \
HILI_TEST_ADMIN_URL='postgres://hili_admin:...@127.0.0.1:5432/hili?sslmode=disable' \
go test ./internal/database -run TestProfileIsolation -v
```

它会验证 RLS 的四个关键行为，失败时不要绕过，先修策略或事务作用域。

## 持续集成

`.github/workflows/ci.yml` 在每次 push 到 `main` 和每个 pull request 上跑三个任务：

1. `backend`：`gofmt` 检查、`go build`、`go vet`、`go test`、`govulncheck`。
2. `integration`：起一个 `postgres:18-alpine` 服务，创建 `hili_app` / `hili_admin` 角色并启用 `pg_trgm`，跑全部迁移，再跑数据库端到端测试（RLS、发布、互动、空间、私信、触发规则、定时发布、HTTP 路由）。
3. `frontend`：Node 22，`npm ci`，检查图片异步解码和文字对比度，跑 vitest 组件测试，`npm audit --omit=dev --audit-level=high`，再 `npm run build` 并上传 `web/dist`。

在 Actions 页面可以直接看每个步骤的结论。集成任务里的数据库是一次性的，失败不会留下环境。

本地复现集成任务：

```bash
docker compose up -d db
HILI_APP_PASSWORD=hili_app_test HILI_ADMIN_PASSWORD=hili_admin_test ./scripts/dev-db.sh
HILI_DATABASE_URL='postgres://hili_app:hili_app_test@127.0.0.1:5432/hili?sslmode=disable' \
HILI_DATABASE_ADMIN_URL='postgres://hili_admin:hili_admin_test@127.0.0.1:5432/hili?sslmode=disable' \
HILI_JWT_SECRET='local-only-secret-that-is-long-enough' \
go run ./cmd/hili migrate
```

前端依赖已经提交 `web/package-lock.json`，本地和 CI 都用 `npm ci`。本机有 WebDriver（例如 WebKitWebDriver）时，可以设 `VISUAL_USER` / `VISUAL_PASS` 跑 `npm run visual` 截 1440/1024/390 三档并检查横向溢出，脚本不进 CI。

## Docker

只起数据库：

```bash
docker compose up -d db
```

构建完整镜像：

```bash
docker build -t hili .
docker run --rm -p 8080:8080 \
  -e HILI_DATABASE_URL='postgres://hili_app:...@host:5432/hili?sslmode=disable' \
  -e HILI_DATABASE_ADMIN_URL='postgres://hili_admin:...@host:5432/hili?sslmode=disable' \
  -e HILI_JWT_SECRET='...' \
  hili
```

镜像里没有 `config.toml`，全靠环境变量。迁移在容器外先跑，或者把 entrypoint 改成 `sh -c './hili migrate && ./hili'`，二选一，别让多个副本同时迁移。

## 性能预算

| 指标 | 目标 |
| --- | --- |
| 首屏 JS（gzip） | ≤ 200KB |
| LCP | ≤ 2.5s |
| API P95 读 | ≤ 400ms |
| API P95 写 | ≤ 800ms |

当前首屏主包约 299KB 原始 / 96KB gzip，播放器主 chunk 约 268KB / 76KB gzip；DASH 适配器与 dash.js 单独拆成约 876KB / 260KB gzip，HLS 的 hls.js 单独约 597KB / 186KB gzip，只在播放对应类型时才加载。每次加依赖前先看 gzip 体积。

双密钥校验每次两次 argon2id，约 100ms。如果账号 API 的 P95 超了，先量再决定是否换 HMAC。

## 常见问题

**`/setup` 一直跳回来。**
检查 `site_settings.setup_completed` 与 `accounts` 是否为空。迁移没跑完时也会这样。

**登录返回 401。**
先确认数据库里 `accounts.password_hash` 是 `$argon2id$...`。用别的工具生成的 bcrypt 哈希不会被接受。

**画像接口返回 403。**
`X-Profile-Id` 不属于当前账号，或画像已软删除。省略这个头会用默认画像。

**RLS 测试看到 0 行。**
正常。未设置作用域的事务本来就应该看不到任何画像行。检查测试是否在事务里调用了 `set_config(..., true)`。

**Postgres 在 proot/Termux 里 `initdb` 卡住。**
这是环境限制，不是项目问题。换一台普通 Linux 或容器跑数据库。
