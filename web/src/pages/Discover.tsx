import { ArrowUpRight } from "lucide-react";

const platforms = [
  {
    idx: "01",
    name: "哔哩哔哩",
    transport: "DASH · 分轨",
    note: "视频与音频分开取，服务端合成 MPD。清晰度跟着源站走。",
    href: "https://www.bilibili.com",
  },
  {
    idx: "02",
    name: "YouTube",
    transport: "progressive · direct",
    note: "源站返回单文件时直接代理播放，不再拆轨。",
    href: "https://www.youtube.com",
  },
  {
    idx: "03",
    name: "Vimeo",
    transport: "direct",
    note: "同一直链代理层。Referer 与 UA 按源站规则注入。",
    href: "https://vimeo.com",
  },
  {
    idx: "04",
    name: "其他站点",
    transport: "yt-dlp 支持列表",
    note: "不单独维护白名单，解析器覆盖 yt-dlp 能处理的站点。",
    href: "https://github.com/yt-dlp/yt-dlp/blob/master/supportedsites.md",
  },
];

export default function Discover() {
  return (
    <>
      <div className="page-head">
        <div>
          <span className="kicker">发现 / 源平台</span>
          <h1>画面从哪里来</h1>
          <p className="sub">
            这里不存放媒体文件。每一条播放都指向源站，本站只负责解析、代理和站内互动。
          </p>
        </div>
        <div className="head-meta">
          <span className="tag tag-source">只读</span>
        </div>
      </div>

      <div className="platform-list">
        {platforms.map((p) => (
          <a
            key={p.idx}
            className="platform-row"
            href={p.href}
            target="_blank"
            rel="noreferrer noopener"
          >
            <span className="num idx">{p.idx}</span>
            <span className="name">{p.name}</span>
            <span className="transport num">{p.transport}</span>
            <span className="note">{p.note}</span>
            <ArrowUpRight size={16} strokeWidth={1.5} />
          </a>
        ))}
      </div>

      <p className="hint" style={{ marginTop: 26, maxWidth: "62ch" }}>
        解析层默认开启。部署者需要自行确认抓取与代理在当地的法律与平台条款下是否允许。
        本站不会要求源平台账号，也不会把站内点赞、收藏写回源站。
      </p>
    </>
  );
}
