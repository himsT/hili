import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { ArrowUpRight, Flame } from "lucide-react";
import { ApiError, request, type RankItem } from "../lib/api";
import { formatViews } from "../lib/format";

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
  const [board, setBoard] = useState<Board>("local");
  const [local, setLocal] = useState<RankItem[]>([]);
  const [total, setTotal] = useState<RankItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let alive = true;
    setLoading(true);
    request<{ local: RankItem[]; total: RankItem[] }>("/api/rank?limit=50")
      .then((data) => {
        if (!alive) return;
        setLocal(data.local ?? []);
        setTotal(data.total ?? []);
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
  }, []);

  const items = board === "local" ? local : total;

  return (
    <>
      <div className="page-head">
        <div>
          <span className="kicker">排行 / 热度</span>
          <h1>站里现在热的</h1>
          <p className="sub">
            本站榜只算站内点赞、评论、收藏、投币、转发和播放；合计榜再把源平台数字加进来。两边都按 7 天半衰期随时间回落。
          </p>
        </div>
        <div className="head-meta">
          <span className="tag tag-local">本站</span>
          <span className="tag tag-source">源平台</span>
        </div>
      </div>

      <div className="rank-switch" role="tablist" aria-label="榜单">
        <button
          role="tab"
          aria-selected={board === "local"}
          data-active={board === "local"}
          onClick={() => setBoard("local")}
        >
          本站热度
        </button>
        <button
          role="tab"
          aria-selected={board === "total"}
          data-active={board === "total"}
          onClick={() => setBoard("total")}
        >
          合计热度
        </button>
      </div>

      {loading && <p className="hint">正在算热度</p>}
      {!loading && error && <p className="error-text">{error}</p>}
      {!loading && !error && items.length === 0 && (
        <div className="empty-block">
          <Flame size={24} strokeWidth={1.5} />
          <h2>还没有可排的稿件</h2>
          <p>有互动之后，这里会按热度排出来。</p>
        </div>
      )}

      <ol className="rank-list">
        {items.map((item, index) => (
          <li key={item.id} className="rank-row" data-top={index < 3}>
            <span className="rank-num">{index + 1}</span>
            <Link to={`/v/${item.id}`} className="rank-thumb">
              {item.cover_url ? (
                <img src={item.cover_url} alt="" loading="lazy" referrerPolicy="no-referrer" />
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
            </div>
            <div className="rank-heat">
              <span className="num">
                {heat(board === "local" ? item.local_heat : item.total_heat)}
              </span>
              <span>热度</span>
            </div>
            <Link to={`/v/${item.id}`} className="rank-open" aria-label="打开稿件">
              <ArrowUpRight size={15} strokeWidth={1.7} />
            </Link>
          </li>
        ))}
      </ol>
    </>
  );
}
