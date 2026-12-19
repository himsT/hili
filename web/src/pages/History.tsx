import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { History as HistoryIcon, Play } from "lucide-react";
import { ApiError, request, type ContinueItem } from "../lib/api";
import { useSession } from "../lib/session";
import { formatDuration } from "../lib/format";
import { useDocumentTitle } from "../lib/title";

export default function History() {
  useDocumentTitle("观看历史");
  const { current, profileId } = useSession();
  const [items, setItems] = useState<ContinueItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [more, setMore] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    setPage(1);
    setItems([]);
    setTotal(0);
    setError("");
  }, [current?.account.uid, profileId]);

  useEffect(() => {
    if (!current) return;
    let alive = true;
    if (page === 1) setLoading(true);
    else setMore(true);
    request<{ items: ContinueItem[]; total: number }>(
      `/api/me/history?page=${page}&page_size=24`,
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
        if (alive) setError(err instanceof ApiError ? err.message : "读取历史失败");
      })
      .finally(() => {
        if (!alive) return;
        setLoading(false);
        setMore(false);
      });
    return () => {
      alive = false;
    };
  }, [current, profileId, page]);

  return (
    <>
      <div className="page-head">
        <div>
          <span className="kicker">我的</span>
          <h1>观看历史</h1>
          <p className="sub">{total > 0 ? `${total} 条` : "还没有观看记录"}</p>
        </div>
      </div>

      {loading && <p className="hint">正在读取</p>}
      {!loading && error && <p className="error-text">{error}</p>}
      {!loading && !error && items.length === 0 && (
        <div className="empty-block">
          <HistoryIcon size={24} strokeWidth={1.5} />
          <h2>还没有观看记录</h2>
          <p>打开一条视频，进度会自动记在这里。</p>
        </div>
      )}

      {items.length > 0 && (
        <div className="history-grid">
          {items.map((item) => (
            <Link
              key={item.id}
              to={`/v/${item.id}?t=${Math.floor(item.position_seconds)}`}
              className="history-card"
            >
              <div className="history-thumb">
                {item.cover_url ? (
                  <img src={item.cover_url} alt="" loading="lazy" decoding="async" referrerPolicy="no-referrer" />
                ) : (
                  <Play size={18} strokeWidth={1.4} />
                )}
                <span className="history-progress">
                  <i style={{ width: `${Math.min(100, Math.max(0, item.progress * 100))}%` }} />
                </span>
              </div>
              <strong>{item.title}</strong>
              <span>
                看到 {formatDuration(item.position_seconds)}
                {item.author_name ? ` · ${item.author_name}` : ""}
              </span>
            </Link>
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
