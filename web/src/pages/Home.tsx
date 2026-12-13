import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { Play } from "lucide-react";
import { ApiError, request, type FeedVideo } from "../lib/api";
import { useSession } from "../lib/session";

function duration(seconds: number): string {
  if (!seconds) return "";
  const total = Math.round(seconds);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (h > 0) return `${h}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  return `${m}:${String(s).padStart(2, "0")}`;
}

function views(n: number): string {
  if (n >= 100000000) return `${(n / 100000000).toFixed(1)} 亿`;
  if (n >= 10000) return `${(n / 10000).toFixed(1)} 万`;
  return String(n);
}

export default function Home() {
  const { current } = useSession();
  const [params] = useSearchParams();
  const q = params.get("q")?.trim() ?? "";
  const [items, setItems] = useState<FeedVideo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let alive = true;
    setLoading(true);
    const url = `/api/videos?limit=24${q ? `&q=${encodeURIComponent(q)}` : ""}`;
    request<{ items: FeedVideo[] }>(url)
      .then((data) => {
        if (!alive) return;
        setItems(data.items ?? []);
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
  }, [q]);

  return (
    <div className="feed-page">
      <div className="feed-bar">
        <div className="chips" role="tablist" aria-label="稿件排序">
          <span className="chip" data-active="true">
            最新
          </span>
          <span className="chip" aria-disabled="true" title="画像推荐接入后开放">
            推荐
          </span>
          <span className="chip" aria-disabled="true" title="热度榜接入后开放">
            排行
          </span>
        </div>
        <div className="feed-right">
          {q && (
            <span className="feed-query">
              “{q}” 的搜索结果
              <Link to="/">清除</Link>
            </span>
          )}
          <span className="feed-count">{loading ? "正在读取" : `${items.length} 条稿件`}</span>
        </div>
      </div>

      {loading ? (
        <div className="video-grid">
          {[0, 1, 2, 3].map((i) => (
            <div className="video-card skeleton" key={i}>
              <div className="thumb" />
              <div className="sk-line" />
              <div className="sk-line short" />
            </div>
          ))}
        </div>
      ) : error ? (
        <div className="empty-block">
          <h2>没能读到稿件</h2>
          <p>{error}</p>
        </div>
      ) : items.length === 0 ? (
        <div className="empty-block">
          <Play size={26} strokeWidth={1.5} />
          <h2>{q ? "没有找到相关视频" : "这里还没有视频"}</h2>
          <p>{q ? "换个关键词试试。" : "放一条源站链接进来，解析之后会排在这里。"}</p>
          {current && (
            <Link to="/publish" className="btn btn-primary">
              发布第一条稿件
            </Link>
          )}
        </div>
      ) : (
        <div className="video-grid">
          {items.map((v) => (
            <Link key={v.id} to={`/v/${v.id}`} className="video-card">
              <div className="thumb">
                {v.cover_url ? (
                  <img
                    src={v.cover_url}
                    alt=""
                    loading="lazy"
                    referrerPolicy="no-referrer"
                  />
                ) : (
                  <div className="thumb-empty">
                    <Play size={22} strokeWidth={1.4} />
                  </div>
                )}
                {v.source_platform && <span className="thumb-source">{v.source_platform}</span>}
                {v.duration_seconds > 0 && <span className="thumb-time">{duration(v.duration_seconds)}</span>}
              </div>
              <h3>{v.title}</h3>
              <div className="video-meta">
                <span>{v.author_name ?? "未知作者"}</span>
                <span>{views(v.views)} 次播放</span>
              </div>
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}
