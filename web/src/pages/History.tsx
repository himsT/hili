import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { History as HistoryIcon, Play, Trash2, X } from "lucide-react";
import { ApiError, request, type ContinueItem } from "../lib/api";
import { useSession } from "../lib/session";
import { formatDuration } from "../lib/format";
import { useDocumentTitle } from "../lib/title";
import { useToast } from "../components/ui";
import { groupHistoryByDay } from "../lib/history";
import { CardGridSkeleton, LoadError } from "../components/Feedback";

export default function History() {
  useDocumentTitle("观看历史");
  const { current, profileId } = useSession();
  const toast = useToast();
  const [items, setItems] = useState<ContinueItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [more, setMore] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [reloadTick, setReloadTick] = useState(0);
  const [removingId, setRemovingId] = useState<number | null>(null);
  const [clearing, setClearing] = useState(false);
  const token = current?.token;
  const accountUID = current?.account.uid;
  const accountUIDRef = useRef(accountUID ?? 0);
  accountUIDRef.current = accountUID ?? 0;
  const profileRef = useRef(profileId);
  profileRef.current = profileId;
  const removingRef = useRef<number | null>(null);
  const clearingRef = useRef(false);
  const moreRef = useRef(false);
  const sameView = (uid: number, profile: string) =>
    accountUIDRef.current === uid && profileRef.current === profile;

  useEffect(() => {
    setPage(1);
    setItems([]);
    setTotal(0);
    setError("");
    removingRef.current = null;
    clearingRef.current = false;
    moreRef.current = false;
    setMore(false);
    setRemovingId(null);
    setClearing(false);
  }, [accountUID, profileId]);

  useEffect(() => {
    if (!token || !accountUID) return;
    let alive = true;
    if (page === 1) {
      setLoading(true);
    } else {
      moreRef.current = true;
      setMore(true);
    }
    request<{ items: ContinueItem[]; total: number }>(
      `/api/me/history?page=${page}&page_size=24`,
      { token, profileId },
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
        if (page > 1) {
          moreRef.current = false;
          setMore(false);
        }
      });
    return () => {
      alive = false;
    };
  }, [token, accountUID, profileId, page, reloadTick]);

  function loadMore() {
    if (loading || moreRef.current) return;
    moreRef.current = true;
    setMore(true);
    setPage((v) => v + 1);
  }

  async function removeOne(item: ContinueItem) {
    if (!current || removingRef.current !== null) return;
    const uid = current.account.uid;
    const profile = profileId;
    removingRef.current = item.id;
    setRemovingId(item.id);
    try {
      await request(`/api/me/history/${item.id}`, {
        method: "DELETE",
        token: current.token,
        profileId,
      });
      if (!sameView(uid, profile)) return;
      setItems((prev) => prev.filter((row) => row.id !== item.id));
      setTotal((value) => Math.max(0, value - 1));
      toast.show("已从历史移除");
    } catch (err) {
      if (sameView(uid, profile)) {
        toast.showError(err instanceof ApiError ? err.message : "移除失败");
      }
    } finally {
      if (sameView(uid, profile)) {
        removingRef.current = null;
        setRemovingId(null);
      }
    }
  }

  async function clearHistory() {
    if (!current || clearingRef.current) return;
    if (!window.confirm("清空观看历史？继续观看和观看历史里的记录都会被清除。")) return;
    const uid = current.account.uid;
    const profile = profileId;
    clearingRef.current = true;
    setClearing(true);
    try {
      await request("/api/me/history", {
        method: "DELETE",
        token: current.token,
        profileId,
      });
      if (!sameView(uid, profile)) return;
      setItems([]);
      setTotal(0);
      setError("");
      toast.show("观看历史已清空");
    } catch (err) {
      if (sameView(uid, profile)) {
        toast.showError(err instanceof ApiError ? err.message : "清空失败");
      }
    } finally {
      if (sameView(uid, profile)) {
        clearingRef.current = false;
        setClearing(false);
      }
    }
  }

  return (
    <>
      {toast.node}
      <div className="page-head">
        <div>
          <span className="kicker">我的</span>
          <h1>观看历史</h1>
          <p className="sub">{total > 0 ? `${total} 条` : "还没有观看记录"}</p>
        </div>
        <div className="head-meta">
          <button
            type="button"
            className="btn btn-quiet btn-danger"
            onClick={clearHistory}
            disabled={clearing || loading || total === 0}
          >
            <Trash2 size={13} strokeWidth={1.7} />
            {clearing ? "清空中" : "清空历史"}
          </button>
        </div>
      </div>

      {loading && <CardGridSkeleton className="history-grid" />}
      {!loading && error && (
        <LoadError
          title="没能读到观看历史"
          message={error}
          onRetry={() => setReloadTick((v) => v + 1)}
        />
      )}
      {!loading && !error && items.length === 0 && (
        <div className="empty-block">
          <HistoryIcon size={24} strokeWidth={1.5} />
          <h2>还没有观看记录</h2>
          <p>打开一条视频，进度会自动记在这里。</p>
        </div>
      )}

      {items.length > 0 && (
        <div className="history-days">
          {groupHistoryByDay(items).map((group) => (
            <section className="history-day" key={group.key}>
              <div className="history-day-head">
                <span>{group.label}</span>
                <i aria-hidden="true" />
              </div>
              <div className="history-grid">
                {group.items.map((item) => (
                  <div className="history-item" key={item.id}>
                    <Link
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
                    <button
                      type="button"
                      className="history-remove"
                      aria-label={`移除 ${item.title}`}
                      title="从历史移除"
                      disabled={removingId === item.id}
                      onClick={() => removeOne(item)}
                    >
                      <X size={13} strokeWidth={1.8} />
                    </button>
                  </div>
                ))}
              </div>
            </section>
          ))}
        </div>
      )}

      {items.length < total && (
        <div className="feed-more">
          <button className="btn" disabled={more || loading} onClick={loadMore}>
            {more ? "正在读取" : "加载更多"}
          </button>
        </div>
      )}
    </>
  );
}
