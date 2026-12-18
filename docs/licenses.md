# 依赖许可证

这里列直接依赖。完整的传递依赖以 `go.sum` 和 `web/package-lock.json` 为准，部署或再分发前应连同传递依赖的许可证一起核对。

## Go

| 依赖 | 许可证 |
| --- | --- |
| github.com/gin-gonic/gin | MIT |
| github.com/jackc/pgx/v5 | MIT |
| github.com/golang-migrate/migrate/v4 | MIT |
| github.com/lrstanley/go-ytdlp | MIT |
| github.com/yuin/goldmark | MIT |
| github.com/microcosm-cc/bluemonday | BSD-3-Clause |
| golang.org/x/crypto | BSD-3-Clause |
| github.com/golang-jwt/jwt/v5 | MIT |
| github.com/google/uuid | BSD-3-Clause |
| github.com/BurntSushi/toml | MIT |

## 前端

| 依赖 | 许可证 |
| --- | --- |
| react / react-dom | MIT |
| react-router-dom | MIT |
| vite | MIT |
| typescript | Apache-2.0 |
| @videojs/react | Apache-2.0 |
| @videojs/dash-video | Apache-2.0 |
| lucide-react | ISC |
| hls.js | Apache-2.0 |

## 外部服务

- yt-dlp 由部署环境或 go-ytdlp 安装，许可证为 Unlicense。
- 源平台的视频、封面和作者资料归源平台及原作者，本站只做展示和代理，不改变源平台授权。
