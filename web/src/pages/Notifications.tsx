import { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Bell, CheckCheck } from "lucide-react";
import { ApiError, request, type AppNotification } from "../lib/api";
import { useSession } from "../lib/session";
import { Avatar, useToast } from "../components/ui";
import { useDocumentTitle } from "../lib/title";
import { refreshUnreadBadges } from "../lib/unread";
import { handleTabListKeys } from "../lib/tabs";
import { formatRelativeTime } from "../lib/time";
import { ListRowsSkeleton, LoadError } from "../components/Feedback";

function actionText(n: AppNotification): string {
  switch (n.kind) {
    case "reply":
      return "回复了你的评论";
    case "comment":
      return "评论了你的稿件";
    case "follow":
      return "关注了你";
    case "like":
      return "赞了你的稿件";
    case "trigger":
      return "触发了你设置的规则";
    case "publish":
      return "发布了定时稿件";
    case "message":
      return "给你发了私信";
    default:
      return "有新动态";
  }
}

export default function Notifications() {
  useDocumentTitle("通知");
  const { current, profileId } = useSession();
  const navigate = useNavigate();
  const toast = useToast();
  const [items, setItems] = useState<AppNotification[]>([]);
  const [unread, setUnread] = useState(0);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [filter, setFilter] = useState<"all" | "unread">("all");
  const [more, setMore] = useState(false);
  const [loading, setLoading] = useState(true);
  const [reloadTick, setReloadTick] = useState(0);
  const [readingAll, setReadingAll] = useState(false);
  const [error, setError] = useState("");
  const readAllRequest = useRef(0);
  const readAllBusy = useRef(false);
  const readingIDs = useRef(new Set<number>());
  const moreRef = useRef(false);
  const accountUIDRef = useRef(current?.account.uid ?? 0);
  accountUIDRef.current = current?.account.uid ?? 0;
  const profileRef = useRef(profileId);
  profileRef.current = profileId;
  const token = current?.token;
  const accountUID = current?.account.uid;

  useEffect(() => {
    setPage(1);
    setItems([]);
    setTotal(0);
    setUnread(0);
    readAllRequest.current += 1;
    readAllBusy.current = false;
    moreRef.current = false;
    setMore(false);
    setReadingAll(false);
  }, [accountUID, profileId]);

  useEffect(() => {
    if (!token) return;
    let alive = true;
    if (page === 1) {
      setLoading(true);
    } else {
      moreRef.current = true;
      setMore(true);
    }
    request<{ items: AppNotification[]; unread: number; total: number }>(
      `/api/notifications?page=${page}&page_size=20${filter === "unread" ? "&unread=1" : ""}`,
      { token, profileId },
    )
      .then((data) => {
        if (!alive) return;
        const batch = data.items ?? [];
        setItems((prev) => (page === 1 ? batch : [...prev, ...batch]));
        setUnread(data.unread ?? 0);
        setTotal(data.total ?? 0);
        setError("");
      })
      .catch((err) => {
        if (alive) setError(err instanceof ApiError ? err.message : "读取通知失败");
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
  }, [token, accountUID, profileId, page, filter, reloadTick]);

  function changeFilter(next: "all" | "unread") {
    if (next === filter) return;
    moreRef.current = false;
    setMore(false);
    setFilter(next);
    setPage(1);
    setItems([]);
    setTotal(0);
    setError("");
  }

  function loadMore() {
    if (loading || moreRef.current) return;
    moreRef.current = true;
    setMore(true);
    setPage((v) => v + 1);
  }

  function openItem(n: AppNotification) {
    if (!current) return;
    const targetAccount = current.account.uid;
    const targetProfile = profileId;
    if (!n.read) {
      // Do not make navigation wait for the read receipt. The badge refreshes
      // when the request resolves and a failure simply leaves it unread.
      if (readingIDs.current.has(n.id)) return;
      readingIDs.current.add(n.id);
      request(`/api/notifications/${n.id}/read`, {
        method: "POST",
        token: current.token,
        profileId,
      })
        .then(() => {
          if (accountUIDRef.current === targetAccount && profileRef.current === targetProfile) {
            setItems((prev) => prev.map((item) => (item.id === n.id ? { ...item, read: true } : item)));
            setUnread((v) => Math.max(0, v - 1));
          }
          refreshUnreadBadges();
        })
        .catch(() => undefined)
        .finally(() => {
          readingIDs.current.delete(n.id);
        });
    }
    if (n.kind === "message") {
      navigate(`/messages/${n.actor.uid}`);
    } else if (n.video) {
      const anchor = n.comment_id ? `?comment=${n.comment_id}` : "";
      navigate(`/v/${n.video.id}${anchor}`);
    } else {
      navigate(`/u/${n.actor.uid}`);
    }
  }

  async function readAll() {
    if (!current || unread === 0 || readingAll || readAllBusy.current) return;
    const targetAccount = current.account.uid;
    const targetProfile = profileId;
    const requestID = ++readAllRequest.current;
    readAllBusy.current = true;
    setReadingAll(true);
    try {
      await request("/api/notifications/read-all", {
        method: "POST",
        token: current.token,
        profileId,
      });
      if (
        requestID !== readAllRequest.current ||
        accountUIDRef.current !== targetAccount ||
        profileRef.current !== targetProfile
      ) {
        return;
      }
      if (filter === "unread") {
        setItems([]);
        setTotal(0);
      } else {
        setItems((prev) => prev.map((item) => ({ ...item, read: true })));
      }
      setUnread(0);
      refreshUnreadBadges();
    } catch (err) {
      if (requestID === readAllRequest.current) {
        toast.showError(err instanceof ApiError ? err.message : "全部标为已读失败");
      }
    } finally {
      if (requestID === readAllRequest.current) {
        readAllBusy.current = false;
        setReadingAll(false);
      }
    }
  }

  return (
    <>
      {toast.node}
      <div className="page-head">
        <div>
          <span className="kicker">通知</span>
          <h1>通知</h1>
          <p className="sub">{unread > 0 ? `${unread} 条未读` : "没有未读"}</p>
        </div>
        <div className="head-meta">
          <div className="rank-switch" role="tablist" aria-label="通知筛选" onKeyDown={handleTabListKeys}>
            <button
              role="tab"
              aria-selected={filter === "all"}
              data-active={filter === "all"}
              onClick={() => changeFilter("all")}
            >
              全部
            </button>
            <button
              role="tab"
              aria-selected={filter === "unread"}
              data-active={filter === "unread"}
              onClick={() => changeFilter("unread")}
            >
              未读
            </button>
          </div>
          <button className="btn btn-quiet" onClick={readAll} disabled={unread === 0 || readingAll}>
            <CheckCheck size={14} strokeWidth={1.7} />
            {readingAll ? "处理中" : "全部已读"}
          </button>
        </div>
      </div>

      {loading && <ListRowsSkeleton />}
      {!loading && error && (
        <LoadError
          title="没能读到通知"
          message={error}
          onRetry={() => setReloadTick((v) => v + 1)}
        />
      )}
      {!loading && !error && items.length === 0 && (
        <div className="empty-block">
          <Bell size={24} strokeWidth={1.5} />
          <h2>{filter === "unread" ? "没有未读通知" : "还没有通知"}</h2>
          <p>{filter === "unread" ? "有新动态时会出现在这里。" : "有人回复、评论、关注或点赞时会出现在这里。"}</p>
        </div>
      )}

      <div className="notice-list">
        {items.map((n) => (
          <button
            key={n.id}
            type="button"
            className="notice-row"
            data-unread={!n.read}
            onClick={() => openItem(n)}
          >
            <Avatar name={n.actor.username} size={30} />
            <span className="notice-copy">
              <span>
                <strong>{n.actor.username}</strong> {actionText(n)}
              </span>
              {n.video && <span className="notice-video">{n.video.title}</span>}
            </span>
            <time dateTime={n.created_at} title={new Date(n.created_at).toLocaleString("zh-CN")}>
              {formatRelativeTime(n.created_at)}
            </time>
            {!n.read && <i className="notice-dot" aria-label="未读" />}
          </button>
        ))}
      </div>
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
