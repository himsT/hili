import {
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent,
} from "react";
import { Link, useParams } from "react-router-dom";
import {
  Eye,
  Flag,
  LoaderCircle,
  Mail,
  MapPin,
  Monitor,
  Pencil,
  RotateCcw,
  Smartphone,
  UserCheck,
  UserPlus,
  UserX,
  X,
} from "lucide-react";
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
import { AvatarImage, ErrorLine, Modal, useToast } from "../components/ui";
import { VideoCard } from "../components/VideoCard";
import { ReportDialog } from "../components/ReportDialog";
import { LoadError } from "../components/Feedback";
import { formatDate } from "../lib/format";
import { useDocumentTitle } from "../lib/title";
import { handleTabListKeys } from "../lib/tabs";
import {
  backgroundStyle,
  isSpaceImageBackground,
  isValidSpaceBackground,
  normalizePickerColor,
  validateSpaceCss,
  type SpaceTheme,
} from "../lib/spaceThemes";
import { SpaceThemePicker } from "../components/SpaceThemePicker";

const BACKGROUND_PRESETS = ["#ffffff", "#f4f4f6", "#eef3f8", "#f8f4ec", "#f6ecf0", "#e9edf2"];

type SpaceEditSnapshot = {
  avatar: string;
  bio: string;
  upper: string;
  lower: string;
  overall: string;
  css: string;
};

const EMPTY_SPACE_EDIT: SpaceEditSnapshot = {
  avatar: "",
  bio: "",
  upper: "",
  lower: "",
  overall: "",
  css: "",
};

const SPACE_PREVIEW_BASE_CSS = `
:root { color-scheme: light; }
* { box-sizing: border-box; }
body { margin: 0; background: #fff; color: #0f0f10; font-family: "Noto Sans SC", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif; }
a { color: inherit; }
.space { max-width: 1080px; margin: 0 auto; padding: 32px 20px 64px; }
.header { display: flex; align-items: center; gap: 18px; padding-bottom: 18px; border-bottom: 1px solid #e8e8ec; }
.avatar { width: 72px; height: 72px; flex: none; border-radius: 50%; object-fit: cover; background: #f0f0f2; }
.avatar-fallback { display: grid; place-items: center; color: #4d4d55; font-size: 26px; font-weight: 600; }
.name { margin: 0; font-size: 22px; font-weight: 700; letter-spacing: -0.02em; }
.bio { margin: 6px 0 0; color: #4d4d55; font-size: 13px; line-height: 1.6; }
.stats { display: flex; gap: 16px; margin-top: 8px; color: #5a5a63; font-size: 12px; }
.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)); gap: 18px; margin-top: 24px; }
.card { display: block; color: inherit; text-decoration: none; }
.cover { aspect-ratio: 16 / 9; overflow: hidden; border-radius: 8px; background: #f0f0f2; }
.cover img { display: block; width: 100%; height: 100%; object-fit: cover; }
.cover-empty { display: grid; place-items: center; width: 100%; height: 100%; color: #5a5a63; font-size: 12px; }
.title { margin: 8px 0 2px; font-size: 13px; font-weight: 500; line-height: 1.45; }
.meta { margin: 0; color: #5a5a63; font-size: 11px; }
.empty { margin-top: 32px; color: #5a5a63; font-size: 13px; }
`;

function escapePreviewText(value: string) {
  return value.replace(/[&<>"']/g, (ch) =>
    ch === "&" ? "&amp;" : ch === "<" ? "&lt;" : ch === ">" ? "&gt;" : ch === '"' ? "&quot;" : "&#39;",
  );
}

function escapePreviewCss(value: string) {
  return value.replace(/<\/style/gi, "<\\/style");
}

function buildSpacePreviewDoc({
  username,
  avatar,
  bio,
  css,
  videos,
  videoCount,
  followers,
  following,
}: {
  username: string;
  avatar: string;
  bio: string;
  css: string;
  videos: FeedVideo[];
  videoCount: number;
  followers: number;
  following: number;
}) {
  const initial = [...username.trim()][0]?.toUpperCase() ?? "?";
  const avatarHtml = avatar
    ? `<img class="avatar" src="${escapePreviewText(avatar)}" alt="" loading="lazy" decoding="async" referrerpolicy="no-referrer">`
    : `<span class="avatar avatar-fallback">${escapePreviewText(initial)}</span>`;
  const cards = videos
    .slice(0, 6)
    .map((video) => {
      const cover = video.cover_url
        ? `<img src="${escapePreviewText(video.cover_url)}" alt="" loading="lazy" decoding="async" referrerpolicy="no-referrer">`
        : `<span class="cover-empty">${video.content_type === "text" ? "文字稿" : "图文"}</span>`;
      const author = video.author_name ? `${escapePreviewText(video.author_name)} · ` : "";
      return `<a class="card" href="/v/${video.id}" target="_top"><div class="cover">${cover}</div><h2 class="title">${escapePreviewText(video.title)}</h2><p class="meta">${author}${escapePreviewText(String(video.views))} 次播放</p></a>`;
    })
    .join("");
  const bodyVideos = cards ? `<section class="grid">${cards}</section>` : `<p class="empty">还没有投稿。</p>`;
  return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="color-scheme" content="light"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src http: https: data:; style-src 'unsafe-inline'; font-src http: https: data:; media-src http: https:; base-uri 'none'; form-action 'none'"><title>${escapePreviewText(username)}</title><style>${SPACE_PREVIEW_BASE_CSS}</style><style>${escapePreviewCss(css)}</style></head><body><main class="space"><header class="header">${avatarHtml}<div><h1 class="name">${escapePreviewText(username)}</h1>${bio ? `<p class="bio">${escapePreviewText(bio)}</p>` : ""}<div class="stats"><span>${videoCount} 条投稿</span><span>${followers} 粉丝</span><span>${following} 关注</span></div></div></header>${bodyVideos}</main></body></html>`;
}

function layerLabel(value: string) {
  const v = value.trim();
  if (!v) return "默认";
  if (v.startsWith("http://") || v.startsWith("https://")) return "图片";
  return "颜色";
}

function BackgroundField({
  id,
  label,
  value,
  placeholder,
  covered,
  onChange,
}: {
  id: string;
  label: string;
  value: string;
  placeholder: string;
  covered?: boolean;
  onChange: (value: string) => void;
}) {
  const trimmed = value.trim();
  const invalid = !isValidSpaceBackground(trimmed);
  const image = isSpaceImageBackground(trimmed);
  return (
    <div
      className="bg-field"
      data-covered={covered ? "true" : undefined}
      data-invalid={invalid ? "true" : undefined}
    >
      <div className="bg-field-head">
        <label htmlFor={id}>
          {label}
          {covered && <span className="bg-covered">被整体背景盖住</span>}
        </label>
        {trimmed && (
          <button type="button" className="bg-clear" onClick={() => onChange("")}>
            <X size={12} strokeWidth={1.8} />
            清除
          </button>
        )}
      </div>
      <div className="bg-input-row">
        {image ? (
          <span
            className="bg-current"
            style={backgroundStyle(trimmed)}
            aria-hidden="true"
          />
        ) : (
          <label
            className="bg-current bg-color-pick"
            style={trimmed && !invalid ? backgroundStyle(trimmed) : undefined}
            title={`${label}：点击取色`}
          >
            <input
              type="color"
              value={normalizePickerColor(trimmed)}
              onChange={(e) => onChange(e.target.value)}
              aria-label={`${label}取色`}
            />
          </label>
        )}
        <input
          id={id}
          className="input"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          aria-invalid={invalid ? true : undefined}
        />
      </div>
      {invalid && (
        <span className="bg-invalid" role="alert">
          格式不支持：用 #色值、rgb()/hsl() 或 http(s) 图片链接
        </span>
      )}
      <div className="bg-presets" role="group" aria-label={`${label}预设颜色`}>
        <span className="bg-presets-label">预设</span>
        {BACKGROUND_PRESETS.map((color) => (
          <button
            key={color}
            type="button"
            className="bg-preset"
            style={{ background: color }}
            data-active={trimmed.toLowerCase() === color}
            title={color}
            aria-label={`${label} ${color}`}
            onClick={() => onChange(color)}
          />
        ))}
      </div>
    </div>
  );
}

export default function Space() {
  const { uid } = useParams();
  const routeUID = Number(uid) || 0;
  const activeSpaceUID = useRef(routeUID);
  activeSpaceUID.current = routeUID;
  const { current, profileId, setAccount } = useSession();
  const toast = useToast();
  const viewerAccountUIDRef = useRef(current?.account.uid ?? 0);
  viewerAccountUIDRef.current = current?.account.uid ?? 0;
  const viewerProfileRef = useRef(profileId);
  viewerProfileRef.current = profileId;
  const [space, setSpace] = useState<UserSpace | null>(null);
  const [error, setError] = useState("");
  const [errorStatus, setErrorStatus] = useState(0);
  const [loading, setLoading] = useState(true);
  const [spaceTick, setSpaceTick] = useState(0);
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
  const [fanGroups, setFanGroups] = useState<InteractionGroup[]>([]);
  const [fanAssignments, setFanAssignments] = useState<Record<number, number>>({});
  const [postItems, setPostItems] = useState<FeedVideo[]>([]);
  const [postSort, setPostSort] = useState<"latest" | "views">("latest");
  const [postPage, setPostPage] = useState(1);
  const [postMore, setPostMore] = useState(false);
  const [blockBusy, setBlockBusy] = useState(false);
  const [groupSaving, setGroupSaving] = useState<Set<number>>(new Set());
  const [blocked, setBlocked] = useState(false);
  const [reportOpen, setReportOpen] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [editAvatar, setEditAvatar] = useState("");
  const [editBio, setEditBio] = useState("");
  const [editUpper, setEditUpper] = useState("");
  const [editLower, setEditLower] = useState("");
  const [editOverall, setEditOverall] = useState("");
  const [editCss, setEditCss] = useState("");
  const [editBaseline, setEditBaseline] = useState<SpaceEditSnapshot>(EMPTY_SPACE_EDIT);
  const [editError, setEditError] = useState("");
  const [savingEdit, setSavingEdit] = useState(false);
  const [previewDevice, setPreviewDevice] = useState<"desktop" | "mobile">("desktop");
  const [previewView, setPreviewView] = useState<"default" | "custom">("default");
  const [previewCss, setPreviewCss] = useState("");
  const [frameVersion, setFrameVersion] = useState(0);
  const postRequest = useRef(0);
  const followRequest = useRef(0);
  const isSameView = (targetUID: number, accountUID: number, profile: string) =>
    activeSpaceUID.current === targetUID &&
    viewerAccountUIDRef.current === accountUID &&
    viewerProfileRef.current === profile;
  const postMoreRef = useRef(false);
  const followBusyRef = useRef(false);
  const followPendingRef = useRef(false);
  const rowPendingRef = useRef<number | null>(null);
  const blockPendingRef = useRef(false);
  const groupPendingRef = useRef(new Set<string>());
  const editSaveBusy = useRef(false);
  const editBackgroundInvalid =
    !isValidSpaceBackground(editOverall) ||
    !isValidSpaceBackground(editUpper) ||
    !isValidSpaceBackground(editLower);
  const editCssError = validateSpaceCss(editCss);
  const editDirty =
    editAvatar !== editBaseline.avatar ||
    editBio !== editBaseline.bio ||
    editUpper !== editBaseline.upper ||
    editLower !== editBaseline.lower ||
    editOverall !== editBaseline.overall ||
    editCss !== editBaseline.css;
  useDocumentTitle(space?.user.username ?? "");

  useEffect(() => {
    if (previewView !== "custom") return;
    if (!editCss.trim() || editBackgroundInvalid || editCssError) {
      setPreviewCss("");
      return;
    }
    const timer = window.setTimeout(() => setPreviewCss(editCss), 250);
    return () => window.clearTimeout(timer);
  }, [editCss, editBackgroundInvalid, editCssError, previewView]);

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
      setFanGroups([]);
      setFanAssignments({});
      return;
    }
    let alive = true;
    const assignments = (items: { uid: number; group_id: number }[] | undefined) => {
      const map: Record<number, number> = {};
      for (const item of items ?? []) map[item.uid] = item.group_id;
      return map;
    };
    Promise.all([
      request<{ items: InteractionGroup[] }>("/api/me/groups?type=follow", {
        token: current.token,
        profileId,
      }),
      request<{ items: { uid: number; group_id: number }[] }>("/api/me/follow-groups", {
        token: current.token,
        profileId,
      }),
      request<{ items: InteractionGroup[] }>("/api/me/groups?type=fan", {
        token: current.token,
        profileId,
      }),
      request<{ items: { uid: number; group_id: number }[] }>("/api/me/fan-groups", {
        token: current.token,
        profileId,
      }),
    ])
      .then(([groupData, assignmentData, fanGroupData, fanAssignmentData]) => {
        if (!alive) return;
        setFollowGroups(groupData.items ?? []);
        setGroupAssignments(assignments(assignmentData.items));
        setFanGroups(fanGroupData.items ?? []);
        setFanAssignments(assignments(fanAssignmentData.items));
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [current, profileId, space?.user.uid]);

  useEffect(() => {
    const requestID = ++followRequest.current;
    followBusyRef.current = false;
    if (tab === "posts") {
      setListLoading(false);
      return;
    }
    let alive = true;
    setListLoading(true);
    request<{ items: FollowUser[]; total: number }>(
      `/api/users/${uid}/${tab}?page=1&page_size=30`,
      current ? { token: current.token, profileId } : {},
    )
      .then((data) => {
        if (!alive || requestID !== followRequest.current) return;
        setFollowList(data.items ?? []);
        setFollowTotal(data.total ?? 0);
        setFollowPage(1);
      })
      .catch(() => {
        if (alive && requestID === followRequest.current) setFollowList([]);
      })
      .finally(() => {
        if (alive && requestID === followRequest.current) setListLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [tab, uid, current, profileId]);

  useEffect(() => {
    let alive = true;
    postRequest.current += 1;
    postMoreRef.current = false;
    setPostMore(false);
    followPendingRef.current = false;
    rowPendingRef.current = null;
    blockPendingRef.current = false;
    groupPendingRef.current.clear();
    setFollowBusy(false);
    setRowBusy(null);
    setBlockBusy(false);
    setGroupSaving(new Set());
    setLoading(true);
    request<UserSpace>(
      `/api/users/${uid}`,
      current ? { token: current.token, profileId } : {},
    )
      .then((data) => {
        if (!alive) return;
        setSpace(data);
        setPostItems(data.videos ?? []);
        setPostSort("latest");
        setPostPage(1);
        setError("");
        setErrorStatus(0);
      })
      .catch((err) => {
        if (!alive) return;
        setError(err instanceof ApiError ? err.message : "读取空间失败");
        setErrorStatus(err instanceof ApiError ? err.status : 0);
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [uid, current?.token, profileId, spaceTick]);

  if (loading) {
    return (
      <div className="space-page">
        <div className="space-hero space-skeleton" role="status" aria-label="正在读取空间">
          <section className="space-upper" aria-hidden="true">
            <div className="space-identity">
              <span className="sk-bar space-skeleton-avatar" />
              <div className="space-copy space-skeleton-copy">
                <span className="sk-bar" style={{ width: 150, height: 26 }} />
                <span className="sk-bar" style={{ width: "min(240px, 52vw)", height: 13 }} />
                <span className="sk-bar" style={{ width: "min(360px, 68vw)", height: 11 }} />
                <div className="space-skeleton-meta">
                  <span className="sk-bar" style={{ width: 64, height: 11 }} />
                  <span className="sk-bar" style={{ width: 88, height: 11 }} />
                  <span className="sk-bar" style={{ width: 58, height: 11 }} />
                </div>
              </div>
            </div>
          </section>
          <section className="space-lower">
            <div className="space-skeleton-tabs" aria-hidden="true">
              <span className="sk-bar" style={{ width: 58, height: 14 }} />
              <span className="sk-bar" style={{ width: 48, height: 14 }} />
              <span className="sk-bar" style={{ width: 48, height: 14 }} />
            </div>
            <div className="video-grid" aria-hidden="true">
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
          </section>
        </div>
      </div>
    );
  }
  if (error || !space) {
    return (
      <div className="empty-page">
        <LoadError
          title="没能读取空间"
          message={error || "用户不存在"}
          onRetry={errorStatus === 404 ? undefined : () => setSpaceTick((v) => v + 1)}
        >
          <Link to="/" className="btn btn-quiet">
            回首页
          </Link>
        </LoadError>
      </div>
    );
  }

  const { user, video_count, following: followingCount } = space;
  const settings = user.space_settings ?? {};
  const isOwner = current?.account.uid === user.uid;
  const overallStyle = backgroundStyle(settings.overall_bg);
  const upper = backgroundStyle(settings.upper_bg) ?? (overallStyle ? { background: "transparent" } : undefined);
  const lower = backgroundStyle(settings.lower_bg) ?? (overallStyle ? { background: "transparent" } : undefined);
  const upperImage =
    typeof settings.upper_bg === "string" && settings.upper_bg.startsWith("http");
  const lowerImage =
    typeof settings.lower_bg === "string" && settings.lower_bg.startsWith("http");
  const overallImage =
    typeof settings.overall_bg === "string" && settings.overall_bg.startsWith("http");
  const showCustom = view === "custom" && hasCustomSpace;

  async function toggleFollow() {
    if (!current || followPendingRef.current) return;
    const targetUID = user.uid;
    const viewerUID = current.account.uid;
    const viewerProfile = profileId;
    followPendingRef.current = true;
    setFollowBusy(true);
    try {
      const data = await request<{ following: boolean; followers: number }>(
        `/api/users/${targetUID}/follow`,
        {
          method: "POST",
          token: current.token,
          profileId,
        },
      );
      if (!isSameView(targetUID, viewerUID, viewerProfile)) return;
      setFollowing(data.following);
      setFollowers(data.followers);
    } catch (err) {
      if (isSameView(targetUID, viewerUID, viewerProfile)) {
        toast.showError(err instanceof ApiError ? err.message : "关注失败，请稍后再试");
      }
    } finally {
      if (isSameView(targetUID, viewerUID, viewerProfile)) {
        followPendingRef.current = false;
        setFollowBusy(false);
      }
    }
  }

  async function toggleRow(item: FollowUser) {
    if (!current || item.uid === user.uid || rowPendingRef.current !== null) return;
    const targetUID = user.uid;
    const viewerUID = current.account.uid;
    const viewerProfile = profileId;
    const wasOwner = viewerUID === user.uid;
    rowPendingRef.current = item.uid;
    setRowBusy(item.uid);
    try {
      const data = await request<{ following: boolean; followers: number }>(
        `/api/users/${item.uid}/follow`,
        { method: "POST", token: current.token, profileId },
      );
      if (!isSameView(targetUID, viewerUID, viewerProfile)) return;
      if (wasOwner && tab === "following" && !data.following) {
        setFollowList((prev) => prev.filter((u) => u.uid !== item.uid));
        setFollowTotal((v) => Math.max(0, v - 1));
      } else {
        setFollowList((prev) =>
          prev.map((u) => (u.uid === item.uid ? { ...u, is_following: data.following } : u)),
        );
      }
      if (wasOwner && data.following !== item.is_following) {
        setSpace((prev) =>
          prev
            ? { ...prev, following: Math.max(0, prev.following + (data.following ? 1 : -1)) }
            : prev,
        );
      }
    } catch (err) {
      if (isSameView(targetUID, viewerUID, viewerProfile)) {
        toast.showError(err instanceof ApiError ? err.message : "关注操作失败，请稍后再试");
      }
    } finally {
      if (isSameView(targetUID, viewerUID, viewerProfile)) {
        rowPendingRef.current = null;
        setRowBusy(null);
      }
    }
  }

  async function blockUser() {
    if (!current || !space || blockPendingRef.current) return;
    if (!window.confirm(`拉黑 ${space.user.username}？拉黑后不会再看到对方的内容。`)) return;
    const targetUID = space.user.uid;
    const viewerUID = current.account.uid;
    const viewerProfile = profileId;
    blockPendingRef.current = true;
    setBlockBusy(true);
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
      if (isSameView(targetUID, viewerUID, viewerProfile)) setBlocked(true);
    } catch (err) {
      if (isSameView(targetUID, viewerUID, viewerProfile)) {
        toast.showError(err instanceof ApiError ? err.message : "拉黑失败，请稍后再试");
      }
    } finally {
      if (isSameView(targetUID, viewerUID, viewerProfile)) {
        blockPendingRef.current = false;
        setBlockBusy(false);
      }
    }
  }

  async function assignMemberGroup(targetUID: number, value: string, kind: "follow" | "fan") {
    if (!current || !space) return;
    const ownerUID = space.user.uid;
    const viewerUID = current.account.uid;
    const viewerProfile = profileId;
    const pendingKey = `${ownerUID}:${kind}:${targetUID}`;
    if (groupPendingRef.current.has(pendingKey)) return;
    groupPendingRef.current.add(pendingKey);
    setGroupSaving((prev) => new Set(prev).add(targetUID));
    try {
      await request(`/api/me/${kind === "follow" ? "follows" : "fans"}/${targetUID}/group`, {
        method: "POST",
        token: current.token,
        profileId,
        body: { group_id: value ? Number(value) : null },
      });
      if (!isSameView(ownerUID, viewerUID, viewerProfile)) return;
      const update = (prev: Record<number, number>) => {
        const next = { ...prev };
        if (value) next[targetUID] = Number(value);
        else delete next[targetUID];
        return next;
      };
      if (kind === "follow") setGroupAssignments(update);
      else setFanAssignments(update);
    } catch (err) {
      if (isSameView(ownerUID, viewerUID, viewerProfile)) {
        toast.showError(err instanceof ApiError ? err.message : "分组保存失败，请稍后再试");
      }
    } finally {
      groupPendingRef.current.delete(pendingKey);
      if (isSameView(ownerUID, viewerUID, viewerProfile)) {
        setGroupSaving((prev) => {
          const next = new Set(prev);
          next.delete(targetUID);
          return next;
        });
      }
    }
  }

  async function changePostSort(next: "latest" | "views") {
    if (!space || next === postSort) return;
    const requestID = ++postRequest.current;
    const previousPage = postPage;
    postMoreRef.current = false;
    setPostMore(false);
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
      if (requestID !== postRequest.current) return;
      setPostItems(data.items ?? []);
    } catch (err) {
      if (requestID !== postRequest.current) return;
      setPostSort("latest");
      setPostPage(previousPage);
      toast.showError(err instanceof ApiError ? err.message : "切换排序失败，已回到最新");
    }
  }

  async function loadMorePosts() {
    if (!space || postMore || postMoreRef.current) return;
    const requestID = postRequest.current;
    postMoreRef.current = true;
    setPostMore(true);
    try {
      const data = await request<{ items: FeedVideo[] }>(
        `/api/users/${space.user.uid}/videos?sort=${postSort}&page=${postPage + 1}&page_size=24`,
      );
      if (requestID !== postRequest.current) return;
      setPostItems((prev) => [...prev, ...(data.items ?? [])]);
      setPostPage((v) => v + 1);
    } catch (err) {
      if (requestID === postRequest.current) {
        toast.showError(err instanceof ApiError ? err.message : "加载更多失败，请稍后再试");
      }
    } finally {
      if (requestID === postRequest.current) {
        postMoreRef.current = false;
        setPostMore(false);
      }
    }
  }

  async function loadMoreFollows() {
    if (listLoading || followBusyRef.current) return;
    const requestID = followRequest.current;
    const next = followPage + 1;
    followBusyRef.current = true;
    setListLoading(true);
    try {
      const data = await request<{ items: FollowUser[]; total: number }>(
        `/api/users/${uid}/${tab}?page=${next}&page_size=30`,
        current ? { token: current.token, profileId } : {},
      );
      if (requestID !== followRequest.current) return;
      setFollowList((prev) => [...prev, ...(data.items ?? [])]);
      setFollowTotal(data.total ?? 0);
      setFollowPage(next);
    } catch (err) {
      if (requestID === followRequest.current) {
        toast.showError(err instanceof ApiError ? err.message : "加载更多失败，请稍后再试");
      }
    } finally {
      if (requestID === followRequest.current) {
        followBusyRef.current = false;
        setListLoading(false);
      }
    }
  }

  function openSpaceEditor() {
    if (!space) return;
    const s = (space.user.space_settings ?? {}) as Record<string, unknown>;
    const next: SpaceEditSnapshot = {
      avatar: space.user.avatar_url ?? "",
      bio: space.user.bio ?? "",
      upper: typeof s.upper_bg === "string" ? s.upper_bg : "",
      lower: typeof s.lower_bg === "string" ? s.lower_bg : "",
      overall: typeof s.overall_bg === "string" ? s.overall_bg : "",
      css: typeof s.custom_css === "string" ? s.custom_css : "",
    };
    setEditAvatar(next.avatar);
    setEditBio(next.bio);
    setEditUpper(next.upper);
    setEditLower(next.lower);
    setEditOverall(next.overall);
    setEditCss(next.css);
    setEditBaseline(next);
    setPreviewDevice("desktop");
    setPreviewView("default");
    setPreviewCss("");
    setEditError("");
    setEditOpen(true);
  }

  function closeSpaceEditor() {
    if (savingEdit) return;
    if (editDirty && !window.confirm("放弃未保存的空间修改？")) return;
    setEditOpen(false);
  }

  function resetSpaceEdit() {
    setEditAvatar(editBaseline.avatar);
    setEditBio(editBaseline.bio);
    setEditUpper(editBaseline.upper);
    setEditLower(editBaseline.lower);
    setEditOverall(editBaseline.overall);
    setEditCss(editBaseline.css);
    if (previewView === "custom") setPreviewCss(editBaseline.css);
    setEditError("");
  }

  function applySpaceTheme(theme: SpaceTheme) {
    setEditUpper(theme.upper);
    setEditLower(theme.lower);
    setEditOverall(theme.overall);
    setEditError("");
  }

  function onEditorKeyDown(e: KeyboardEvent<HTMLFormElement>) {
    if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
      e.preventDefault();
      if (!savingEdit) e.currentTarget.requestSubmit();
    }
  }

  async function saveSpaceEdit(e: FormEvent) {
    e.preventDefault();
    if (!current || editSaveBusy.current) return;
    if (editBackgroundInvalid) {
      setEditError("背景格式不支持：用 #色值、rgb()/hsl() 或 http(s) 图片链接");
      return;
    }
    if (editCssError) {
      setEditError(editCssError);
      return;
    }
    editSaveBusy.current = true;
    setEditError("");
    setSavingEdit(true);
    try {
      const data = await request<{ account: Account }>("/api/me/space", {
        method: "PATCH",
        token: current.token,
        profileId,
        body: {
          avatar_url: editAvatar.trim(),
          bio: editBio.trim(),
          space_settings: {
            upper_bg: editUpper.trim(),
            lower_bg: editLower.trim(),
            overall_bg: editOverall.trim(),
            custom_css: editCss.trim(),
          },
        },
      });
      setAccount(data.account);
      const fresh = await request<UserSpace>(`/api/users/${uid}`, {
        token: current.token,
        profileId,
        cache: "no-store",
      });
      postRequest.current += 1;
      setSpace(fresh);
      setPostItems(fresh.videos ?? []);
      setPostSort("latest");
      setPostPage(1);
      setFrameVersion((v) => v + 1);
      setEditOpen(false);
    } catch (err) {
      setEditError(err instanceof ApiError ? err.message : "保存空间失败");
    } finally {
      editSaveBusy.current = false;
      setSavingEdit(false);
    }
  }

  return (
    <div className="space-page">
      {toast.node}
      {(hasCustomSpace || (isOwner && showCustom)) && (
        <div className="space-view-switch" role="group" aria-label="空间视图">
          {hasCustomSpace && (
            <>
              <button data-active={view === "custom"} onClick={() => setView("custom")}>
                自定义
              </button>
              <button data-active={view === "default"} onClick={() => setView("default")}>
                默认
              </button>
            </>
          )}
          {isOwner && showCustom && (
            <button type="button" onClick={openSpaceEditor}>
              <Pencil size={12} strokeWidth={1.7} /> 编辑空间
            </button>
          )}
        </div>
      )}

      {showCustom ? (
        <iframe
          className="space-frame"
          src={`/u/${user.uid}/frame?v=${frameVersion}`}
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
                <AvatarImage
                  className="space-avatar"
                  fallbackClassName="space-avatar space-avatar-fallback"
                  name={user.username}
                  src={user.avatar_url}
                  eager
                />
                <div className="space-copy">
                  <div className="space-name-row">
                    <h1>{user.username}</h1>
                    {current?.account.uid === user.uid ? (
                      <button
                        type="button"
                        className="btn btn-quiet"
                        onClick={openSpaceEditor}
                      >
                        <Pencil size={13} strokeWidth={1.7} />
                        编辑空间
                      </button>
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
                      <Link to={`/messages/${user.uid}`} className="btn btn-quiet space-block">
                        <Mail size={14} strokeWidth={1.7} />
                        私信
                      </Link>
                    )}
                    {current && current.account.uid !== user.uid && (
                      <button
                        className="btn btn-quiet space-block"
                        disabled={blocked || blockBusy}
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
                    {user.ip_location && <span>IP 属地：{user.ip_location}</span>}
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
              <div className="space-tabs" role="tablist" aria-label="空间内容" onKeyDown={handleTabListKeys}>
                <button
                  role="tab"
                  aria-selected={tab === "posts"}
                  data-active={tab === "posts"}
                  onClick={() => setTab("posts")}
                >
                  投稿 <span className="num">{video_count}</span>
                </button>
                <button
                  role="tab"
                  aria-selected={tab === "following"}
                  data-active={tab === "following"}
                  onClick={() => setTab("following")}
                >
                  关注 <span className="num">{followingCount}</span>
                </button>
                <button
                  role="tab"
                  aria-selected={tab === "followers"}
                  data-active={tab === "followers"}
                  onClick={() => setTab("followers")}
                >
                  粉丝 <span className="num">{followers}</span>
                </button>
              </div>

              {tab === "posts" ? (
                <>
                  <div className="space-post-bar">
                    <div className="rank-switch" role="tablist" aria-label="投稿排序" onKeyDown={handleTabListKeys}>
                      <button
                        role="tab"
                        aria-selected={postSort === "latest"}
                        data-active={postSort === "latest"}
                        onClick={() => changePostSort("latest")}
                      >
                        最新
                      </button>
                      <button
                        role="tab"
                        aria-selected={postSort === "views"}
                        data-active={postSort === "views"}
                        onClick={() => changePostSort("views")}
                      >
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
                        {postItems.map((v, index) => (
                          <VideoCard key={v.id} video={v} priority={index < 4} />
                        ))}
                      </div>
                      {postItems.length < video_count && (
                        <div className="feed-more">
                          <button className="btn" disabled={postMore || loading} onClick={loadMorePosts}>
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
                        <AvatarImage
                          className="follow-avatar"
                          fallbackClassName="follow-avatar follow-avatar-fallback"
                          name={item.username}
                          src={item.avatar_url}
                        />
                        <div className="follow-copy">
                          <Link to={`/u/${item.uid}`}>{item.username}</Link>
                          <p>{item.bio || `UID ${item.uid}`}</p>
                        </div>
                        {isOwner && (tab === "following" || tab === "followers") && (
                          <select
                            className="follow-group-select"
                            value={(tab === "following" ? groupAssignments : fanAssignments)[item.uid] ?? ""}
                            disabled={groupSaving.has(item.uid)}
                            onChange={(e) =>
                              assignMemberGroup(
                                item.uid,
                                e.target.value,
                                tab === "following" ? "follow" : "fan",
                              )
                            }
                            aria-label={`${item.username} 的${tab === "following" ? "关注" : "粉丝"}分组`}
                          >
                            <option value="">未分组</option>
                            {(tab === "following" ? followGroups : fanGroups).map((group) => (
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
      {editOpen && (
        <Modal title="编辑空间" onClose={closeSpaceEditor} size="xl">
          <form className="space-editor" onSubmit={saveSpaceEdit} onKeyDown={onEditorKeyDown}>
            <div className="space-editor-body">
              <section className="space-editor-preview" aria-label="空间实时预览">
                <div className="space-preview-caption">
                  <span>
                    <Eye size={14} strokeWidth={1.7} />
                    实时预览
                  </span>
                  <div className="space-preview-tools">
                    <div className="space-preview-device" role="group" aria-label="预览视图">
                      <button
                        type="button"
                        data-active={previewView === "default"}
                        aria-pressed={previewView === "default"}
                        onClick={() => setPreviewView("default")}
                      >
                        默认
                      </button>
                      <button
                        type="button"
                        data-active={previewView === "custom"}
                        aria-pressed={previewView === "custom"}
                        disabled={editBackgroundInvalid || Boolean(editCssError)}
                        onClick={() => {
                          setPreviewView("custom");
                          setPreviewCss(editCss);
                        }}
                      >
                        自定义 CSS
                      </button>
                    </div>
                    <div className="space-preview-device" role="group" aria-label="预览设备">
                      <button
                        type="button"
                        data-active={previewDevice === "desktop"}
                        aria-pressed={previewDevice === "desktop"}
                        onClick={() => setPreviewDevice("desktop")}
                      >
                        <Monitor size={13} strokeWidth={1.7} />
                        桌面
                      </button>
                      <button
                        type="button"
                        data-active={previewDevice === "mobile"}
                        aria-pressed={previewDevice === "mobile"}
                        onClick={() => setPreviewDevice("mobile")}
                      >
                        <Smartphone size={13} strokeWidth={1.7} />
                        手机
                      </button>
                    </div>
                  </div>
                </div>
                <div
                  className="space-preview"
                  data-device={previewDevice}
                  data-view={previewView}
                  style={backgroundStyle(editOverall) ?? { background: "#fff" }}
                >
                  {previewView === "custom" ? (
                    editBackgroundInvalid ? (
                      <div className="space-preview-empty" role="status">
                        背景格式不支持，修正后才能预览自定义样式。
                      </div>
                    ) : editCssError ? (
                      <div className="space-preview-empty" role="status">
                        {editCssError}
                      </div>
                    ) : !editCss.trim() ? (
                      <div className="space-preview-empty" role="status">
                        写点自定义 CSS 后，可以在这里预览自定义视图。
                      </div>
                    ) : !previewCss.trim() ? (
                      <div className="space-preview-empty" role="status">
                        正在更新预览…
                      </div>
                    ) : (
                      <iframe
                        className="space-preview-iframe"
                        title="自定义 CSS 预览"
                        sandbox=""
                        srcDoc={buildSpacePreviewDoc({
                          username: user.username,
                          avatar: editAvatar.trim(),
                          bio: editBio.trim(),
                          css: previewCss,
                          videos: postItems,
                          videoCount: video_count,
                          followers,
                          following: followingCount,
                        })}
                      />
                    )
                  ) : (
                    <>
                  <div
                    className={[
                      "space-preview-upper",
                      (editUpper.startsWith("http") || editOverall.startsWith("http")) ? "has-image" : "",
                    ].join(" ").trim()}
                    style={
                      backgroundStyle(editUpper) ??
                      (backgroundStyle(editOverall) ? { background: "transparent" } : undefined)
                    }
                  >
                    <AvatarImage
                      className="space-preview-avatar"
                      fallbackClassName="space-preview-avatar space-preview-avatar-fallback"
                      name={user.username}
                      src={editAvatar.trim() || null}
                      eager
                    />
                    <div className="space-preview-copy">
                      <strong>{user.username}</strong>
                      <p>{editBio.trim() || "还没有写简介。"}</p>
                    </div>
                  </div>
                  <div
                    className={[
                      "space-preview-lower",
                      (editLower.startsWith("http") || editOverall.startsWith("http")) ? "has-image" : "",
                    ].join(" ").trim()}
                    style={
                      backgroundStyle(editLower) ??
                      (backgroundStyle(editOverall) ? { background: "transparent" } : undefined)
                    }
                  >
                    <div className="space-preview-tabs">
                      <span data-active="true">投稿</span>
                      <span>关注</span>
                      <span>粉丝</span>
                    </div>
                    <div className="space-preview-grid" aria-hidden="true">
                      {[0, 1, 2, 3].map((item) => (
                        <div className="space-preview-card" key={item}>
                          <span className="space-preview-thumb" />
                          <i />
                          <i />
                        </div>
                      ))}
                    </div>
                  </div>
                    </>
                  )}
                </div>
                <div className="space-layer-status">
                  <span data-on={Boolean(editOverall.trim())}>
                    <i style={{ background: editOverall.trim().startsWith("http") ? "#eef3f8" : editOverall.trim() || "#ededf0" }} />
                    整体 {layerLabel(editOverall)}
                  </span>
                  <span data-on={Boolean(editUpper.trim())}>
                    <i style={{ background: editUpper.trim().startsWith("http") ? "#eef3f8" : editUpper.trim() || "#ededf0" }} />
                    上部 {layerLabel(editUpper)}
                  </span>
                  <span data-on={Boolean(editLower.trim())}>
                    <i style={{ background: editLower.trim().startsWith("http") ? "#eef3f8" : editLower.trim() || "#ededf0" }} />
                    下部 {layerLabel(editLower)}
                  </span>
                </div>
              </section>

              <section className="space-editor-fields">
                <p className="space-editor-lede">
                  改动会立刻显示在预览里，保存后应用到你的默认空间。
                </p>

                <div className="space-editor-section">
                  <header>
                    <span className="space-editor-step">01</span>
                    <div>
                      <h3>头像与简介</h3>
                      <p>头像填外链地址，留空时显示用户名首字。</p>
                    </div>
                  </header>
                  <div className="field">
                    <label htmlFor="space-edit-avatar">头像地址</label>
                    <input
                      id="space-edit-avatar"
                      className="input"
                      value={editAvatar}
                      onChange={(e) => setEditAvatar(e.target.value)}
                      placeholder="https://...，留空显示首字"
                    />
                  </div>
                  <div className="field">
                    <div className="auth-label-row">
                      <label htmlFor="space-edit-bio">简介</label>
                      <span className="hint">{editBio.length} / 200</span>
                    </div>
                    <textarea
                      id="space-edit-bio"
                      className="textarea"
                      rows={2}
                      maxLength={200}
                      value={editBio}
                      onChange={(e) => setEditBio(e.target.value)}
                      placeholder="写一句介绍"
                    />
                  </div>
                </div>

                <div className="space-editor-section">
                  <header>
                    <span className="space-editor-step">02</span>
                    <div>
                      <h3>三层背景</h3>
                      <p>整体背景在上下两层后面铺满，不填时使用默认底色。</p>
                    </div>
                  </header>
                  <SpaceThemePicker
                    upper={editUpper}
                    lower={editLower}
                    overall={editOverall}
                    onApply={applySpaceTheme}
                  />
                  <BackgroundField
                    id="space-edit-overall"
                    label="整体背景"
                    value={editOverall}
                    placeholder="#fafafa 或 https://..."
                    onChange={setEditOverall}
                  />
                  <BackgroundField
                    id="space-edit-upper"
                    label="上部背景"
                    value={editUpper}
                    placeholder="#f6f6f7 或 https://..."
                    covered={Boolean(editOverall.trim()) && !editUpper.trim()}
                    onChange={setEditUpper}
                  />
                  <BackgroundField
                    id="space-edit-lower"
                    label="下部背景"
                    value={editLower}
                    placeholder="#ffffff 或 https://..."
                    covered={Boolean(editOverall.trim()) && !editLower.trim()}
                    onChange={setEditLower}
                  />
                </div>

                <div className="space-editor-section">
                  <header>
                    <span className="space-editor-step">03</span>
                    <div>
                      <h3>自定义 CSS</h3>
                      <p>放在沙盒 iframe 里渲染，只在自定义视图中生效。</p>
                    </div>
                  </header>
                  <div className="field">
                    <div className="auth-label-row">
                      <label htmlFor="space-edit-css">样式代码</label>
                      <span className="hint">{editCss.length} / 8192</span>
                    </div>
                    <textarea
                      id="space-edit-css"
                      className="textarea textarea-mono"
                      rows={5}
                      maxLength={8192}
                      value={editCss}
                      onChange={(e) => setEditCss(e.target.value)}
                      placeholder={".space { padding: 48px 24px; }"}
                      aria-invalid={editCssError ? true : undefined}
                    />
                    {editCssError && (
                      <span className="bg-invalid" role="alert">
                        {editCssError}
                      </span>
                    )}
                  </div>
                </div>
              </section>
            </div>

            <footer className="space-editor-foot">
              <div className="space-editor-foot-note">
                <ErrorLine>{editError}</ErrorLine>
                <span className="space-editor-status" data-dirty={editDirty}>
                  {editDirty && <i aria-hidden="true" />}
                  {editDirty ? "有未保存的改动" : "保存后会立即刷新你的空间。"}
                </span>
                <span className="space-editor-shortcut">
                  <kbd>Ctrl</kbd>
                  <span>/</span>
                  <kbd>⌘</kbd>
                  <span>+</span>
                  <kbd>Enter</kbd>
                  保存
                </span>
              </div>
              <div className="space-editor-actions">
                <button
                  type="button"
                  className="btn btn-quiet space-editor-reset"
                  disabled={!editDirty || savingEdit}
                  onClick={resetSpaceEdit}
                  title="还原到打开编辑器时的内容"
                >
                  <RotateCcw size={13} strokeWidth={1.7} />
                  还原
                </button>
                <button
                  type="button"
                  className="btn btn-quiet"
                  disabled={savingEdit}
                  onClick={closeSpaceEditor}
                >
                  取消
                </button>
                <button
                  className="btn btn-primary"
                  disabled={savingEdit || editBackgroundInvalid || Boolean(editCssError)}
                >
                  {savingEdit && <LoaderCircle className="spin" size={14} strokeWidth={1.8} />}
                  {savingEdit ? "保存中" : "保存空间"}
                </button>
              </div>
            </footer>
          </form>
        </Modal>
      )}
    </div>
  );
}
