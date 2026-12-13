import { Link } from "react-router-dom";
import { ArrowRight, ArrowUpRight, Link2 } from "lucide-react";

const platforms = [
  {
    name: "哔哩哔哩",
    transport: "DASH · 分轨",
    href: "https://www.bilibili.com",
  },
  {
    name: "YouTube",
    transport: "直链",
    href: "https://www.youtube.com",
  },
  {
    name: "Vimeo",
    transport: "直链",
    href: "https://www.vimeo.com",
  },
  {
    name: "其他站点",
    transport: "yt-dlp 支持列表",
    href: "https://github.com/yt-dlp/yt-dlp/blob/master/supportedsites.md",
  },
];

export default function Discover() {
  return (
    <>
      <div className="page-head">
        <div>
          <span className="kicker">投稿</span>
          <h1>支持站点</h1>
          <p className="sub">从这些站点复制视频链接，到投稿页解析后发布。</p>
        </div>
        <div className="head-meta">
          <Link to="/publish" className="btn btn-primary">
            <Link2 size={14} strokeWidth={1.7} />
            去投稿
          </Link>
        </div>
      </div>

      <div className="source-flow">
        <span>
          <b>1</b> 复制源站链接
        </span>
        <ArrowRight size={14} strokeWidth={1.6} />
        <span>
          <b>2</b> 粘贴解析
        </span>
        <ArrowRight size={14} strokeWidth={1.6} />
        <span>
          <b>3</b> 确认发布
        </span>
      </div>

      <div className="platform-list">
        {platforms.map((p, i) => (
          <a
            key={p.name}
            className="platform-row"
            href={p.href}
            target="_blank"
            rel="noreferrer noopener"
          >
            <span className="num idx">{String(i + 1).padStart(2, "0")}</span>
            <span className="name">{p.name}</span>
            <span className="transport num">{p.transport}</span>
            <span className="platform-open">
              访问
              <ArrowUpRight size={14} strokeWidth={1.7} />
            </span>
          </a>
        ))}
      </div>

      <p className="hint" style={{ marginTop: 22 }}>
        本站不存储媒体文件。部署者需自行确认抓取与代理的合规性。
      </p>
    </>
  );
}
