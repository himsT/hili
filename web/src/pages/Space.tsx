import { useEffect, useState, type CSSProperties } from "react";
import { Link, useParams } from "react-router-dom";
import { Flag, MapPin, Pencil, UserCheck, UserPlus, UserX } from "lucide-react";
import {
  ApiError,
  request,
  type Account,
  type FeedVideo,
  type FollowUser,
  type InteractionGroup,
  type UserSpace,
} from "../lib/api";
import { useSession } from "../lib/session";
import { VideoCard } from "../components/VideoCard";
import { ReportDialog } from "../components/ReportDialog";
import { formatDate } from "../lib/format";

function background(value: unknown): CSSProperties | undefined {
  if (typeof value !== "string" || value.trim() === "") return undefined;
  const v = value.trim();
  if (v.startsWith("http://") || v.startsWith("https://")) {
    return {
      backgroundImage: `url("${v.replace(/"/g, "%22")}")`,
      backgroundSize: "cover",
      backgroundPosition: "center",
    };
  }
  return { background: v };
}

export default function Space() {
  const { uid } = useParams();
  const { current, profileId, setAccount } = useSession();
  const [space, setSpace] = useState<UserSpace | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [avatarFailed, setAvatarFailed] = useState(false);
  const [following, setFollowing] = useState(false);
  const [followers, setFollowers] = useState(0);
  const [followBusy, setFollowBusy] = useState(false);
  const [tab, setTab] = useState<"posts" | "following" | "followers">("posts");
  const [followList, setFollowList] = useState<FollowUser[]>([]);
  const [followTotal, setFollowTotal] = useState(0);
  const [listLoading, setListLoading] = useState(false);
  const [followPage, setFollowPage] = useState(1);
  const [rowBusy, setRowBusy] = useState<number | null>(null);
  const [view, setView] = useState<"default" | "custom">("default");
  const [followGroups, setFollowGroups] = useState<InteractionGroup[]>([]);
  const [groupAssignments, setGroupAssignments] = useState<Record<number, number>>({});
  const [postItems, setPostItems] = useState<FeedVideo[]>([]);
  const [postSort, setPostSort] = useState<"latest" | "views">("latest");
  const [postPage, setPostPage] = useState(1);
  const [postMore, setPostMore] = useState(false);
  const [blocked, setBlocked] = useState(false);
  const [reportOpen, setReportOpen] = useState(false);

  useEffect(() => {
    setFollowing(space?.is_following ?? false);
    setFollowers(space?.followers ?? 0);
  }, [space?.is_following, space?.followers]);

  useEffect(() => {
    setTab("posts");
    setBlocked(false);
  }, [uid]);

  useEffect(() => {
    const users = Array.isArray((current?.account.global_settings ?? {}).blacklist_users)
      ? ((current?.account.global_settings ?? {}).blacklist_users as string[])
      : [];
    setBlocked(Boolean(space && users.includes(space.user.username)));
  }, [current, space?.user.username]);

  const customCss = space
    ? String((space.user.space_settings as Record<string, unknown>).custom_css ?? "").trim()
    : "";
  const hasCustomSpace = customCss !== "" || Boolean(space?.has_custom_space);

  useEffect(() => {
    setView(hasCustomSpace ? "custom" : "default");
  }, [uid, hasCustomSpace]);

  useEffect(() => {
    if (!current || !space || current.account.uid !== space.user.uid) {
      setFollowGroups([]);
      setGroupAssignments({});
      return;
    }
    let alive = true;
    Promise.all([
      request<{ items: InteractionGroup[] }>("/api/me/groups?type=follow", {
        token: current.token,
        profileId,
      }),
      request<{ items: { uid: number; group_id: number }[] }>("/api/me/follow-groups", {
        token: current.token,
        profileId,
      }),
    ])
      .then(([groupData, assignmentData]) => {
        if (!alive) return;
        setFollowGroups(groupData.items ?? []);
        const map: Record<number, number> = {};
        for (const item of assignmentData.items ?? []) map[item.uid] = item.group_id;
        setGroupAssignments(map);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [current, profileId, space?.user.uid]);

  useEffect(() => {
    if (tab === "posts") return;
    let alive = true;
    setListLoading(true);
    request<{ items: FollowUser[]; total: number }>(
      `/api/users/${uid}/${tab}?page=1&page_size=30`,
      current ? { token: current.token, profileId } : {},
    )
      .then((data) => {
        if (!alive) return;
        setFollowList(data.items ?? []);
        setFollowTotal(data.total ?? 0);
        setFollowPage(1);
      })
      .catch(() => {
        if (alive) setFollowList([]);
      })
      .finally(() => {
        if (alive) setListLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [tab, uid, current, profileId]);

  useEffect(() => {
    setAvatarFailed(false);
  }, [space?.user.avatar_url]);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    request<UserSpace>(`/api/users/${uid}`)
      .then((data) => {
        if (!alive) return;
        setSpace(data);
        setPostItems(data.videos ?? []);
        setPostSort("latest");
        setPostPage(1);
        setError("");
      })
      .catch((err) => {
        if (!alive) return;
        setError(err instanceof ApiError ? err.message : "读取空间失败");
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [uid]);

  if (loading) {
    return (
      <div className="empty-page">
        <div>
          <span className="kicker">正在读取</span>
          <h1>空间</h1>
        </div>
      </div>
    );
  }
  if (error || !space) {
    return (
      <div className="empty-page">
        <div>
          <span className="kicker">读取失败</span>
          <h1>{error || "用户不存在"}</h1>
          <Link to="/" className="btn" style={{ marginTop: 16 }}>
            回首页
          </Link>
        </div>
      </div>
    );
  }

  const { user, video_count, following: followingCount } = space;
  const settings = user.space_settings ?? {};
  const isOwner = current?.account.uid === user.uid;
  const overallStyle = background(settings.overall_bg);
  const upper = background(settings.upper_bg) ?? (overallStyle ? { background: "transparent" } : undefined);
  const lower = background(settings.lower_bg) ?? (overallStyle ? { background: "transparent" } : undefined);
  const upperImage =
    typeof settings.upper_bg === "string" && settings.upper_bg.startsWith("http");
  const lowerImage =
    typeof settings.lower_bg === "string" && settings.lower_bg.startsWith("http");
  const overallImage =
    typeof settings.overall_bg === "string" && settings.overall_bg.startsWith("http");
  const initial = [...user.username][0]?.toUpperCase() ?? "?";
  const showCustom = view === "custom" && hasCustomSpace;

  async function toggleFollow() {
    if (!current) return;
    setFollowBusy(true);
    try {
      const data = await request<{ following: boolean; followers: number }>(
        `/api/users/${user.uid}/follow`,
        {
          method: "POST",
          token: current.token,
          profileId,
        },
      );
      setFollowing(data.following);
      setFollowers(data.followers);
    } catch {
      // keep the previous state; the button can be pressed again
    } finally {
      setFollowBusy(false);
    }
  }

  async function toggleRow(item: FollowUser) {
    if (!current || item.uid === user.uid) return;
    setRowBusy(item.uid);
    try {
      const data = await request<{ following: boolean; followers: number }>(
        `/api/users/${item.uid}/follow`,
        { method: "POST", token: current.token, profileId },
      );
      setFollowList((prev) =>
        prev.map((u) => (u.uid === item.uid ? { ...u, is_following: data.following } : u)),
      );
    } catch {
      // keep the previous state
    } finally {
      setRowBusy(null);
    }
  }

  async function blockUser() {
    if (!current || !space) return;
    if (!window.confirm(`拉黑 ${space.user.username}？拉黑后不会再看到对方的内容。`)) return;
    const settings = current.account.global_settings ?? {};
    const users = Array.isArray(settings.blacklist_users)
      ? (settings.blacklist_users as string[])
      : [];
    const next = users.includes(space.user.username)
      ? users
      : [...users, space.user.username];
    try {
      const data = await request<{ account: Account }>("/api/me/settings", {
        method: "PATCH",
        token: current.token,
        profileId,
        body: { blacklist_users: next },
      });
      setAccount(data.account);
      setBlocked(true);
    } catch {
      // leave the button as is
    }
  }

  async function assignFollowGroup(targetUID: number, value: string) {
    if (!current) return;
    try {
      await request(`/api/me/follows/${targetUID}/group`, {
        method: "POST",
        token: current.token,
        profileId,
        body: { group_id: value ? Number(value) : null },
      });
      setGroupAssignments((prev) => {
        const next = { ...prev };
        if (value) next[targetUID] = Number(value);
        else delete next[targetUID];
        return next;
      });
    } catch {
      // keep the previous select value
    }
  }

  async function changePostSort(next: "latest" | "views") {
    if (!space) return;
    setPostSort(next);
    setPostPage(1);
    if (next === "latest") {
      setPostItems(space.videos ?? []);
      return;
    }
    try {
      const data = await request<{ items: FeedVideo[] }>(
        `/api/users/${space.user.uid}/videos?sort=views&page=1&page_size=24`,
      );
      setPostItems(data.items ?? []);
    } catch {
      // keep the current list on failure
    }
  }

  async function loadMorePosts() {
    if (!space || postMore) return;
    setPostMore(true);
    try {
      const data = await request<{ items: FeedVideo[] }>(
        `/api/users/${space.user.uid}/videos?sort=${postSort}&page=${postPage + 1}&page_size=24`,
      );
      setPostItems((prev) => [...prev, ...(data.items ?? [])]);
      setPostPage((v) => v + 1);
    } catch {
      // keep the current page
    } finally {
      setPostMore(false);
    }
  }

  async function loadMoreFollows() {
    if (listLoading) return;
    const next = followPage + 1;
    setListLoading(true);
    try {
      const data = await request<{ items: FollowUser[]; total: number }>(
        `/api/users/${uid}/${tab}?page=${next}&page_size=30`,
        current ? { token: current.token, profileId } : {},
      );
      setFollowList((prev) => [...prev, ...(data.items ?? [])]);
      setFollowTotal(data.total ?? 0);
      setFollowPage(next);
    } catch {
      // keep the current page on failure
    } finally {
      setListLoading(false);
    }
  }

  return (
    <div className="space-page">
      {hasCustomSpace && (
        <div className="space-view-switch" role="group" aria-label="空间视图">
          <button data-active={view === "custom"} onClick={() => setView("custom")}>
            自定义
          </button>
          <button data-active={view === "default"} onClick={() => setView("default")}>
            默认
          </button>
        </div>
      )}

      {showCustom ? (
        <iframe
          className="space-frame"
          src={`/u/${user.uid}/frame`}
          title={`${user.username} 的空间`}
          sandbox="allow-top-navigation-by-user-activation"
          referrerPolicy="no-referrer"
        />
      ) : (
        <>
          <div className="space-hero" style={overallStyle}>
            <section
              className={upperImage || overallImage ? "space-upper has-image" : "space-upper"}
              style={upper}
            >
              <div className="space-identity">
                {user.avatar_url && !avatarFailed ? (
                  <img
                    className="space-avatar"
                    src={user.avatar_url}
                    alt=""
                    decoding="async"
                    referrerPolicy="no-referrer"
                    onError={() => setAvatarFailed(true)}
                  />
                ) : (
                  <span className="space-avatar space-avatar-fallback">{initial}</span>
                )}
                <div className="space-copy">
                  <div className="space-name-row">
                    <h1>{user.username}</h1>
                    {current?.account.uid === user.uid ? (
                      <Link to="/settings#space" className="btn btn-quiet">
                        <Pencil size={13} strokeWidth={1.7} />
                        编辑空间
                      </Link>
                    ) : current ? (
                      <button
                        className={following ? "btn" : "btn btn-primary"}
                        disabled={followBusy}
                        onClick={toggleFollow}
                      >
                        {following ? (
                          <UserCheck size={14} strokeWidth={1.7} />
                        ) : (
                          <UserPlus size={14} strokeWidth={1.7} />
                        )}
                        {following ? "已关注" : "关注"}
                      </button>
                    ) : (
                      <Link
                        to={`/login?next=${encodeURIComponent(`/u/${user.uid}`)}`}
                        className="btn btn-primary"
                      >
                        <UserPlus size={14} strokeWidth={1.7} />
                        登录后关注
                      </Link>
                    )}
                    {current && current.account.uid !== user.uid && (
                      <button
                        className="btn btn-quiet space-block"
                        disabled={blocked}
                        onClick={blockUser}
                      >
                        <UserX size={14} strokeWidth={1.7} />
                        {blocked ? "已拉黑" : "拉黑"}
                      </button>
                    )}
                    {current && current.account.uid !== user.uid && (
                      <button className="btn btn-quiet space-block" onClick={() => setReportOpen(true)}>
                        <Flag size={14} strokeWidth={1.7} />
                        举报
                      </button>
                    )}
                  </div>
                  <p className="space-bio">{user.bio || "还没有写简介。"}</p>
                  <div className="space-meta">
                    <span className="num">UID {user.uid}</span>
                    {user.location_city && (
                      <span>
                        <MapPin size={12} strokeWidth={1.7} /> {user.location_city}
                      </span>
                    )}
                    <span>加入于 {formatDate(user.created_at)}</span>
                    <span>{video_count} 条投稿</span>
                    <span>{followers} 粉丝</span>
                    <span>{followingCount} 关注</span>
                  </div>
                </div>
              </div>
            </section>

            <section
              className={lowerImage || overallImage ? "space-lower has-image" : "space-lower"}
              style={lower}
            >
              <div className="space-tabs" role="tablist">
                <button data-active={tab === "posts"} onClick={() => setTab("posts")}>
                  投稿 <span className="num">{video_count}</span>
                </button>
                <button data-active={tab === "following"} onClick={() => setTab("following")}>
                  关注 <span className="num">{followingCount}</span>
                </button>
                <button data-active={tab === "followers"} onClick={() => setTab("followers")}>
                  粉丝 <span className="num">{followers}</span>
                </button>
              </div>

              {tab === "posts" ? (
                <>
                  <div className="space-post-bar">
                    <div className="rank-switch" role="tablist" aria-label="投稿排序">
                      <button data-active={postSort === "latest"} onClick={() => changePostSort("latest")}>
                        最新
                      </button>
                      <button data-active={postSort === "views"} onClick={() => changePostSort("views")}>
                        最多播放
                      </button>
                    </div>
                    <span className="hint">{video_count} 条</span>
                  </div>
                  {postItems.length === 0 ? (
                    <div className="empty-block">
                      <h2>还没有投稿</h2>
                      <p>这个空间暂时是空的。</p>
                    </div>
                  ) : (
                    <>
                      <div className="video-grid">
                        {postItems.map((v) => (
                          <VideoCard key={v.id} video={v} />
                        ))}
                      </div>
                      {postItems.length < video_count && (
                        <div className="feed-more">
                          <button className="btn" disabled={postMore} onClick={loadMorePosts}>
                            {postMore ? "正在读取" : "加载更多"}
                          </button>
                        </div>
                      )}
                    </>
                  )}
                </>
              ) : (
                <>
                  {listLoading && <p className="hint">正在读取</p>}
                  {!listLoading && followList.length === 0 && (
                    <p className="hint">{tab === "following" ? "还没有关注任何人。" : "还没有粉丝。"}</p>
                  )}
                  <div className="follow-list">
                    {followList.map((item) => (
                      <div className="follow-row" key={item.uid}>
                        {item.avatar_url ? (
                          <img className="follow-avatar" src={item.avatar_url} alt="" loading="lazy" decoding="async" referrerPolicy="no-referrer" />
                        ) : (
                          <span className="follow-avatar follow-avatar-fallback">
                            {[...item.username][0]?.toUpperCase() ?? "?"}
                          </span>
                        )}
                        <div className="follow-copy">
                          <Link to={`/u/${item.uid}`}>{item.username}</Link>
                          <p>{item.bio || `UID ${item.uid}`}</p>
                        </div>
                        {isOwner && tab === "following" && (
                          <select
                            className="follow-group-select"
                            value={groupAssignments[item.uid] ?? ""}
                            onChange={(e) => assignFollowGroup(item.uid, e.target.value)}
                            aria-label={`${item.username} 的关注分组`}
                          >
                            <option value="">未分组</option>
                            {followGroups.map((group) => (
                              <option key={group.id} value={group.id}>
                                {group.name}
                              </option>
                            ))}
                          </select>
                        )}
                        {current && item.uid !== current.account.uid && (
                          <button
                            className={item.is_following ? "btn btn-quiet" : "btn"}
                            disabled={rowBusy === item.uid}
                            onClick={() => toggleRow(item)}
                          >
                            {item.is_following ? "已关注" : "关注"}
                          </button>
                        )}
                      </div>
                    ))}
                  </div>
                  {followTotal > followList.length && (
                    <button className="btn btn-quiet" disabled={listLoading} onClick={loadMoreFollows}>
                      {listLoading ? "正在读取" : "加载更多"}
                    </button>
                  )}
                </>
              )}
            </section>
          </div>
        </>
      )}
      {reportOpen && (
        <ReportDialog
          targetType="user"
          targetId={user.uid}
          onClose={() => setReportOpen(false)}
        />
      )}
    </div>
  );
}
