import { useEffect, useState } from "react";
import { Star, ThumbsUp } from "lucide-react";
import { ApiError, request, type LibraryItem } from "../lib/api";
import { useSession } from "../lib/session";
import { VideoCard } from "../components/VideoCard";

type Kind = "favorite" | "like";

export default function Library() {
  const { current, profileId } = useSession();
  const [kind, setKind] = useState<Kind>("favorite");
  const [items, setItems] = useState<LibraryItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [more, setMore] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    setPage(1);
    setItems([]);
    setTotal(0);
  }, [kind]);

  useEffect(() => {
    if (!current) return;
    let alive = true;
    if (page === 1) setLoading(true);
    else setMore(true);
    request<{ items: LibraryItem[]; total: number }>(
      `/api/me/library?kind=${kind}&page=${page}&page_size=24`,
      { token: current.token, profileId },
    )
      .then((data) => {
        if (!alive) return;
        const batch = data.items ?? [];
        setItems((prev) => (page === 1 ? batch : [...prev, ...batch]));
        setTotal(data.total ?? 0);
        setError("");
      })
      .catch((err) => {
        if (alive) setError(err instanceof ApiError ? err.message : "读取失败");
      })
      .finally(() => {
        if (!alive) return;
        setLoading(false);
        setMore(false);
      });
    return () => {
      alive = false;
    };
  }, [kind, page, current, profileId]);

  return (
    <>
      <div className="page-head">
        <div>
          <span className="kicker">我的</span>
          <h1>{kind === "favorite" ? "收藏" : "点赞"}</h1>
          <p className="sub">{total > 0 ? `${total} 条` : "还没有内容"}</p>
        </div>
        <div className="head-meta">
          <div className="rank-switch" role="tablist" aria-label="列表">
            <button data-active={kind === "favorite"} onClick={() => setKind("favorite")}>
              <Star size={12} strokeWidth={1.8} />
              收藏
            </button>
            <button data-active={kind === "like"} onClick={() => setKind("like")}>
              <ThumbsUp size={12} strokeWidth={1.8} />
              点赞
            </button>
          </div>
        </div>
      </div>

      {loading && <p className="hint">正在读取</p>}
      {!loading && error && <p className="error-text">{error}</p>}
      {!loading && !error && items.length === 0 && (
        <div className="empty-block">
          {kind === "favorite" ? (
            <Star size={24} strokeWidth={1.5} />
          ) : (
            <ThumbsUp size={24} strokeWidth={1.5} />
          )}
          <h2>{kind === "favorite" ? "还没有收藏" : "还没有点赞"}</h2>
          <p>在稿件下面点一下就会出现在这里。</p>
        </div>
      )}

      {items.length > 0 && (
        <div className="video-grid">
          {items.map((item) => (
            <VideoCard key={item.id} video={item} />
          ))}
        </div>
      )}

      {items.length < total && (
        <div className="feed-more">
          <button className="btn" disabled={more} onClick={() => setPage((v) => v + 1)}>
            {more ? "正在读取" : "加载更多"}
          </button>
        </div>
      )}
    </>
  );
}
