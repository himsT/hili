import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { Play } from "lucide-react";
import { ApiError, request, type ContinueItem, type FeedVideo } from "../lib/api";
import { useSession } from "../lib/session";
import { VideoCard } from "../components/VideoCard";
import { formatDuration } from "../lib/format";

export default function Home() {
  const { current, profileId } = useSession();
  const [params, setParams] = useSearchParams();
  const q = params.get("q")?.trim() ?? "";
  const type = params.get("type") ?? "";
  const popular = current
    ? (current.account.global_settings ?? {}).personalized_feed === false
    : false;
  const [items, setItems] = useState<FeedVideo[]>([]);
  const [continueItems, setContinueItems] = useState<ContinueItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [feedVersion, setFeedVersion] = useState(0);
  const [note, setNote] = useState("");
  const [offset, setOffset] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);

  useEffect(() => {
    setOffset(0);
    setItems([]);
    setHasMore(false);
  }, [q, type, current, profileId, feedVersion]);

  useEffect(() => {
    let alive = true;
    const first = offset === 0;
    if (first) setLoading(true);
    else setLoadingMore(true);
    const url = `/api/videos?limit=24&offset=${offset}${q ? `&q=${encodeURIComponent(q)}` : ""}${type ? `&type=${type}` : ""}`;
    request<{ items: FeedVideo[] }>(url, current ? { token: current.token, profileId } : {})
      .then((data) => {
        if (!alive) return;
        const batch = data.items ?? [];
        setItems((prev) => (first ? batch : [...prev, ...batch]));
        setHasMore(batch.length === 24);
        setError("");
      })
      .catch((err) => {
        if (!alive) return;
        setError(err instanceof ApiError ? err.message : "读取稿件失败");
        setHasMore(false);
      })
      .finally(() => {
        if (!alive) return;
        if (first) setLoading(false);
        else setLoadingMore(false);
      });
    return () => {
      alive = false;
    };
  }, [q, type, current, profileId, feedVersion, offset]);

  useEffect(() => {
    if (!current) return;
    let alive = true;
    request<{ items: ContinueItem[] }>("/api/me/continue?limit=8", {
      token: current.token,
      profileId,
    })
      .then((data) => {
        if (alive) setContinueItems(data.items ?? []);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [current, profileId]);

  async function notInterested(id: number) {
    if (!current) return;
    try {
      await request(`/api/videos/${id}/not-interested`, {
        method: "POST",
        token: current.token,
        profileId,
      });
      setNote("已减少这类内容的推送");
      setFeedVersion((v) => v + 1);
    } catch {
      // leave the card in place so the action can be retried
    }
  }

  useEffect(() => {
    if (!note) return;
    const timer = window.setTimeout(() => setNote(""), 2400);
    return () => window.clearTimeout(timer);
  }, [note]);

  return (
    <div className="feed-page">
      {!q && !type && continueItems.length > 0 && (
        <section className="continue-section">
          <div className="continue-head">
            <h2>继续观看</h2>
          </div>
          <div className="continue-row">
            {continueItems.map((item) => (
              <Link
                key={item.id}
                to={`/v/${item.id}?t=${Math.floor(item.position_seconds)}`}
                className="continue-card"
              >
                <div className="continue-thumb">
                  {item.cover_url ? (
                    <img src={item.cover_url} alt="" loading="lazy" decoding="async" referrerPolicy="no-referrer" />
                  ) : (
                    <Play size={18} strokeWidth={1.4} />
                  )}
                  {item.cover_url && (
                    <span className="continue-play">
                      <Play size={15} strokeWidth={1.7} />
                    </span>
                  )}
                  <span className="continue-progress">
                    <i style={{ width: `${Math.min(100, Math.max(0, item.progress * 100))}%` }} />
                  </span>
                </div>
                <strong>{item.title}</strong>
                <span>看到 {formatDuration(item.position_seconds)}</span>
              </Link>
            ))}
          </div>
        </section>
      )}

      <div className="feed-bar">
        <div className="chips" role="tablist" aria-label="稿件类型">
          {[
            ["", "全部"],
            ["video", "视频"],
            ["text", "文字"],
            ["image_text", "图文"],
          ].map(([value, label]) => (
            <button
              key={value || "all"}
              className="chip"
              data-active={type === value}
              onClick={() => {
                const next = new URLSearchParams(params);
                if (value) next.set("type", value);
                else next.delete("type");
                setParams(next, { replace: true });
              }}
            >
              {label}
            </button>
          ))}
        </div>
        <h2 className="feed-title">{q ? "搜索结果" : popular ? "热门" : "最新发布"}</h2>
        {note && <span className="feed-note">{note}</span>}
        <div className="feed-right">
          {q && (
            <span className="feed-query">
              “{q}” 的搜索结果
              <Link to="/">清除</Link>
            </span>
          )}
          <span className="feed-count">{loading ? "正在读取" : `${items.length} 条`}</span>
        </div>
      </div>

      {loading ? (
        <div className="video-grid">
          {[0, 1, 2, 3].map((i) => (
            <div className="video-card skeleton" key={i}>
              <div className="thumb" />
              <div className="sk-title">
                <span />
                <span />
              </div>
              <div className="sk-meta" />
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
          {q && <p>换个关键词试试。</p>}
          {current && (
            <Link to="/publish" className="btn btn-primary">
              发布第一条稿件
            </Link>
          )}
        </div>
      ) : (
        <>
          <div className="video-grid">
            {items.map((v) => (
              <VideoCard
                key={v.id}
                video={v}
                onNotInterested={current ? notInterested : undefined}
              />
            ))}
          </div>
          {hasMore && (
            <div className="feed-more">
              <button
                className="btn"
                disabled={loadingMore}
                onClick={() => setOffset((v) => v + 24)}
              >
                {loadingMore ? "正在读取" : "加载更多"}
              </button>
            </div>
          )}
        </>
      )}
    </div>
  );
}
