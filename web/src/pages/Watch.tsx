import { useEffect, useMemo, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { ArrowLeft, ExternalLink, Play, Radio } from "lucide-react";
import { ApiError, request, type LocalStats, type SourceStats, type VideoDetail } from "../lib/api";

function count(value: number | null | undefined): string {
  if (value === null || value === undefined) return "--";
  return value.toLocaleString("zh-CN");
}

function duration(seconds: number): string {
  if (!seconds) return "--";
  const total = Math.round(seconds);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (h > 0) return `${h}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  return `${m}:${String(s).padStart(2, "0")}`;
}

export default function Watch() {
  const { id } = useParams();
  const [detail, setDetail] = useState<VideoDetail | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [quality, setQuality] = useState("");

  useEffect(() => {
    let alive = true;
    setLoading(true);
    request<VideoDetail>(`/api/videos/${id}`)
      .then((data) => {
        if (!alive) return;
        setDetail(data);
        const direct = data.streams.find((s) => s.mode === "direct" && s.available);
        if (direct) setQuality(direct.quality);
        setError("");
      })
      .catch((err) => {
        if (!alive) return;
        setError(err instanceof ApiError ? err.message : "读取稿件失败");
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [id]);

  const direct = useMemo(
    () => detail?.streams.filter((s) => s.mode === "direct" && s.available) ?? [],
    [detail],
  );
  const selected = direct.find((s) => s.quality === quality) ?? direct[0];
  const dashOnly = detail !== null && direct.length === 0;

  if (loading) {
    return (
      <div className="empty-page">
        <div>
          <span className="kicker">正在读取</span>
          <h1 style={{ marginTop: 12 }}>稿件</h1>
        </div>
      </div>
    );
  }

  if (error || !detail) {
    return (
      <div className="empty-page">
        <div>
          <span className="kicker">读取失败</span>
          <h1 style={{ marginTop: 12 }}>{error || "稿件不存在"}</h1>
          <p>可能是还没到发布时间，或者已经下架。</p>
          <Link to="/" className="btn" style={{ marginTop: 20 }}>
            <ArrowLeft size={14} strokeWidth={1.7} />
            回首页
          </Link>
        </div>
      </div>
    );
  }

  const { video, source, local, combined } = detail;
  const src = selected ? `/api/stream/${video.id}/${encodeURIComponent(selected.quality)}/video` : "";

  return (
    <div className="watch">
      <div className="player-frame">
        {selected ? (
          <video
            key={selected.quality}
            className="player-video"
            controls
            playsInline
            preload="metadata"
            poster={video.cover_url ?? undefined}
            src={src}
          />
        ) : (
          <div
            className="player-dash"
            style={video.cover_url ? { backgroundImage: `url(${video.cover_url})` } : undefined}
          >
            <div className="player-dash-inner">
              <Radio size={26} strokeWidth={1.4} />
              <strong>DASH 清单已生成</strong>
              <p>
                这条源只有分轨流，原生播放器放不了。清单和代理已经就绪，dash.js 播放器在下一阶段接。
              </p>
              <a
                className="btn"
                href={`/api/manifest/${video.id}.mpd`}
                target="_blank"
                rel="noreferrer"
              >
                查看 MPD
                <ExternalLink size={14} strokeWidth={1.6} />
              </a>
            </div>
          </div>
        )}
      </div>

      <div className="watch-grid">
        <div className="watch-body">
          <div className="watch-line">
            <span className="tag tag-source">源平台</span>
            <span className="tag tag-local">本站</span>
            {video.source_platform && <span className="tag">{video.source_platform}</span>}
            <span className="num" style={{ color: "var(--ink-4)", fontSize: 11 }}>
              #{video.id} · {duration(video.duration_seconds)}
            </span>
          </div>
          <h1>{video.title}</h1>
          <div className="watch-byline">
            <span>{video.author_name ?? "未知作者"}</span>
            {video.source_url && (
              <a href={video.source_url} target="_blank" rel="noreferrer noopener">
                源站页面
                <ExternalLink size={12} strokeWidth={1.7} />
              </a>
            )}
            <span className="num">
              {new Date(video.created_at).toLocaleDateString("zh-CN")}
            </span>
          </div>

          {video.description && (
            <p className="watch-desc">{video.description}</p>
          )}

          <section className="stats-board">
            <StatsColumn label="源平台" tone="source" stats={source.stats} />
            <StatsColumn label="本站" tone="local" stats={local} />
            <StatsColumn label="合计" tone="ink" stats={combined} />
          </section>

          <p className="hint" style={{ marginTop: 12 }}>
            源平台数字只读，本站互动单独记账。缺失的源站字段显示 `--`，不按 0 处理。
          </p>
        </div>

        <aside className="watch-side">
          <div className="side-block">
            <div className="side-title">
              <span className="kicker">清晰度</span>
              <span className="num" style={{ fontSize: 10, color: "var(--ink-4)" }}>
                {detail.streams.length} 路
              </span>
            </div>
            <div className="quality-list">
              {detail.streams.map((s) => {
                const usable = s.mode === "direct" && s.available;
                return (
                  <button
                    key={`${s.quality}-${s.mode}`}
                    className="quality-item"
                    data-active={s.quality === selected?.quality}
                    disabled={!usable}
                    onClick={() => setQuality(s.quality)}
                    title={usable ? s.quality : "需要 DASH 播放器"}
                  >
                    <span className="num">{s.quality}</span>
                    <span>{s.mode === "dash" ? "DASH" : "直链"}</span>
                  </button>
                );
              })}
              {detail.streams.length === 0 && <span className="hint">没有可用流</span>}
            </div>
            {dashOnly && (
              <p className="hint" style={{ marginTop: 10 }}>
                当前稿件只有 DASH 分轨。播放器接入后，这里的清晰度按钮会生效。
              </p>
            )}
          </div>

          <div className="side-block">
            <div className="side-title">
              <span className="kicker">源信息</span>
            </div>
            <div className="side-row">
              <span>源站</span>
              <span className="value">{video.source_platform ?? "--"}</span>
            </div>
            <div className="side-row">
              <span>源站 ID</span>
              <span className="value">{video.source_video_id ?? "--"}</span>
            </div>
            <div className="side-row">
              <span>作者</span>
              <span className="value">{video.source_author_name ?? "--"}</span>
            </div>
            <div className="side-row">
              <span>抓取时间</span>
              <span className="value">
                {source.fetched_at ? new Date(source.fetched_at).toLocaleString("zh-CN") : "--"}
              </span>
            </div>
          </div>

          <div className="side-block">
            <div className="side-title">
              <span className="kicker">播放地址</span>
            </div>
            <p className="hint">
              播放走本站代理，源站直链不暴露。清单：
              <a
                href={`/api/manifest/${video.id}.mpd`}
                target="_blank"
                rel="noreferrer"
                style={{ marginLeft: 4, borderBottom: "1px solid var(--line-strong)" }}
              >
                {video.id}.mpd
              </a>
            </p>
          </div>
        </aside>
      </div>
    </div>
  );
}

function StatsColumn({
  label,
  tone,
  stats,
}: {
  label: string;
  tone: "source" | "local" | "ink";
  stats: SourceStats | LocalStats;
}) {
  const get = (key: keyof LocalStats): number | null => {
    const raw = stats as Record<string, number | null>;
    if (key in raw) {
      const direct = raw[key];
      if (typeof direct === "number") return direct;
      if (direct === null) return null;
    }
    const aliases: Record<keyof LocalStats, keyof SourceStats> = {
      likes: "like",
      comments: "comment",
      favorites: "favorite",
      coins: "coin",
      shares: "share",
      views: "view",
    };
    const value = (stats as unknown as SourceStats)[aliases[key]];
    return value ?? null;
  };

  const rows: { label: string; key: keyof LocalStats }[] = [
    { label: "播放", key: "views" },
    { label: "点赞", key: "likes" },
    { label: "评论", key: "comments" },
    { label: "收藏", key: "favorites" },
    { label: "投币", key: "coins" },
    { label: "转发", key: "shares" },
  ];

  return (
    <div className="stat-col" data-tone={tone}>
      <div className="stat-col-head">
        {tone === "source" ? <Play size={12} strokeWidth={1.7} /> : null}
        <span className="kicker">{label}</span>
      </div>
      <div className="stat-list">
        {rows.map((row) => (
          <div key={row.key}>
            <span>{row.label}</span>
            <strong className="num">{count(get(row.key))}</strong>
          </div>
        ))}
      </div>
    </div>
  );
}
