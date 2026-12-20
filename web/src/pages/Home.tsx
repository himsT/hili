import { useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { Play } from "lucide-react";
import { ApiError, request, type ContinueItem, type FeedVideo, type TagCount } from "../lib/api";
import { useSession } from "../lib/session";
import { VideoCard } from "../components/VideoCard";
import { CardGridSkeleton, LoadError } from "../components/Feedback";
import { formatDuration } from "../lib/format";
import { useDocumentTitle } from "../lib/title";
import { handleTabListKeys } from "../lib/tabs";

export default function Home() {
  const { current, profileId } = useSession();
  const [params, setParams] = useSearchParams();
  const q = params.get("q")?.trim() ?? "";
  const type = params.get("type") ?? "";
  const tag = params.get("tag")?.trim() ?? "";
  const popular = current
    ? (current.account.global_settings ?? {}).personalized_feed === false
    : false;
  const feedTitle = q ? "搜索结果" : tag ? `标签 #${tag}` : popular ? "热门" : current ? "为你推荐" : "最新发布";
  useDocumentTitle(q ? `搜索：${q}` : type === "text" ? "文字稿" : type === "image_text" ? "图文稿" : "首页");
  const [items, setItems] = useState<FeedVideo[]>([]);
  const [tags, setTags] = useState<TagCount[]>([]);
  const [continueItems, setContinueItems] = useState<ContinueItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [offset, setOffset] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [reloadTick, setReloadTick] = useState(0);
  const loadMoreRef = useRef(false);

  useEffect(() => {
    loadMoreRef.current = false;
    setLoadingMore(false);
    setOffset(0);
    setItems([]);
    setContinueItems([]);
    setHasMore(false);
  }, [q, type, tag, current, profileId]);

  useEffect(() => {
    let alive = true;
    request<{ items: TagCount[] }>("/api/tags?limit=12")
      .then((data) => {
        if (alive) setTags(data.items ?? []);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, []);

  useEffect(() => {
    let alive = true;
    const first = offset === 0;
    if (first) {
      loadMoreRef.current = false;
      setLoading(true);
    } else {
      loadMoreRef.current = true;
      setLoadingMore(true);
    }
    const includeContinue = Boolean(current) && offset === 0 && !q && !type && !tag;
    const url = `/api/videos?limit=24&offset=${offset}${q ? `&q=${encodeURIComponent(q)}` : ""}${type ? `&type=${type}` : ""}${tag ? `&tag=${encodeURIComponent(tag)}` : ""}${includeContinue ? "&include=continue" : ""}`;
    request<{ items: FeedVideo[]; continue?: ContinueItem[] }>(
      url,
      current ? { token: current.token, profileId } : {},
    )
      .then((data) => {
        if (!alive) return;
        const batch = data.items ?? [];
        setItems((prev) => (first ? batch : [...prev, ...batch]));
        if (includeContinue) setContinueItems(data.continue ?? []);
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
        else {
          loadMoreRef.current = false;
          setLoadingMore(false);
        }
      });
    return () => {
      alive = false;
    };
  }, [q, type, tag, current, profileId, offset, reloadTick]);

  function loadMore() {
    if (loading || loadingMore || loadMoreRef.current) return;
    loadMoreRef.current = true;
    setLoadingMore(true);
    setOffset((v) => v + 24);
  }

  return (
    <div className="feed-page">
      {!q && !type && continueItems.length > 0 && (
        <section className="continue-section">
          <div className="continue-head">
            <h2>继续观看</h2>
          </div>
          <div className="continue-row">
            {continueItems.map((item, index) => (
              <Link
                key={item.id}
                to={`/v/${item.id}?t=${Math.floor(item.position_seconds)}`}
                className="continue-card"
              >
                <div className="continue-thumb">
                  {item.cover_url ? (
                    <img
                      src={item.cover_url}
                      alt=""
                      loading={index === 0 ? "eager" : "lazy"}
                      fetchPriority={index === 0 ? "high" : undefined}
                      decoding="async"
                      referrerPolicy="no-referrer"
                    />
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
        <div className="feed-filters">
          <div className="chips" role="tablist" aria-label="稿件类型" onKeyDown={handleTabListKeys}>
          {[
            ["", "全部"],
            ["video", "视频"],
            ["text", "文字"],
            ["image_text", "图文"],
          ].map(([value, label]) => (
            <button
              key={value || "all"}
              role="tab"
              aria-selected={type === value}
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
          {tags.length > 0 && (
            <div className="chips tag-chips" aria-label="热门标签">
              {tags.map((item) => (
                <button
                  key={item.tag}
                  type="button"
                  className="chip"
                  data-active={tag === item.tag}
                  onClick={() => {
                    const next = new URLSearchParams(params);
                    if (tag === item.tag) next.delete("tag");
                    else next.set("tag", item.tag);
                    setParams(next, { replace: true });
                  }}
                >
                  #{item.tag}
                </button>
              ))}
            </div>
          )}
        </div>
        <h1 className="feed-title">{feedTitle}</h1>
        <div className="feed-right">
          {q && (
            <span className="feed-query">
              “{q}” 的搜索结果
              <Link
                to={(() => {
                  const next = new URLSearchParams();
                  if (type) next.set("type", type);
                  if (tag) next.set("tag", tag);
                  const qs = next.toString();
                  return qs ? `/?${qs}` : "/";
                })()}
              >
                清除
              </Link>
            </span>
          )}
          <span className="feed-count">{loading ? "正在读取" : `${items.length} 条`}</span>
        </div>
      </div>

      {loading ? (
        <CardGridSkeleton />
      ) : error ? (
        <LoadError
          title="没能读到稿件"
          message={error}
          onRetry={() => setReloadTick((v) => v + 1)}
        />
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
            {items.map((v, index) => (
              <VideoCard key={v.id} video={v} priority={index < 4} />
            ))}
          </div>
          {hasMore && (
            <div className="feed-more">
              <button
                className="btn"
                disabled={loadingMore}
                onClick={loadMore}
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
