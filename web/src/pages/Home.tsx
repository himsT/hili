import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { Play } from "lucide-react";
import { ApiError, request, type FeedVideo } from "../lib/api";
import { useSession } from "../lib/session";
import { VideoCard } from "../components/VideoCard";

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
            <VideoCard key={v.id} video={v} />
          ))}
        </div>
      )}
    </div>
  );
}
