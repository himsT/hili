import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { ArrowLeft, Download, RefreshCw, Search, ShieldCheck, Trash2 } from "lucide-react";
import {
  ApiError,
  request,
  type AdminBlocked,
  type AdminComment,
  type AdminUser,
  type AdminVideo,
  type ParseFailure,
  type AdminReport,
} from "../lib/api";
import { useSession } from "../lib/session";
import { useToast } from "../components/ui";
import { InlineError, LoadError, TableSkeleton } from "../components/Feedback";
import { formatCount, formatDate } from "../lib/format";
import { useDocumentTitle } from "../lib/title";
import { handleTabListKeys } from "../lib/tabs";

type Tab = "users" | "videos" | "comments" | "blocked" | "parse" | "reports";

export default function Admin() {
  useDocumentTitle("后台");
  const { current, profileId } = useSession();
  const toast = useToast();
  const [tab, setTab] = useState<Tab>("users");
  const [q, setQ] = useState("");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [loadedKey, setLoadedKey] = useState("");
  const [errorKey, setErrorKey] = useState("");
  const [mutating, setMutating] = useState(false);
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [videos, setVideos] = useState<AdminVideo[]>([]);
  const [comments, setComments] = useState<AdminComment[]>([]);
  const [blocked, setBlocked] = useState<AdminBlocked[]>([]);
  const [blockedTotal, setBlockedTotal] = useState(0);
  const [parseFailures, setParseFailures] = useState<ParseFailure[]>([]);
  const [reports, setReports] = useState<AdminReport[]>([]);
  const [reportStatus, setReportStatus] = useState<"open" | "resolved" | "dismissed">("open");
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [error, setError] = useState("");
  const loadRequest = useRef(0);
  const mutationBusy = useRef(false);
  const selectAllUsersRef = useRef<HTMLInputElement>(null);
  const selectAllVideosRef = useRef<HTMLInputElement>(null);
  const token = current?.token;
  const viewKey = `${tab}|${page}|${query}|${reportStatus}`;

  const load = useCallback(async () => {
    if (!token) return;
    const requestID = ++loadRequest.current;
    setLoading(true);
    setError("");
    setErrorKey("");
    try {
      const params = new URLSearchParams({
        page: String(page),
        page_size: "30",
        q: query,
      });
      if (tab === "users") {
        const data = await request<{ items: AdminUser[]; total: number }>(
          `/api/admin/users?${params}`,
          { token, profileId },
        );
        if (requestID !== loadRequest.current) return;
        setUsers(data.items ?? []);
        setTotal(data.total ?? 0);
        setLoadedKey(viewKey);
      } else if (tab === "videos") {
        const data = await request<{ items: AdminVideo[]; total: number }>(
          `/api/admin/videos?${params}`,
          { token, profileId },
        );
        if (requestID !== loadRequest.current) return;
        setVideos(data.items ?? []);
        setTotal(data.total ?? 0);
        setLoadedKey(viewKey);
      } else if (tab === "comments") {
        const data = await request<{ items: AdminComment[]; total: number }>(
          `/api/admin/comments?${params}`,
          { token, profileId },
        );
        if (requestID !== loadRequest.current) return;
        setComments(data.items ?? []);
        setTotal(data.total ?? 0);
        setLoadedKey(viewKey);
      } else if (tab === "blocked") {
        const data = await request<{ items: AdminBlocked[]; total: number }>(
          "/api/admin/blocked",
          { token, profileId },
        );
        if (requestID !== loadRequest.current) return;
        setBlocked(data.items ?? []);
        setBlockedTotal(data.total ?? 0);
        setLoadedKey(viewKey);
      } else if (tab === "parse") {
        const data = await request<{ items: ParseFailure[] }>(
          "/api/admin/parse-failures",
          { token, profileId },
        );
        if (requestID !== loadRequest.current) return;
        setParseFailures(data.items ?? []);
        setLoadedKey(viewKey);
      } else {
        const data = await request<{ items: AdminReport[] }>(
          `/api/admin/reports?status=${reportStatus}`,
          { token, profileId },
        );
        if (requestID !== loadRequest.current) return;
        setReports(data.items ?? []);
        setLoadedKey(viewKey);
      }
    } catch (err) {
      if (requestID !== loadRequest.current) return;
      setError(err instanceof ApiError ? err.message : "读取后台数据失败");
      setErrorKey(viewKey);
    } finally {
      if (requestID === loadRequest.current) setLoading(false);
    }
  }, [token, profileId, tab, page, query, reportStatus, viewKey]);

  const loadRef = useRef(load);
  loadRef.current = load;

  useEffect(() => {
    load();
  }, [load]);

  useEffect(() => {
    setSelected(new Set());
  }, [tab, page, query]);

  useEffect(() => {
    const adminUid = current?.account.uid;
    const selectable = users.filter((u) => u.uid !== adminUid);
    const pickedUsers = selectable.filter((u) => selected.has(u.uid)).length;
    if (selectAllUsersRef.current) {
      selectAllUsersRef.current.indeterminate =
        pickedUsers > 0 && pickedUsers < selectable.length;
    }
    const pickedVideos = videos.filter((v) => selected.has(v.id)).length;
    if (selectAllVideosRef.current) {
      selectAllVideosRef.current.indeterminate =
        pickedVideos > 0 && pickedVideos < videos.length;
    }
  }, [selected, users, videos, current]);

  if (!current) return null;
  if (!current.account.is_admin) {
    return (
      <div className="empty-page">
        <div>
          <h1>这里不对外开放</h1>
          <p>后台只对管理员可见。</p>
          <Link to="/" className="btn" style={{ marginTop: 16 }}>
            <ArrowLeft size={14} strokeWidth={1.7} />
            回首页
          </Link>
        </div>
      </div>
    );
  }

  const pages = Math.max(1, Math.ceil(total / 30));
  const selectableUsers = users.filter((u) => u.uid !== current.account.uid);
  const tabReady = loadedKey === viewKey;

  function submitSearch(e: FormEvent) {
    e.preventDefault();
    setPage(1);
    setQuery(q.trim());
  }

  function switchTab(next: Tab) {
    setTab(next);
    setPage(1);
    setQ("");
    setQuery("");
    setSelected(new Set());
  }

  async function runMutation(action: () => Promise<void>) {
    if (mutationBusy.current) return;
    mutationBusy.current = true;
    setMutating(true);
    try {
      await action();
    } finally {
      mutationBusy.current = false;
      setMutating(false);
    }
  }

  async function ban(user: AdminUser, disabled: boolean) {
    const action = disabled ? "封禁" : "解封";
    await runMutation(async () => {
      if (!window.confirm(`${action}账号 ${user.username}？`)) return;
      try {
        await request(`/api/admin/users/${user.uid}/${disabled ? "ban" : "unban"}`, {
          method: "POST",
          token: current!.token,
          profileId,
        });
        toast.show(`已${action}`);
        await loadRef.current();
      } catch (err) {
        toast.showError(err instanceof ApiError ? err.message : `${action}失败`);
      }
    });
  }

  async function setVisibility(video: AdminVideo, visibility: AdminVideo["visibility"]) {
    await runMutation(async () => {
      try {
        await request(`/api/admin/videos/${video.id}`, {
          method: "PATCH",
          token: current!.token,
          profileId,
          body: { visibility },
        });
        toast.show(visibility === "public" ? "已恢复公开" : "已隐藏");
        await loadRef.current();
      } catch (err) {
        toast.showError(err instanceof ApiError ? err.message : "操作失败");
      }
    });
  }

  async function bulk(action: "hide" | "restore" | "delete") {
    if (selected.size === 0) return;
    const labels = { hide: "隐藏", restore: "恢复", delete: "删除" };
    await runMutation(async () => {
      if (!window.confirm(`${labels[action]}选中的 ${selected.size} 条稿件？`)) return;
      try {
        const data = await request<{ affected: number }>("/api/admin/videos/bulk", {
          method: "POST",
          token: current!.token,
          profileId,
          body: { ids: [...selected], action },
        });
        toast.show(`已处理 ${data.affected} 条`);
        setSelected(new Set());
        await loadRef.current();
      } catch (err) {
        toast.showError(err instanceof ApiError ? err.message : "批量操作失败");
      }
    });
  }

  async function bulkUsers(action: "ban" | "unban") {
    if (selected.size === 0) return;
    const label = action === "ban" ? "封禁" : "解封";
    await runMutation(async () => {
      if (!window.confirm(`${label}选中的 ${selected.size} 个账号？`)) return;
      try {
        const data = await request<{ affected: number }>("/api/admin/users/bulk", {
          method: "POST",
          token: current!.token,
          profileId,
          body: { uids: [...selected], action },
        });
        toast.show(`已${label} ${data.affected} 个账号`);
        setSelected(new Set());
        await loadRef.current();
      } catch (err) {
        toast.showError(err instanceof ApiError ? err.message : `批量${label}失败`);
      }
    });
  }

  async function deleteComment(comment: AdminComment) {
    await runMutation(async () => {
      if (!window.confirm("删除这条评论？")) return;
      try {
        await request(`/api/admin/comments/${comment.id}`, {
          method: "DELETE",
          token: current!.token,
          profileId,
        });
        toast.show("评论已删除");
        await loadRef.current();
      } catch (err) {
        toast.showError(err instanceof ApiError ? err.message : "删除失败");
      }
    });
  }

  async function resolveReport(id: number, status: "resolved" | "dismissed") {
    if (!current) return;
    await runMutation(async () => {
      try {
        await request(`/api/admin/reports/${id}`, {
          method: "PATCH",
          token: current.token,
          profileId,
          body: { status },
        });
        await loadRef.current();
      } catch (err) {
        toast.showError(err instanceof ApiError ? err.message : "处理失败");
      }
    });
  }

  async function cleanupLogs() {
    if (!current) return;
    await runMutation(async () => {
      if (!window.confirm("清理超过保留天数的审计日志？这个操作不能撤销。")) return;
      try {
        const data = await request<{ deleted: number }>("/api/admin/audit/cleanup", {
          method: "POST",
          token: current.token,
          profileId,
        });
        toast.show(`已清理 ${data.deleted} 条`);
      } catch (err) {
        toast.showError(err instanceof ApiError ? err.message : "清理失败");
      }
    });
  }

  async function exportLogs() {
    if (!current) return;
    await runMutation(async () => {
      try {
        const res = await fetch("/api/admin/audit/export", {
          headers: {
            Authorization: `Bearer ${current.token}`,
            ...(profileId ? { "X-Profile-Id": profileId } : {}),
          },
        });
        if (!res.ok) throw new Error("export failed");
        const blob = await res.blob();
        const url = URL.createObjectURL(blob);
        const link = document.createElement("a");
        link.href = url;
        link.download = `audit-${new Date().toISOString().slice(0, 10)}.csv`;
        link.click();
        URL.revokeObjectURL(url);
      } catch {
        toast.showError("导出失败");
      }
    });
  }

  return (
    <div>
      {toast.node}
      <div className="page-head">
        <div>
          <span className="kicker">后台 / 管理</span>
          <h1>后台</h1>
          <p className="sub">用户、稿件、评论和源站受阻记录。</p>
        </div>
        <div className="head-meta">
          <button className="btn" onClick={exportLogs} disabled={mutating}>
            <Download size={14} strokeWidth={1.7} />
            导出日志
          </button>
          <button className="btn btn-quiet" onClick={cleanupLogs} disabled={mutating}>
            清理日志
          </button>
          <Link to="/admin/settings" className="btn">
            <ShieldCheck size={14} strokeWidth={1.7} />
            全站配置
          </Link>
          <Link to="/" className="btn btn-quiet">
            <ArrowLeft size={14} strokeWidth={1.6} />
            返回站点
          </Link>
        </div>
      </div>

      <div className="admin-toolbar">
        <div className="admin-tabs" role="tablist" aria-label="后台分类" onKeyDown={handleTabListKeys}>
          {(["users", "videos", "comments", "blocked", "parse", "reports"] as Tab[]).map((t) => (
            <button
              key={t}
              role="tab"
              aria-selected={tab === t}
              className="admin-tab"
              data-active={tab === t}
              onClick={() => switchTab(t)}
            >
              {t === "users"
                ? "用户"
                : t === "videos"
                  ? "稿件"
                  : t === "comments"
                    ? "评论"
                    : t === "blocked"
                      ? "受阻"
                      : t === "parse"
                        ? "解析"
                        : "举报"}
            </button>
          ))}
        </div>
        {tab !== "blocked" && tab !== "parse" && tab !== "reports" && (
        <form className="admin-search" onSubmit={submitSearch}>
          <Search size={15} strokeWidth={1.6} />
          <input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={tab === "users" ? "账号名或 UID" : tab === "videos" ? "标题或稿件 ID" : "评论内容"}
            aria-label={tab === "users" ? "搜索用户" : tab === "videos" ? "搜索稿件" : "搜索评论"}
          />
          <button className="btn btn-quiet">搜索</button>
        </form>
        )}
        {tab === "reports" && (
          <div className="admin-tabs report-status" role="tablist" aria-label="举报状态" onKeyDown={handleTabListKeys}>
            {(["open", "resolved", "dismissed"] as const).map((status) => (
              <button
                key={status}
                role="tab"
                aria-selected={reportStatus === status}
                className="admin-tab"
                data-active={reportStatus === status}
                onClick={() => {
                  setReportStatus(status);
                  setPage(1);
                }}
              >
                {status === "open" ? "待处理" : status === "resolved" ? "已处理" : "已忽略"}
              </button>
            ))}
          </div>
        )}
        <button className="btn btn-quiet" onClick={load} disabled={loading}>
          <RefreshCw size={13} strokeWidth={1.7} className={loading ? "spin" : ""} />
          刷新
        </button>
      </div>

      {tabReady && error && <InlineError message={error} onRetry={load} busy={loading} />}

      {tab === "videos" && selected.size > 0 && (
        <div className="bulk-bar">
          <span>已选 {selected.size} 条</span>
          <div>
            <button className="btn btn-quiet" onClick={() => bulk("hide")} disabled={mutating}>
              隐藏
            </button>
            <button className="btn btn-quiet" onClick={() => bulk("restore")} disabled={mutating}>
              恢复
            </button>
            <button className="btn btn-quiet" onClick={() => bulk("delete")} disabled={mutating}>
              删除
            </button>
          </div>
        </div>
      )}

      {tab === "users" && selected.size > 0 && (
        <div className="bulk-bar">
          <span>已选 {selected.size} 个账号</span>
          <div>
            <button className="btn btn-quiet" onClick={() => bulkUsers("ban")} disabled={mutating}>
              封禁
            </button>
            <button className="btn btn-quiet" onClick={() => bulkUsers("unban")} disabled={mutating}>
              解封
            </button>
          </div>
        </div>
      )}

      {!tabReady && (loading || errorKey !== viewKey || !error) && (
        <div className="admin-table-wrap">
          <TableSkeleton rows={7} label="正在读取后台数据" />
        </div>
      )}
      {!tabReady && !loading && errorKey === viewKey && error && (
        <LoadError title="没能读取后台数据" message={error} onRetry={load} />
      )}
      {tabReady && (
        <div className="admin-table-wrap" aria-busy={loading}>
          <div className={loading ? "admin-data is-refreshing" : "admin-data"}>
            {tab === "users" && (
              <table className="admin-table">
                <thead>
                  <tr>
                    <th style={{ width: 30 }}>
                      <input
                        ref={selectAllUsersRef}
                        type="checkbox"
                        aria-label="全选用户"
                        disabled={selectableUsers.length === 0}
                        checked={
                          selectableUsers.length > 0 &&
                          selectableUsers.every((u) => selected.has(u.uid))
                        }
                        onChange={(e) => {
                          setSelected(
                            e.target.checked
                              ? new Set(selectableUsers.map((u) => u.uid))
                              : new Set(),
                          );
                        }}
                      />
                    </th>
                    <th>UID</th>
                    <th>账号</th>
                    <th>邮箱</th>
                    <th>稿件</th>
                    <th>状态</th>
                    <th>注册</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {users.map((u) => (
                    <tr key={u.uid}>
                      <td>
                        <input
                          type="checkbox"
                          aria-label={`选择 ${u.username}`}
                          disabled={u.uid === current.account.uid}
                          checked={selected.has(u.uid)}
                          onChange={(e) => {
                            setSelected((prev) => {
                              const next = new Set(prev);
                              if (e.target.checked) next.add(u.uid);
                              else next.delete(u.uid);
                              return next;
                            });
                          }}
                        />
                      </td>
                      <td className="num">{u.uid}</td>
                      <td>
                        <strong>{u.username}</strong>
                        {u.is_admin && <span className="tag tag-signal" style={{ marginLeft: 6 }}>管理员</span>}
                      </td>
                      <td className="muted">{u.email ?? "--"}</td>
                      <td className="num">{u.video_count}</td>
                      <td>
                        <span className={u.disabled_at ? "tag tag-source" : "tag tag-local"}>
                          {u.disabled_at ? "已封禁" : "正常"}
                        </span>
                      </td>
                      <td className="num">{formatDate(u.created_at)}</td>
                      <td>
                        <button
                          className="btn btn-quiet"
                          disabled={u.uid === current.account.uid || mutating}
                          onClick={() => ban(u, !u.disabled_at)}
                        >
                          {u.disabled_at ? "解封" : "封禁"}
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}

            {tab === "videos" && (
              <table className="admin-table">
                <thead>
                  <tr>
                    <th style={{ width: 30 }}>
                      <input
                        ref={selectAllVideosRef}
                        type="checkbox"
                        aria-label="全选"
                        checked={videos.length > 0 && videos.every((v) => selected.has(v.id))}
                        onChange={(e) => {
                          setSelected(e.target.checked ? new Set(videos.map((v) => v.id)) : new Set());
                        }}
                      />
                    </th>
                    <th>ID</th>
                    <th>标题</th>
                    <th>作者</th>
                    <th>可见性</th>
                    <th>播放</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {videos.map((v) => (
                    <tr key={v.id}>
                      <td>
                        <input
                          type="checkbox"
                          aria-label={`选择 ${v.title}`}
                          checked={selected.has(v.id)}
                          onChange={(e) => {
                            setSelected((prev) => {
                              const next = new Set(prev);
                              if (e.target.checked) next.add(v.id);
                              else next.delete(v.id);
                              return next;
                            });
                          }}
                        />
                      </td>
                      <td className="num">{v.id}</td>
                      <td>
                        <Link to={`/v/${v.id}`} className="admin-video-link">
                          {v.title}
                        </Link>
                      </td>
                      <td className="muted">{v.uploader_name}</td>
                      <td>
                        <span className="tag">{v.visibility}</span>
                      </td>
                      <td className="num">{formatCount(v.views)}</td>
                      <td className="admin-row-actions">
                        <button
                          className="btn btn-quiet"
                          disabled={mutating}
                          onClick={() => setVisibility(v, v.visibility === "public" ? "private" : "public")}
                        >
                          {v.visibility === "public" ? "隐藏" : "恢复"}
                        </button>
                        <button className="btn btn-quiet" disabled={mutating} onClick={() => setVisibility(v, "private")}>
                          私有
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}

            {tab === "comments" && (
              <table className="admin-table">
                <thead>
                  <tr>
                    <th>ID</th>
                    <th>稿件</th>
                    <th>作者</th>
                    <th>内容</th>
                    <th>时间</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {comments.map((c) => (
                    <tr key={c.id}>
                      <td className="num">{c.id}</td>
                      <td>
                        <Link to={`/v/${c.video_id}`} className="admin-video-link">
                          {c.video_title}
                        </Link>
                      </td>
                      <td className="muted">{c.author_name}</td>
                      <td className="admin-comment-cell">{c.content}</td>
                      <td className="num">{formatDate(c.created_at)}</td>
                      <td>
                        <button
                          className="btn btn-quiet btn-danger"
                          disabled={mutating}
                          onClick={() => deleteComment(c)}
                        >
                          <Trash2 size={13} strokeWidth={1.7} />
                          删除
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}

            {tab === "blocked" && (
              <div className="blocked-list">
                <div className="blocked-head">
                  <span>稿件</span>
                  <span>来源</span>
                  <span>受阻次数</span>
                </div>
                {blocked.map((item) => (
                  <div className="blocked-row" key={item.video_id}>
                    <Link to={`/v/${item.video_id}`} className="admin-video-link">
                      {item.title}
                    </Link>
                    <span className="muted">{item.source_platform || "--"}</span>
                    <span className="blocked-count num">{item.blocked}</span>
                    <span
                      className="blocked-bar"
                      aria-hidden="true"
                      style={{
                        width: `${Math.max(2, (item.blocked / Math.max(1, blockedTotal)) * 100)}%`,
                      }}
                    />
                  </div>
                ))}
                {!loading && blocked.length === 0 && (
                  <p className="hint" style={{ padding: "24px 0" }}>
                    还没有受阻记录。
                  </p>
                )}
              </div>
            )}

            {tab === "parse" && (
              <div className="blocked-list">
                <div className="blocked-head">
                  <span>域名</span>
                  <span>错误</span>
                  <span>次数</span>
                </div>
                {parseFailures.map((item) => (
                  <div className="blocked-row" key={`${item.host}-${item.error_code}`}>
                    <span>{item.host}</span>
                    <span className="muted">{item.error_code}</span>
                    <span className="blocked-count num">{item.count}</span>
                  </div>
                ))}
                {!loading && parseFailures.length === 0 && (
                  <p className="hint" style={{ padding: "24px 0" }}>
                    还没有解析失败记录。
                  </p>
                )}
              </div>
            )}

            {tab === "reports" && (
              <div className="report-list">
                {reports.map((item) => (
                  <div className="report-row" key={item.id}>
                    <div className="report-copy">
                      <strong>
                        {item.target_type === "user" ? (
                          <Link to={`/u/${item.target_id}`}>
                            用户 #{item.target_id}
                            {item.target_label ? ` · ${item.target_label}` : ""}
                          </Link>
                        ) : item.target_type === "video" ? (
                          <Link to={`/v/${item.target_id}`}>
                            稿件 #{item.target_id}
                            {item.target_label ? ` · ${item.target_label}` : ""}
                          </Link>
                        ) : item.target_type === "danmaku" ? (
                          item.target_video_id ? (
                            <Link to={`/v/${item.target_video_id}`}>
                              弹幕 #{item.target_id}
                              {item.target_label ? ` · ${item.target_label}` : ""}
                            </Link>
                          ) : (
                            <span>
                              弹幕 #{item.target_id}
                              {item.target_label ? ` · ${item.target_label}` : ""}
                            </span>
                          )
                        ) : item.target_video_id ? (
                          <Link to={`/v/${item.target_video_id}?comment=${item.target_id}`}>
                            评论 #{item.target_id}
                            {item.target_label ? ` · ${item.target_label}` : ""}
                          </Link>
                        ) : (
                          <span>
                            评论 #{item.target_id}
                            {item.target_label ? ` · ${item.target_label}` : ""}
                          </span>
                        )}
                      </strong>
                      <p>{item.reason}</p>
                      <span className="hint">
                        {item.reporter_name} · {formatDate(item.created_at)}
                      </span>
                    </div>
                    <div className="report-actions">
                      <button
                        className="btn btn-quiet"
                        disabled={mutating}
                        onClick={() => resolveReport(item.id, "dismissed")}
                      >
                        忽略
                      </button>
                      <button className="btn" disabled={mutating} onClick={() => resolveReport(item.id, "resolved")}>
                        已处理
                      </button>
                    </div>
                  </div>
                ))}
                {!loading && reports.length === 0 && (
                  <p className="hint" style={{ padding: "24px 0" }}>
                    {reportStatus === "open" ? "没有待处理的举报。" : "没有这一类的举报。"}
                  </p>
                )}
              </div>
            )}

            {!loading &&
              ((tab === "users" && users.length === 0) ||
                (tab === "videos" && videos.length === 0) ||
                (tab === "comments" && comments.length === 0)) && (
                <p className="hint" style={{ padding: "24px 0" }}>
                  没有记录。
                </p>
              )}
          </div>
        </div>
      )}

      {tabReady && tab !== "blocked" && tab !== "parse" && tab !== "reports" && (
        <div className="pagination">
          <span>
            共 {total} 条 · 第 {page} / {pages} 页
          </span>
          <span style={{ display: "flex", gap: 6 }}>
            <button className="btn btn-quiet" disabled={page <= 1 || loading} onClick={() => setPage(page - 1)}>
              上一页
            </button>
            <button className="btn btn-quiet" disabled={page >= pages || loading} onClick={() => setPage(page + 1)}>
              下一页
            </button>
          </span>
        </div>
      )}
    </div>
  );
}
