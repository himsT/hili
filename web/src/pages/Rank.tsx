import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { ArrowUpRight, ChevronDown, Flame } from "lucide-react";
import { ApiError, request, type RankItem } from "../lib/api";
import { formatViews } from "../lib/format";
import { useDocumentTitle } from "../lib/title";
import { handleTabListKeys } from "../lib/tabs";
import { LoadError } from "../components/Feedback";

type Board = "local" | "total";

function kindLabel(item: RankItem): string {
  if (item.content_type === "video") return `${formatViews(item.views)} 次播放`;
  return item.content_type === "image_text" ? "图文" : "文字";
}

function thumbLabel(item: RankItem): string {
  if (item.content_type === "video") return "视频";
  return item.content_type === "image_text" ? "图文" : "文字";
}

function heat(value: number): string {
  if (value >= 10000) return `${(value / 10000).toFixed(1)} 万`;
  if (value >= 100) return Math.round(value).toLocaleString("zh-CN");
  return value.toFixed(1);
}

export default function Rank() {
  useDocumentTitle("排行");
  const [board, setBoard] = useState<Board>("local");
  const [local, setLocal] = useState<RankItem[]>([]);
  const [total, setTotal] = useState<RankItem[]>([]);
  const [halfLife, setHalfLife] = useState(7);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [reloadTick, setReloadTick] = useState(0);
  const [expanded, setExpanded] = useState<number | null>(null);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    request<{ local: RankItem[]; total: RankItem[]; half_life_days?: number }>("/api/rank?limit=50")
      .then((data) => {
        if (!alive) return;
        setLocal(data.local ?? []);
        setTotal(data.total ?? []);
        const days = Number(data.half_life_days);
        if (Number.isFinite(days) && days > 0) setHalfLife(days);
        setError("");
      })
      .catch((err) => {
        if (alive) setError(err instanceof ApiError ? err.message : "读取排行失败");
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [reloadTick]);

  const items = board === "local" ? local : total;
  const max = items.reduce(
    (peak, item) => Math.max(peak, board === "local" ? item.local_heat : item.total_heat),
    0,
  );

  return (
    <>
      <div className="page-head">
        <div>
          <span className="kicker">排行</span>
          <h1>热度榜</h1>
          <p className="sub">按互动计算，每 60 秒更新。</p>
        </div>
        <div className="head-meta">
          <span className="rank-window">{halfLife} 天半衰期</span>
        </div>
      </div>

      <div className="rank-toolbar">
        <div className="rank-switch" role="tablist" aria-label="榜单" onKeyDown={handleTabListKeys}>
          <button
            role="tab"
            aria-selected={board === "local"}
            data-active={board === "local"}
            onClick={() => {
              setBoard("local");
              setExpanded(null);
            }}
          >
            本站
          </button>
          <button
            role="tab"
            aria-selected={board === "total"}
            data-active={board === "total"}
            onClick={() => {
              setBoard("total");
              setExpanded(null);
            }}
          >
            合计
          </button>
        </div>
        <span className="rank-note">
          {board === "local" ? "只算站内互动" : "本站加源平台"}
        </span>
      </div>

      {loading && (
        <div className="rank-list rank-skeleton" role="status" aria-label="正在读取排行">
          {[0, 1, 2, 3, 4].map((i) => (
            <div className="rank-row" key={i} aria-hidden="true">
              <span className="sk-dot" />
              <span className="sk-thumb" />
              <span className="sk-copy">
                <i className="sk-line" />
                <i className="sk-line short" />
              </span>
            </div>
          ))}
        </div>
      )}

      {!loading && error && (
        <LoadError
          title="没能读到排行"
          message={error}
          onRetry={() => setReloadTick((v) => v + 1)}
        />
      )}

      {!loading && !error && items.length === 0 && (
        <div className="empty-block">
          <Flame size={24} strokeWidth={1.5} />
          <h2>还没有上榜的稿件</h2>
          <p>有互动之后会按热度排出来。</p>
        </div>
      )}

      {!loading && !error && items.length > 0 && (
        <ol className="rank-list">
          {items.map((item, index) => {
            const value = board === "local" ? item.local_heat : item.total_heat;
            const width = max > 0 ? Math.max(4, (value / max) * 100) : 0;
            return (
              <li key={item.id} className="rank-row" data-top={index < 3}>
                <span className="rank-num">{String(index + 1).padStart(2, "0")}</span>
                <Link to={`/v/${item.id}`} className="rank-thumb" aria-label={`${item.title} 封面`}>
                  {item.cover_url ? (
                    <img
                      src={item.cover_url}
                      alt=""
                      loading={index < 3 ? "eager" : "lazy"}
                      fetchPriority={index < 3 ? "high" : undefined}
                      decoding="async"
                      referrerPolicy="no-referrer"
                    />
                  ) : (
                    <span className="rank-thumb-empty">{thumbLabel(item)}</span>
                  )}
                </Link>
                <div className="rank-copy">
                  <Link to={`/v/${item.id}`} className="rank-title">
                    {item.title}
                  </Link>
                  <span className="rank-meta">
                    {item.author_name ?? "未知作者"} · {kindLabel(item)}
                  </span>
                  <span className="rank-bar" aria-hidden="true">
                    <i style={{ width: `${width}%` }} />
                  </span>
                </div>
                <div className="rank-heat">
                  <span className="num">{heat(value)}</span>
                  <span>热度</span>
                </div>
                <Link to={`/v/${item.id}`} className="rank-open" aria-label="打开稿件">
                  <ArrowUpRight size={15} strokeWidth={1.7} />
                </Link>
                <button
                  type="button"
                  className="rank-expand"
                  aria-label={`${item.title} 的热度构成`}
                  aria-expanded={expanded === item.id}
                  onClick={() => setExpanded((value) => (value === item.id ? null : item.id))}
                >
                  <ChevronDown size={15} strokeWidth={1.7} />
                </button>
                {expanded === item.id && (
                  <div className="rank-breakdown">
                    {[
                      ["点赞", item.stats.likes],
                      ["评论", item.stats.comments],
                      ["收藏", item.stats.favorites],
                      ["投币", item.stats.coins],
                      ["转发", item.stats.shares],
                      ["播放", item.stats.views],
                    ].map(([label, value]) => (
                      <div key={label}>
                        <span>{label}</span>
                        <strong className="num">{Number(value).toLocaleString("zh-CN")}</strong>
                      </div>
                    ))}
                    <p className="hint">
                      {board === "local"
                        ? "本站热度只计算这些站内互动，并按半衰期衰减。"
                        : "合计热度还包含源平台公开统计。"}
                    </p>
                  </div>
                )}
              </li>
            );
          })}
        </ol>
      )}
    </>
  );
}
