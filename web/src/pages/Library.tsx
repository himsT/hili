import { useEffect, useRef, useState } from "react";
import { Search, Star, ThumbsUp, X } from "lucide-react";
import { Link, useSearchParams } from "react-router-dom";
import { ApiError, request, type InteractionGroup, type LibraryItem } from "../lib/api";
import { useSession } from "../lib/session";
import { useDocumentTitle } from "../lib/title";
import { VideoCard } from "../components/VideoCard";
import { CardGridSkeleton, LoadError } from "../components/Feedback";
import { useToast } from "../components/ui";
import { handleTabListKeys } from "../lib/tabs";

type Kind = "favorite" | "like";

export default function Library() {
  const { current, profileId } = useSession();
  const toast = useToast();
  const [params, setParams] = useSearchParams();
  const kind: Kind = params.get("kind") === "like" ? "like" : "favorite";
  const rawGroup = params.get("group") ?? "all";
  const urlGroup = rawGroup === "none" || /^\d+$/.test(rawGroup) ? rawGroup : "all";
  const urlQ = (params.get("q") ?? "").trim();
  useDocumentTitle(kind === "favorite" ? "收藏" : "点赞");
  const [items, setItems] = useState<LibraryItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [more, setMore] = useState(false);
  const [error, setError] = useState("");
  const [actionError, setActionError] = useState("");
  const [assigningIds, setAssigningIds] = useState<Set<number>>(new Set());
  const [groups, setGroups] = useState<InteractionGroup[]>([]);
  const [groupFilter, setGroupFilter] = useState(urlGroup);
  const [query, setQuery] = useState(urlQ);
  const [appliedQuery, setAppliedQuery] = useState(urlQ);
  const [reloadTick, setReloadTick] = useState(0);
  const groupsRequest = useRef(0);
  const moreRef = useRef(false);
  const assignSeq = useRef(new Map<number, number>());
  const assignPending = useRef(new Set<number>());
  const token = current?.token;
  const viewKey = current
    ? `${current.account.uid}:${current.token}:${profileId}:${kind}:${groupFilter}:${appliedQuery}`
    : "";
  const viewRef = useRef(viewKey);
  viewRef.current = viewKey;
  const accountKeyRef = useRef(`${current?.account.uid ?? 0}:${profileId}`);

  function updateParams(mutate: (next: URLSearchParams) => void, replace = true) {
    setParams((prev) => {
      const next = new URLSearchParams(prev);
      mutate(next);
      return next;
    }, { replace });
  }

  function setKind(next: Kind) {
    updateParams((nextParams) => {
      if (next === "like") nextParams.set("kind", "like");
      else nextParams.delete("kind");
    }, false);
  }

  function selectGroup(next: string) {
    setGroupFilter(next);
    updateParams((nextParams) => {
      if (next === "all") nextParams.delete("group");
      else nextParams.set("group", next);
    });
  }

  useEffect(() => {
    setAppliedQuery(urlQ);
    setQuery((prev) => (prev.trim() === urlQ ? prev : urlQ));
  }, [urlQ]);

  useEffect(() => {
    setGroupFilter(urlGroup);
  }, [urlGroup]);

  useEffect(() => {
    const trimmed = query.trim();
    if (trimmed === appliedQuery) return;
    const timer = window.setTimeout(() => {
      setAppliedQuery(trimmed);
      updateParams((next) => {
        if (trimmed) next.set("q", trimmed);
        else next.delete("q");
      });
    }, 220);
    return () => window.clearTimeout(timer);
  }, [query, appliedQuery]);

  useEffect(() => {
    const key = `${current?.account.uid ?? 0}:${profileId}`;
    if (accountKeyRef.current === key) return;
    accountKeyRef.current = key;
    setGroupFilter("all");
    setQuery("");
    setAppliedQuery("");
    updateParams((next) => {
      next.delete("q");
      next.delete("group");
    });
  }, [current?.account.uid, profileId]);

  useEffect(() => {
    moreRef.current = false;
    setMore(false);
    setPage(1);
    setItems([]);
    setTotal(0);
    setActionError("");
  }, [kind, groupFilter, appliedQuery, current?.account.uid, profileId]);

  useEffect(() => {
    if (!token || kind !== "favorite") {
      groupsRequest.current += 1;
      setGroups([]);
      return;
    }
    loadGroups();
  }, [token, profileId, kind]);

  async function loadGroups() {
    if (!token) return;
    const requestID = ++groupsRequest.current;
    try {
      const data = await request<{ items: InteractionGroup[] }>(
        "/api/me/groups?type=favorite",
        { token, profileId },
      );
      if (requestID !== groupsRequest.current) return;
      setGroups(data.items ?? []);
    } catch {
      // filtering still works without the chips
    }
  }

  useEffect(() => {
    if (!token) return;
    let alive = true;
    if (page === 1) {
      setLoading(true);
    } else {
      moreRef.current = true;
      setMore(true);
    }
    const search = appliedQuery ? `&q=${encodeURIComponent(appliedQuery)}` : "";
    request<{ items: LibraryItem[]; total: number }>(
      `/api/me/library?kind=${kind}&group=${kind === "favorite" ? groupFilter : "all"}&page=${page}&page_size=24${search}`,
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
        if (alive) setError(err instanceof ApiError ? err.message : "读取失败");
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
  }, [kind, page, groupFilter, appliedQuery, token, profileId, reloadTick]);

  function clearSearch() {
    setQuery("");
    setAppliedQuery("");
    updateParams((next) => next.delete("q"));
  }

  function loadMore() {
    if (loading || moreRef.current) return;
    moreRef.current = true;
    setMore(true);
    setPage((v) => v + 1);
  }

  async function assignGroup(item: LibraryItem, value: string) {
    if (!current || assignPending.current.has(item.id)) return;
    const requestView = viewRef.current;
    const seq = (assignSeq.current.get(item.id) ?? 0) + 1;
    assignSeq.current.set(item.id, seq);
    assignPending.current.add(item.id);
    setAssigningIds((prev) => new Set(prev).add(item.id));
    setActionError("");
    try {
      await request(`/api/me/library/${item.id}/group`, {
        method: "POST",
        token: current.token,
        profileId,
        body: { group_id: value ? Number(value) : null },
      });
      if (assignSeq.current.get(item.id) !== seq) return;
      if (viewRef.current !== requestView) return;
      const nextGroup = value ? Number(value) : null;
      const staysInFilter =
        groupFilter === "all" ||
        (groupFilter === "none" ? nextGroup === null : String(nextGroup) === groupFilter);
      if (staysInFilter) {
        setItems((prev) =>
          prev.map((row) => (row.id === item.id ? { ...row, group_id: nextGroup } : row)),
        );
      } else {
        // Remove immediately, then reload page 1 from the server so a partial
        // last page does not leave a missing item behind the load-more button.
        setItems((prev) => prev.filter((row) => row.id !== item.id));
        setTotal((v) => Math.max(0, v - 1));
        setPage(1);
        setReloadTick((v) => v + 1);
      }
      toast.show(nextGroup === null ? "已移出分组" : "已移动到新分组");
      await loadGroups();
    } catch {
      if (assignSeq.current.get(item.id) !== seq) return;
      if (viewRef.current !== requestView) return;
      setActionError("移动分组失败，请重试");
    } finally {
      assignPending.current.delete(item.id);
      setAssigningIds((prev) => {
        if (!prev.has(item.id)) return prev;
        const next = new Set(prev);
        next.delete(item.id);
        return next;
      });
    }
  }

  return (
    <>
      {toast.node}
      <div className="page-head">
        <div>
          <span className="kicker">我的</span>
          <h1>{kind === "favorite" ? "收藏" : "点赞"}</h1>
          <p className="sub">
            {appliedQuery
              ? total > 0
                ? `${total} 条匹配`
                : "没有匹配内容"
              : total > 0
                ? `${total} 条`
                : "还没有内容"}
          </p>
        </div>
        <div className="head-meta">
          <div className="rank-switch" role="tablist" aria-label="列表" onKeyDown={handleTabListKeys}>
            <button
              role="tab"
              aria-selected={kind === "favorite"}
              data-active={kind === "favorite"}
              onClick={() => setKind("favorite")}
            >
              <Star size={12} strokeWidth={1.8} />
              收藏
            </button>
            <button
              role="tab"
              aria-selected={kind === "like"}
              data-active={kind === "like"}
              onClick={() => setKind("like")}
            >
              <ThumbsUp size={12} strokeWidth={1.8} />
              点赞
            </button>
          </div>
        </div>
      </div>

      <div className="library-tools">
        <label className="search library-search">
          <Search size={15} strokeWidth={1.8} />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Escape" && query) {
                e.preventDefault();
                clearSearch();
              }
            }}
            placeholder="搜索标题、作者或简介"
            aria-label={kind === "favorite" ? "搜索收藏" : "搜索点赞"}
            autoComplete="off"
          />
          {query && (
            <button type="button" className="library-search-clear" onClick={clearSearch} aria-label="清空搜索">
              <X size={14} strokeWidth={1.8} />
            </button>
          )}
        </label>
      </div>

      {kind === "favorite" && (
        <div className="group-bar">
          <button data-active={groupFilter === "all"} onClick={() => selectGroup("all")}>
            全部
          </button>
          <button data-active={groupFilter === "none"} onClick={() => selectGroup("none")}>
            未分组
          </button>
          {groups.map((group) => (
            <button
              key={group.id}
              data-active={groupFilter === String(group.id)}
              onClick={() => selectGroup(String(group.id))}
            >
              {group.name}
              <span>{group.count}</span>
            </button>
          ))}
          <Link to="/settings#groups" className="group-manage">
            管理分组
          </Link>
        </div>
      )}

      {actionError && (
        <p className="error-text" role="alert">
          {actionError}
        </p>
      )}
      {loading && <CardGridSkeleton />}
      {!loading && error && (
        <LoadError
          title="没能读到内容"
          message={error}
          onRetry={() => setReloadTick((v) => v + 1)}
        />
      )}
      {!loading && !error && items.length === 0 && (
        <div className="empty-block">
          {appliedQuery ? (
            <Search size={24} strokeWidth={1.5} />
          ) : kind === "favorite" ? (
            <Star size={24} strokeWidth={1.5} />
          ) : (
            <ThumbsUp size={24} strokeWidth={1.5} />
          )}
          <h2>
            {appliedQuery
              ? `没有找到匹配的${kind === "favorite" ? "收藏" : "点赞"}`
              : kind === "favorite"
                ? "还没有收藏"
                : "还没有点赞"}
          </h2>
          {appliedQuery ? (
            <>
              <p>标题、作者或简介里没有包含“{appliedQuery}”的内容。</p>
              <button className="btn" onClick={clearSearch}>
                清除关键词
              </button>
            </>
          ) : (
            <p>在稿件下面点一下就会出现在这里。</p>
          )}
        </div>
      )}

      {items.length > 0 && (
        <div className="video-grid">
          {items.map((item, index) => (
            <div className="library-card" key={item.id}>
              <VideoCard video={item} priority={index < 4} />
              {kind === "favorite" && (
                <select
                  className="group-select"
                  value={item.group_id ?? ""}
                  disabled={assigningIds.has(item.id)}
                  onChange={(e) => assignGroup(item, e.target.value)}
                  aria-label={`${item.title} 的分组`}
                >
                  <option value="">未分组</option>
                  {groups.map((group) => (
                    <option key={group.id} value={group.id}>
                      {group.name}
                    </option>
                  ))}
                </select>
              )}
            </div>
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
