import { Link } from "react-router-dom";
import { ArrowLeft, ExternalLink, Layers, Scale, ShieldCheck } from "lucide-react";
import { useSession } from "../lib/session";
import { useDocumentTitle } from "../lib/title";

const projects = [
  { name: "Go", note: "后端服务、解析调度与鉴权", license: "BSD-3-Clause", url: "https://go.dev/" },
  { name: "Gin", note: "HTTP 路由与中间件", license: "MIT", url: "https://gin-gonic.com/" },
  { name: "pgx", note: "PostgreSQL 驱动与连接池", license: "MIT", url: "https://github.com/jackc/pgx" },
  { name: "PostgreSQL", note: "业务库与行级安全策略", license: "PostgreSQL License", url: "https://www.postgresql.org/" },
  { name: "golang-migrate", note: "数据库迁移", license: "MIT", url: "https://github.com/golang-migrate/migrate" },
  { name: "cel-go", note: "触发规则的 CEL 表达式", license: "Apache-2.0", url: "https://github.com/google/cel-go" },
  { name: "yt-dlp", note: "源平台链接解析，经 go-ytdlp 调用", license: "Unlicense", url: "https://github.com/yt-dlp/yt-dlp" },
  { name: "goldmark", note: "文字稿和图文稿的 Markdown 渲染", license: "MIT", url: "https://github.com/yuin/goldmark" },
  { name: "bluemonday", note: "Markdown 输出白名单过滤", license: "BSD-3-Clause", url: "https://github.com/microcosm-cc/bluemonday" },
  { name: "React", note: "前端界面", license: "MIT", url: "https://react.dev/" },
  { name: "Vite", note: "前端构建与开发服务", license: "MIT", url: "https://vite.dev/" },
  { name: "Video.js React", note: "直链与 DASH 播放器界面", license: "Apache-2.0", url: "https://github.com/videojs/video.js" },
  { name: "dash.js", note: "DASH 播放与清晰度切换", license: "BSD-3-Clause", url: "https://github.com/Dash-Industry-Forum/dash.js" },
  { name: "hls.js", note: "非 Safari 浏览器的 HLS 播放", license: "Apache-2.0", url: "https://github.com/video-dev/hls.js" },
  { name: "Lucide", note: "界面图标", license: "ISC", url: "https://lucide.dev/" },
];

const principles = [
  {
    icon: Layers,
    title: "不储存媒体文件",
    text: "视频、封面和作者资料通过源链接解析后播放；本站只保存解析出的地址、快照和站内互动。",
  },
  {
    icon: ShieldCheck,
    title: "源平台只读",
    text: "点赞、收藏、投币、评论和弹幕都是本站行为，不会回写源平台，也不需要提交源平台账号。",
  },
  {
    icon: Scale,
    title: "版权与合规",
    text: "源内容的权利归原作者和源平台所有。部署者需要自行确认解析与展示行为符合当地法律和源站条款；发现权利问题可通过稿件、评论或用户页的举报入口提交，由部署者处理。本站代码以 MIT 许可证发布。",
  },
];

export default function About() {
  const { site } = useSession();
  const name = site?.site_name ?? "本站";
  useDocumentTitle("关于");

  return (
    <div className="about-page">
      <div className="page-head">
        <div>
          <span className="kicker">关于</span>
          <h1>{name}</h1>
          <p className="sub">
            一个不储存媒体文件的视频聚合平台。提交源平台链接，解析后在站内播放；站内互动独立记录。
          </p>
        </div>
        <div className="head-meta">
          <Link to="/" className="btn btn-quiet">
            <ArrowLeft size={14} strokeWidth={1.7} />
            回首页
          </Link>
        </div>
      </div>

      <div className="about-principles">
        {principles.map(({ icon: Icon, title, text }) => (
          <section className="about-card" key={title}>
            <span className="about-icon">
              <Icon size={18} strokeWidth={1.7} />
            </span>
            <h2>{title}</h2>
            <p>{text}</p>
          </section>
        ))}
      </div>

      <section className="about-projects">
        <header className="about-section-head">
          <div>
            <span className="kicker">开源项目</span>
            <h2>本站使用的开源软件</h2>
          </div>
          <span className="hint">完整依赖清单见仓库 docs/licenses.md</span>
        </header>
        <div className="about-project-grid">
          {projects.map((project) => (
            <a
              key={project.name}
              className="about-project"
              href={project.url}
              target="_blank"
              rel="noreferrer noopener"
            >
              <span className="about-project-main">
                <strong>{project.name}</strong>
                <span>{project.note}</span>
              </span>
              <span className="about-project-meta">
                <span className="about-license">{project.license}</span>
                <ExternalLink size={13} strokeWidth={1.7} />
              </span>
            </a>
          ))}
        </div>
      </section>

      <p className="about-footnote">
        站点名称、配置和内容由部署者维护。如果源内容涉及权利问题，请联系部署者处理。
      </p>
    </div>
  );
}
