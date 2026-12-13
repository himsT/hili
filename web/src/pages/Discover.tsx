import { ArrowUpRight } from "lucide-react";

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
          <span className="kicker">来源</span>
          <h1>支持的来源</h1>
          <p className="sub">解析由 yt-dlp 完成，播放通过本站代理。</p>
        </div>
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
            <ArrowUpRight size={16} strokeWidth={1.5} />
          </a>
        ))}
      </div>

      <p className="hint" style={{ marginTop: 26 }}>
        本站不存储媒体文件。部署者需自行确认抓取与代理的合规性。
      </p>
    </>
  );
}
