import { lazy, Suspense, useEffect, useMemo, useRef, useState, type FormEvent, type KeyboardEvent as ReactKeyboardEvent } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import {
  ArrowLeft,
  BarChart3,
  CircleDollarSign,
  ExternalLink,
  EyeOff,
  Flag,
  Heart,
  Maximize2,
  MessageCircle,
  Minimize2,
  Pencil,
  Play,
  Send,
  Share2,
  Star,
  Trash2,
  UserCheck,
  UserPlus,
} from "lucide-react";
import {
  ApiError,
  request,
  type Account,
  type Comment,
  type Danmaku,
  type Emoji,
  type FeedVideo,
  type LocalStats,
  type SourceComment,
  type SourceDanmaku,
  type SourceStats,
  type UserSpace,
  type VideoDetail,
  type ViewerState,
} from "../lib/api";
import { useSession } from "../lib/session";
import { Avatar, AvatarImage, ErrorLine, useToast } from "../components/ui";
import { useDocumentTitle } from "../lib/title";
import { formatRelativeTime } from "../lib/time";
import { isSafeHttpUrl } from "../lib/url";
import { shouldLoadAnchorPage } from "../lib/commentAnchor";
import { loadPlayer, preloadVideoPlayer } from "../lib/preload";
import { CommentText } from "../components/CommentText";
import { EmojiPicker } from "../components/EmojiPicker";
import { ReportDialog } from "../components/ReportDialog";

const Player = lazy(loadPlayer);

function submitOnModEnter(e: ReactKeyboardEvent<HTMLTextAreaElement>) {
  if (e.repeat || e.nativeEvent.isComposing) return;
  if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
    e.preventDefault();
    e.currentTarget.form?.requestSubmit();
  }
}

function count(value: number | null | undefined): string {
  if (value === null || value === undefined) return "--";
  return value.toLocaleString("zh-CN");
}

function views(n: number): string {
  if (n >= 100000000) return `${(n / 100000000).toFixed(1)} 亿`;
  if (n >= 10000) return `${(n / 10000).toFixed(1)} 万`;
  return String(n);
}

function duration(seconds: number): string {
  if (!seconds) return "--";
  const total = Math.round(seconds);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (h > 0) return `${h}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  return `${m}:${String(s).padStart(2, "0")}`;
}

const draftKey = (id: string) => `hili.comment_draft.${id}`;

function readDraft(id: string): string {
  try {
    return localStorage.getItem(draftKey(id)) ?? "";
  } catch {
    return "";
  }
}

function saveDraft(id: string, value: string) {
  try {
    if (value) localStorage.setItem(draftKey(id), value);
    else localStorage.removeItem(draftKey(id));
  } catch {
    // private mode may block storage
  }
}

function combine(local: LocalStats, sourceStats: SourceStats | null | undefined): LocalStats {
  if (!sourceStats) return local;
  return {
    likes: local.likes + (sourceStats.like ?? 0),
    comments: local.comments + (sourceStats.comment ?? 0),
    favorites: local.favorites + (sourceStats.favorite ?? 0),
    coins: local.coins + (sourceStats.coin ?? 0),
    shares: local.shares + (sourceStats.share ?? 0),
    views: local.views + (sourceStats.view ?? 0),
  };
}

export default function Watch() {
  const { id } = useParams();
  const [searchParams] = useSearchParams();
  const startTime = Math.max(0, Number(searchParams.get("t") ?? 0) || 0);
  const targetComment = Math.max(0, Number(searchParams.get("comment") ?? 0) || 0);
  const searchQuery = searchParams.toString();
  const returnPath = `/v/${id}${searchQuery ? `?${searchQuery}` : ""}`;
  const { current, profileId, site, setAccount, refresh } = useSession();
  const navigate = useNavigate();
  const toast = useToast();
  const parsingDisabled = site?.parsing_enabled === false;
  const [detail, setDetail] = useState<VideoDetail | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [detailTick, setDetailTick] = useState(0);
  const [quality, setQuality] = useState("");
  const [viewer, setViewer] = useState<ViewerState | null>(null);
  const [related, setRelated] = useState<FeedVideo[]>([]);
  const [danmaku, setDanmaku] = useState<Danmaku[]>([]);
  const [sourceDanmaku, setSourceDanmaku] = useState<Danmaku[]>([]);
  const [danmakuOn, setDanmakuOn] = useState(true);
  const [danmakuOpacity, setDanmakuOpacity] = useState(0.85);
  const [danmakuDensity, setDanmakuDensity] = useState(1);
  const [danmakuBlockWords, setDanmakuBlockWords] = useState("");
  const [danmakuSettingsOpen, setDanmakuSettingsOpen] = useState(false);
  const opacityTimer = useRef<number | null>(null);
  const danmakuSaveQueue = useRef<Record<string, unknown>>({});
  const danmakuSavePromise = useRef<Promise<void> | null>(null);
  const [danmakuText, setDanmakuText] = useState("");
  const [danmakuBusy, setDanmakuBusy] = useState(false);
  const [danmakuListOpen, setDanmakuListOpen] = useState(false);
  const [emojis, setEmojis] = useState<Emoji[]>([]);
  const [addingEmojiId, setAddingEmojiId] = useState<number | null>(null);
  const [playbackError, setPlaybackError] = useState(false);
  const [playerVersion, setPlayerVersion] = useState(0);
  const [theater, setTheater] = useState(() => {
    try {
      return localStorage.getItem("hili.theater.v1") === "1";
    } catch {
      return false;
    }
  });
  const [reportTarget, setReportTarget] = useState<
    { type: "video" | "comment" | "danmaku"; id: number } | null
  >(null);
  const videoRef = useRef<HTMLVideoElement>(null);
  const lastSaved = useRef(0);
  const accountUID = current?.account.uid ?? 0;
  const accountQuality = String(
    (current?.account.global_settings ?? {}).player_quality ?? "auto",
  );
  const activeVideoID = useRef<number | null>(null);
  activeVideoID.current = detail?.video.id ?? null;
  const accountUIDRef = useRef(current?.account.uid ?? 0);
  accountUIDRef.current = current?.account.uid ?? 0;
  const profileRef = useRef(profileId);
  profileRef.current = profileId;
  const routeIDRef = useRef(id ?? "");
  routeIDRef.current = id ?? "";
  const commentsRequest = useRef(0);
  const danmakuRequest = useRef(0);
  const danmakuBusyRef = useRef(false);
  const reactionBusy = useRef(false);
  const reactionRequest = useRef(0);
  const commentLikeBusy = useRef<Set<number>>(new Set());
  const commentMoreRef = useRef(false);
  const sourceCommentsMoreRef = useRef(false);
  const authorFollowRequest = useRef(0);
  const authorFollowBusyRef = useRef(false);
  const isActiveVideo = (targetID: number) =>
    Number(routeIDRef.current) === targetID && activeVideoID.current === targetID;
  useDocumentTitle(detail?.video.title ?? (loading ? "" : "稿件"));

  const [comments, setComments] = useState<Comment[]>([]);
  const [commentTotal, setCommentTotal] = useState(0);
  const [commentPage, setCommentPage] = useState(1);
  const [commentText, setCommentText] = useState("");
  const [commentBusy, setCommentBusy] = useState(false);
  const [commentMoreBusy, setCommentMoreBusy] = useState(false);
  const [commentError, setCommentError] = useState("");
  const [sourceComments, setSourceComments] = useState<SourceComment[]>([]);
  const [sourceCommentPage, setSourceCommentPage] = useState(1);
  const [sourceCommentsDone, setSourceCommentsDone] = useState(false);
  const [sourceCommentsBusy, setSourceCommentsBusy] = useState(false);
  const [sourceCommentsError, setSourceCommentsError] = useState("");
  const [sortBy, setSortBy] = useState<"new" | "hot">("new");
  const [replyTo, setReplyTo] = useState<number | null>(null);
  const [replyText, setReplyText] = useState("");
  const [replyBusy, setReplyBusy] = useState(false);
  const [replyError, setReplyError] = useState("");
  const [likingComments, setLikingComments] = useState<Set<number>>(new Set());
  const [authorFollowing, setAuthorFollowing] = useState(false);
  const [authorFollowBusy, setAuthorFollowBusy] = useState(false);
  const [actionNote, setActionNote] = useState("");
  const [reacting, setReacting] = useState<"" | "like" | "favorite" | "coin" | "share">("");
  const [altURL, setAltURL] = useState("");
  const [altError, setAltError] = useState("");
  const [altBusy, setAltBusy] = useState(false);

  useEffect(() => {
    preloadVideoPlayer();
  }, []);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    request<VideoDetail>(`/api/videos/${id}`)
      .then((data) => {
        if (!alive) return;
        setDetail(data);
        const direct = (data.streams ?? []).filter((s) => s.mode === "direct" && s.available);
        let saved = "";
        try {
          saved = localStorage.getItem("hili.quality.v1") ?? "";
        } catch {
          saved = "";
        }
        const picked =
          direct.find((s) => s.quality === saved) ??
          (accountQuality !== "auto"
            ? direct.find((s) => s.quality === accountQuality)
            : undefined) ??
          direct[0];
        if (picked) setQuality(picked.quality);
        setError("");
        setPlaybackError(false);
      })
      .catch((err) => {
        if (!alive) return;
        setError(err instanceof ApiError ? err.message : "读取稿件失败");
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [id, accountUID, accountQuality, detailTick]);

  const detailAuthorUID = detail?.video.uploader_uid ?? 0;
  useEffect(() => {
    if (!current || !detailAuthorUID || detailAuthorUID === current.account.uid) {
      setAuthorFollowing(false);
      return;
    }
    let alive = true;
    const targetUID = detailAuthorUID;
    const viewerUID = current.account.uid;
    const viewerProfile = profileId;
    setAuthorFollowing(false);
    request<UserSpace>(`/api/users/${targetUID}`, {
      token: current.token,
      profileId,
      cache: "no-store",
    })
      .then((data) => {
        if (!alive) return;
        if (accountUIDRef.current !== viewerUID || profileRef.current !== viewerProfile) return;
        if (activeVideoID.current !== detail?.video.id) return;
        setAuthorFollowing(data.is_following);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [detailAuthorUID, detail?.video.id, current?.token, profileId]);

  useEffect(() => {
    try {
      if (theater) localStorage.setItem("hili.theater.v1", "1");
      else localStorage.removeItem("hili.theater.v1");
    } catch {
      // private mode may block storage
    }
  }, [theater]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || e.repeat) return;
      if (detail?.video.content_type !== "video") return;
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable)
      ) {
        return;
      }
      if (document.querySelector(".modal")) return;
      if (e.key.toLowerCase() === "t") {
        e.preventDefault();
        setTheater((value) => !value);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [detail?.video.content_type]);

  useEffect(() => {
    const prose = document.querySelector(".prose");
    if (!prose) return;
    const images = Array.from(prose.querySelectorAll("img"));
    const cleanups: (() => void)[] = [];
    images.forEach((img) => {
      img.loading = "lazy";
      img.decoding = "async";
      img.referrerPolicy = "no-referrer";
      const markBroken = () => {
        img.classList.add("image-broken");
        img.alt = "图片加载失败";
        img.title = "图片加载失败";
      };
      if (img.complete && img.naturalWidth === 0) {
        markBroken();
        return;
      }
      const onError = () => markBroken();
      img.addEventListener("error", onError);
      cleanups.push(() => img.removeEventListener("error", onError));
    });
    return () => cleanups.forEach((fn) => fn());
  }, [detail?.body_html, detail?.video.id]);

  useEffect(() => {
    if (!targetComment) return;
    const el = document.getElementById(`comment-${targetComment}`);
    if (!el) return;
    el.scrollIntoView({ block: "center" });
    const timer = window.setTimeout(() => {
      el.removeAttribute("data-target");
    }, 2200);
    return () => window.clearTimeout(timer);
  }, [targetComment, comments]);

  useEffect(() => {
    if (!id || !targetComment) return;
    if (!shouldLoadAnchorPage({
      target: targetComment,
      loadedIDs: comments.map((c) => c.id),
      loadedCount: comments.length,
      total: commentTotal,
      page: commentPage,
      busy: commentMoreBusy,
    })) {
      return;
    }
    loadMoreComments();
  }, [id, targetComment, comments, commentTotal, commentPage, commentMoreBusy, sortBy, current?.token, profileId]);

  useEffect(() => {
    if (id) setCommentText(readDraft(id));
  }, [id]);

  useEffect(() => {
    lastSaved.current = 0;
    commentsRequest.current += 1;
    danmakuRequest.current += 1;
    danmakuBusyRef.current = false;
    reactionRequest.current += 1;
    reactionBusy.current = false;
    setReacting("");
    commentLikeBusy.current.clear();
    setLikingComments(new Set());
    authorFollowRequest.current += 1;
    authorFollowBusyRef.current = false;
    setAuthorFollowBusy(false);
    setAuthorFollowing(false);
    setDanmakuBusy(false);
    setDanmakuText("");
    setAltURL("");
    setAltError("");
    setReportTarget(null);
    setSortBy("new");
    setComments([]);
    setCommentTotal(0);
    setCommentPage(1);
    setCommentMoreBusy(false);
    setCommentError("");
    setReplyTo(null);
    setReplyText("");
    setReplyError("");
  }, [id]);

  useEffect(() => {
    if (!current || !detail || detail.video.content_type !== "video") return;
    const send = (force: boolean) => {
      const video = videoRef.current;
      if (!video) return;
      const position = video.currentTime;
      if (!Number.isFinite(position) || position < 1) return;
      if (!force && position - lastSaved.current < 5) return;
      lastSaved.current = position;
      request(`/api/videos/${detail.video.id}/watch`, {
        method: "POST",
        token: current.token,
        profileId,
        body: {
          position_seconds: position,
          duration_seconds: video.duration || detail.video.duration_seconds || 0,
        },
      }).catch(() => undefined);
    };
    const timer = window.setInterval(() => send(false), 10000);
    const onVisibility = () => {
      if (document.visibilityState === "hidden") send(true);
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisibility);
      send(true);
    };
  }, [current?.token, profileId, detail]);

  useEffect(() => {
    let alive = true;
    const requestID = ++commentsRequest.current;
    commentMoreRef.current = false;
    setCommentMoreBusy(false);
    request<{ comments: Comment[]; total: number }>(
      `/api/videos/${id}/comments?page=1&page_size=20&sort=${sortBy}`,
      current ? { token: current.token, profileId } : {},
    )
      .then((data) => {
        if (!alive || requestID !== commentsRequest.current) return;
        setComments(data.comments ?? []);
        setCommentTotal(data.total ?? 0);
        setCommentPage(1);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [id, current?.token, profileId, sortBy]);

  useEffect(() => {
    let alive = true;
    request<{ items: Danmaku[] }>(`/api/videos/${id}/danmaku`)
      .then((data) => {
        if (alive) setDanmaku(data.items ?? []);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [id]);

  const sourcePlatform = detail?.video.source_platform ?? null;
  useEffect(() => {
    if (!id || sourcePlatform !== "bilibili") {
      setSourceDanmaku([]);
      setSourceComments([]);
      return;
    }
    let alive = true;
    let idleId: number | null = null;
    let delayTimer = 0;
    setSourceDanmaku([]);
    setSourceComments([]);
    setSourceCommentPage(1);
    setSourceCommentsDone(false);
    setSourceCommentsError("");
    sourceCommentsMoreRef.current = false;
    setSourceCommentsBusy(false);
    const loadSourceExtras = () => {
      if (!alive) return;
      request<{ items: SourceDanmaku[] }>(`/api/videos/${id}/source-danmaku`)
        .then((data) => {
          if (!alive) return;
          setSourceDanmaku(
            (data.items ?? []).map((item, index) => ({
              id: -(index + 1),
              time_seconds: item.time_seconds,
              content: item.content,
              color: item.color,
              mode: item.mode,
              created_at: "",
              source: true,
            })),
          );
        })
        .catch(() => undefined);
      request<{ items: SourceComment[] }>(`/api/videos/${id}/source-comments?page=1`)
        .then((data) => {
          if (!alive) return;
          const batch = data.items ?? [];
          setSourceComments(batch);
          setSourceCommentsDone(batch.length < 20);
        })
        .catch(() => {
          if (alive) setSourceCommentsError("源评论暂时无法读取");
        });
    };
    // Source extras call an external platform and are below the player; wait
    // for idle time so they do not compete with the detail request and poster.
    const w = window as Window & {
      requestIdleCallback?: (cb: () => void, opts?: { timeout: number }) => number;
      cancelIdleCallback?: (id: number) => void;
    };
    if (w.requestIdleCallback) {
      idleId = w.requestIdleCallback(loadSourceExtras, { timeout: 1200 });
    } else {
      delayTimer = window.setTimeout(loadSourceExtras, 250);
    }
    return () => {
      alive = false;
      if (idleId != null) w.cancelIdleCallback?.(idleId);
      if (delayTimer) window.clearTimeout(delayTimer);
    };
  }, [id, sourcePlatform]);

  useEffect(() => {
    const settings = current?.account.global_settings ?? {};
    setDanmakuOn(settings.danmaku_enabled !== false);
    setDanmakuOpacity(Number(settings.danmaku_opacity ?? 0.85));
    setDanmakuDensity(Number(settings.danmaku_density ?? 1));
    setDanmakuBlockWords(
      Array.isArray(settings.danmaku_block_words)
        ? (settings.danmaku_block_words as string[]).join("\n")
        : "",
    );
  }, [current]);

  useEffect(() => {
    return () => {
      if (opacityTimer.current) window.clearTimeout(opacityTimer.current);
    };
  }, []);

  useEffect(() => {
    setViewer(null);
    if (!current) return;
    let alive = true;
    request<ViewerState>(`/api/videos/${id}/viewer`, {
      token: current.token,
      profileId,
    })
      .then((state) => {
        if (alive) setViewer(state);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [id, current?.token, profileId]);

  useEffect(() => {
    let alive = true;
    request<{ items: Emoji[] }>("/api/emojis", current ? { token: current.token, profileId } : {})
      .then((data) => {
        if (alive) setEmojis(data.items ?? []);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [current?.token, profileId]);

  useEffect(() => {
    let alive = true;
    setRelated([]);
    request<{ items: FeedVideo[] }>(
      `/api/videos/${encodeURIComponent(id ?? "")}/related?limit=4`,
      current ? { token: current.token, profileId } : {},
    )
      .then((data) => {
        if (!alive) return;
        setRelated((data.items ?? []).filter((v) => String(v.id) !== id).slice(0, 4));
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [id, current?.token, profileId]);

  useEffect(() => {
    if (!actionNote) return;
    const timer = window.setTimeout(() => setActionNote(""), 2200);
    return () => window.clearTimeout(timer);
  }, [actionNote]);

  const allDanmaku = useMemo(() => [...danmaku, ...sourceDanmaku], [danmaku, sourceDanmaku]);
  const visibleDanmaku = useMemo(() => {
    const words = danmakuBlockWords
      .split("\n")
      .map((word) => word.trim().toLowerCase())
      .filter(Boolean);
    const density = Math.min(1, Math.max(0.1, danmakuDensity));
    const step = Math.max(1, Math.round(1 / density));
    return allDanmaku.filter((item, index) => {
      const text = item.content.toLowerCase();
      if (words.some((word) => text.includes(word))) return false;
      return index % step === 0;
    });
  }, [allDanmaku, danmakuBlockWords, danmakuDensity]);

  const streams = detail?.streams ?? [];
  const direct = useMemo(
    () => streams.filter((s) => s.mode === "direct" && s.available),
    [streams],
  );
  const hlsStreams = useMemo(
    () => streams.filter((s) => s.mode === "hls" && s.available),
    [streams],
  );
  const selected = direct.find((s) => s.quality === quality) ?? direct[0];
  const selectedHls = hlsStreams.find((s) => s.quality === quality) ?? hlsStreams[0];
  const hasDash = streams.some((s) => s.mode === "dash" && s.available);

  if (loading) {
    return (
      <div className="watch-skeleton" role="status" aria-label="正在读取稿件">
        <div className="watch-skeleton-player" aria-hidden="true" />
        <div className="watch-skeleton-title" aria-hidden="true" />
        <div className="watch-skeleton-line" aria-hidden="true" />
        <div className="watch-skeleton-line short" aria-hidden="true" />
      </div>
    );
  }

  if (error || !detail) {
    return (
      <div className="empty-page">
        <div>
          <span className="kicker">读取失败</span>
          <h1>{error || "稿件不存在"}</h1>
          <p>可能是还没到发布时间，或者已经下架。</p>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginTop: 16 }}>
            <button
              type="button"
              className="btn"
              onClick={() => setDetailTick((v) => v + 1)}
            >
              重试
            </button>
            <Link to="/" className="btn">
              <ArrowLeft size={14} strokeWidth={1.7} />
              回首页
            </Link>
          </div>
        </div>
      </div>
    );
  }

  const { video, source, local, combined } = detail;
  const isVideo = video.content_type === "video";
  const theaterActive = isVideo && theater;
  const autoplay = (current?.account.global_settings ?? {}).player_autoplay !== false;
  const src = selected
    ? `/api/stream/${video.id}/${encodeURIComponent(selected.quality)}/video`
    : "";

  async function react(type: "like" | "favorite" | "coin" | "share") {
    if (!current) {
      navigate(`/login?next=${encodeURIComponent(returnPath)}`);
      return;
    }
    if (reactionBusy.current) return;
    const requestID = ++reactionRequest.current;
    reactionBusy.current = true;
    setReacting(type);
    const targetID = video.id;
    try {
      const data = await request<{ active: boolean; local: LocalStats }>(
        `/api/videos/${targetID}/reactions`,
        { method: "POST", token: current.token, profileId, body: { type } },
      );
      if (!isActiveVideo(targetID)) return;
      setDetail((prev) =>
        prev && prev.video.id === targetID
          ? { ...prev, local: data.local, combined: combine(data.local, prev.source.stats) }
          : prev,
      );
      if (type === "like" || type === "favorite") {
        setViewer((prev) =>
          prev
            ? { ...prev, [type === "like" ? "liked" : "favorited"]: data.active }
            : prev,
        );
      } else if (type === "coin") {
        setViewer((prev) => (prev ? { ...prev, coins: Math.min(2, prev.coins + 1) } : prev));
      } else {
        const shareURL = `${window.location.origin}/v/${video.id}`;
        try {
          if (navigator.share) {
            await navigator.share({ title: video.title, url: shareURL });
            if (isActiveVideo(targetID)) setActionNote("已分享");
          } else {
            await navigator.clipboard.writeText(shareURL);
            if (isActiveVideo(targetID)) setActionNote("链接已复制");
          }
        } catch {
          if (isActiveVideo(targetID)) setActionNote("已记录转发");
        }
      }
    } catch (err) {
      if (isActiveVideo(targetID)) {
        setActionNote(err instanceof ApiError ? err.message : "操作失败");
      }
    } finally {
      if (requestID === reactionRequest.current) {
        reactionBusy.current = false;
        setReacting("");
      }
    }
  }

  async function toggleAuthorFollow(targetUID: number) {
    if (!current) {
      navigate(`/login?next=${encodeURIComponent(returnPath)}`);
      return;
    }
    if (authorFollowBusy || authorFollowBusyRef.current) return;
    const requestID = ++authorFollowRequest.current;
    const viewerUID = current.account.uid;
    const viewerProfile = profileId;
    const targetVideoID = video.id;
    authorFollowBusyRef.current = true;
    setAuthorFollowBusy(true);
    try {
      const data = await request<{ following: boolean; followers: number }>(
        `/api/users/${targetUID}/follow`,
        {
          method: "POST",
          token: current.token,
          profileId,
        },
      );
      if (
        requestID !== authorFollowRequest.current ||
        !isActiveVideo(targetVideoID) ||
        accountUIDRef.current !== viewerUID ||
        profileRef.current !== viewerProfile
      ) {
        return;
      }
      setAuthorFollowing(data.following);
    } catch (err) {
      if (isActiveVideo(targetVideoID) && accountUIDRef.current === viewerUID) {
        setActionNote(err instanceof ApiError ? err.message : "关注失败");
      }
    } finally {
      if (requestID === authorFollowRequest.current) {
        authorFollowBusyRef.current = false;
        setAuthorFollowBusy(false);
      }
    }
  }

  async function hideVideo() {
    if (!current) {
      navigate(`/login?next=${encodeURIComponent(returnPath)}`);
      return;
    }
    const targetID = video.id;
    try {
      await request(`/api/videos/${targetID}/not-interested`, {
        method: "POST",
        token: current.token,
        profileId,
      });
      if (!isActiveVideo(targetID)) return;
      setActionNote("已减少这类内容");
    } catch (err) {
      if (isActiveVideo(targetID)) {
        setActionNote(err instanceof ApiError ? err.message : "操作失败");
      }
    }
  }

  function updateLocalCommentCount(targetID: number, delta: number) {
    setDetail((prev) => {
      if (!prev || prev.video.id !== targetID) return prev;
      const local = {
        ...prev.local,
        comments: Math.max(0, prev.local.comments + delta),
      };
      return { ...prev, local, combined: combine(local, prev.source.stats) };
    });
  }

  async function reloadThread(targetID = video.id) {
    if (!isActiveVideo(targetID)) return;
    const requestID = ++commentsRequest.current;
    const data = await request<{ comments: Comment[]; total: number }>(
      `/api/videos/${targetID}/comments?page=1&page_size=20&sort=${sortBy}`,
      current ? { token: current.token, profileId } : {},
    );
    if (!isActiveVideo(targetID) || requestID !== commentsRequest.current) return;
    setComments(data.comments ?? []);
    setCommentTotal(data.total ?? 0);
    setCommentPage(1);
  }

  async function submitComment(e: FormEvent) {
    e.preventDefault();
    if (!current || !commentText.trim() || commentBusy) return;
    const targetID = video.id;
    setCommentBusy(true);
    setCommentError("");
    try {
      await request(`/api/videos/${targetID}/comments`, {
        method: "POST",
        token: current.token,
        profileId,
        body: { content: commentText.trim() },
      });
      if (!isActiveVideo(targetID)) return;
      setCommentText("");
      if (id) saveDraft(id, "");
      await reloadThread(targetID);
      if (!isActiveVideo(targetID)) return;
      updateLocalCommentCount(targetID, 1);
    } catch (err) {
      if (isActiveVideo(targetID)) {
        setCommentError(err instanceof ApiError ? err.message : "评论失败");
      }
    } finally {
      setCommentBusy(false);
    }
  }

  async function submitReply(e: FormEvent, parent: Comment) {
    e.preventDefault();
    if (!current || !replyText.trim() || replyBusy) return;
    const targetID = video.id;
    setReplyBusy(true);
    setReplyError("");
    try {
      await request(`/api/videos/${targetID}/comments`, {
        method: "POST",
        token: current.token,
        profileId,
        body: { content: replyText.trim(), parent_id: parent.id },
      });
      if (!isActiveVideo(targetID)) return;
      setReplyText("");
      setReplyTo(null);
      await reloadThread(targetID);
      if (!isActiveVideo(targetID)) return;
      updateLocalCommentCount(targetID, 1);
    } catch (err) {
      if (isActiveVideo(targetID)) {
        setReplyError(err instanceof ApiError ? err.message : "回复失败");
      }
    } finally {
      setReplyBusy(false);
    }
  }

  async function toggleCommentLike(comment: Comment) {
    if (!current) {
      navigate(`/login?next=${encodeURIComponent(returnPath)}`);
      return;
    }
    if (commentLikeBusy.current.has(comment.id)) return;
    commentLikeBusy.current.add(comment.id);
    setLikingComments(new Set(commentLikeBusy.current));
    const targetID = video.id;
    try {
      const data = await request<{ liked: boolean; likes: number }>(
        `/api/comments/${comment.id}/like`,
        { method: "POST", token: current.token, profileId },
      );
      if (!isActiveVideo(targetID)) return;
      setComments((prev) =>
        prev.map((c) => (c.id === comment.id ? { ...c, liked: data.liked, likes: data.likes } : c)),
      );
    } catch (err) {
      if (isActiveVideo(targetID)) {
        setCommentError(err instanceof ApiError ? err.message : "点赞失败");
      }
    } finally {
      commentLikeBusy.current.delete(comment.id);
      setLikingComments(new Set(commentLikeBusy.current));
    }
  }

  async function removeComment(comment: Comment) {
    if (!current || !window.confirm("删除这条评论？")) return;
    const targetID = video.id;
    const removedCount = 1 + comments.filter((c) => c.parent_id === comment.id).length;
    try {
      await request(`/api/comments/${comment.id}`, {
        method: "DELETE",
        token: current.token,
        profileId,
      });
      if (!isActiveVideo(targetID)) return;
      await reloadThread(targetID);
      if (!isActiveVideo(targetID)) return;
      const fresh = await request<VideoDetail>(`/api/videos/${targetID}`, {
        cache: "no-store",
      }).catch(() => null);
      if (!isActiveVideo(targetID)) return;
      if (fresh) {
        setDetail((prev) =>
          prev && prev.video.id === targetID
            ? { ...prev, local: fresh.local, combined: fresh.combined }
            : prev,
        );
      } else {
        updateLocalCommentCount(targetID, -removedCount);
      }
    } catch (err) {
      if (isActiveVideo(targetID)) {
        setCommentError(err instanceof ApiError ? err.message : "删除失败");
      }
    }
  }

  async function loadMoreComments() {
    if (commentMoreBusy || commentMoreRef.current) return;
    const targetID = video.id;
    const requestID = commentsRequest.current;
    const next = commentPage + 1;
    commentMoreRef.current = true;
    setCommentMoreBusy(true);
    try {
      const data = await request<{ comments: Comment[]; total: number }>(
        `/api/videos/${targetID}/comments?page=${next}&page_size=20&sort=${sortBy}`,
        current ? { token: current.token, profileId } : {},
      );
      if (!isActiveVideo(targetID) || requestID !== commentsRequest.current) return;
      setComments((prev) => [...prev, ...(data.comments ?? [])]);
      setCommentTotal(data.total ?? commentTotal);
      setCommentPage(next);
    } catch {
      // keep the current page on failure
    } finally {
      if (requestID === commentsRequest.current) {
        commentMoreRef.current = false;
        setCommentMoreBusy(false);
      }
    }
  }

  async function loadMoreSourceComments() {
    if (sourceCommentsBusy || sourceCommentsMoreRef.current) return;
    const targetID = video.id;
    sourceCommentsMoreRef.current = true;
    setSourceCommentsBusy(true);
    try {
      const next = sourceCommentPage + 1;
      const data = await request<{ items: SourceComment[] }>(
        `/api/videos/${targetID}/source-comments?page=${next}`,
      );
      if (!isActiveVideo(targetID)) return;
      const batch = data.items ?? [];
      setSourceComments((prev) => [...prev, ...batch]);
      setSourceCommentPage(next);
      setSourceCommentsDone(batch.length < 20);
      setSourceCommentsError("");
    } catch {
      if (isActiveVideo(targetID)) setSourceCommentsError("源评论暂时无法读取");
    } finally {
      if (isActiveVideo(targetID)) {
        sourceCommentsMoreRef.current = false;
        setSourceCommentsBusy(false);
      }
    }
  }

  async function addAlternateSource(e: FormEvent) {
    e.preventDefault();
    if (!current || !altURL.trim()) return;
    setAltBusy(true);
    setAltError("");
    const targetID = video.id;
    try {
      const data = await request<{ source: { id: number; platform: string; video_id: string; source_url: string } }>(
        `/api/videos/${targetID}/sources`,
        { method: "POST", token: current.token, profileId, body: { url: altURL.trim() } },
      );
      if (!isActiveVideo(targetID)) return;
      setDetail((prev) =>
        prev && prev.video.id === targetID
          ? { ...prev, alternate_sources: [...(prev.alternate_sources ?? []), data.source] }
          : prev,
      );
      setAltURL("");
      setActionNote("已添加备用源");
    } catch (err) {
      if (isActiveVideo(targetID)) {
        setAltError(err instanceof ApiError ? err.message : "添加失败");
      }
    } finally {
      setAltBusy(false);
    }
  }

  async function removeAlternateSource(sourceID: number) {
    if (!current || !window.confirm("移除这个备用源？对应清晰度会一起消失。")) return;
    const targetID = video.id;
    try {
      await request(`/api/videos/${targetID}/sources/${sourceID}`, {
        method: "DELETE",
        token: current.token,
        profileId,
      });
      if (!isActiveVideo(targetID)) return;
      setDetail((prev) =>
        prev && prev.video.id === targetID
          ? {
              ...prev,
              alternate_sources: (prev.alternate_sources ?? []).filter((item) => item.id !== sourceID),
            }
          : prev,
      );
      setActionNote("已移除备用源");
    } catch (err) {
      if (isActiveVideo(targetID)) {
        setAltError(err instanceof ApiError ? err.message : "移除失败");
      }
    }
  }

  function saveDanmakuSettings(patch: Record<string, unknown>) {
    if (!current) return Promise.resolve();
    const token = current.token;
    danmakuSaveQueue.current = { ...danmakuSaveQueue.current, ...patch };
    if (!danmakuSavePromise.current) {
      danmakuSavePromise.current = (async () => {
        try {
          while (Object.keys(danmakuSaveQueue.current).length > 0) {
            const body = danmakuSaveQueue.current;
            danmakuSaveQueue.current = {};
            const data = await request<{ account: Account }>("/api/me/settings", {
              method: "PATCH",
              token,
              profileId,
              body,
            });
            if (Object.keys(danmakuSaveQueue.current).length === 0) {
              setAccount(data.account);
            }
          }
        } catch (err) {
          danmakuSaveQueue.current = {};
          setActionNote(err instanceof ApiError ? err.message : "弹幕设置保存失败");
          void refresh();
        } finally {
          danmakuSavePromise.current = null;
        }
      })();
    }
    return danmakuSavePromise.current;
  }

  function toggleDanmaku() {
    const next = !danmakuOn;
    setDanmakuOn(next);
    void saveDanmakuSettings({ danmaku_enabled: next });
  }

  function changeDanmakuOpacity(value: number) {
    setDanmakuOpacity(value);
    if (opacityTimer.current) window.clearTimeout(opacityTimer.current);
    opacityTimer.current = window.setTimeout(() => {
      void saveDanmakuSettings({ danmaku_opacity: value });
    }, 350);
  }

  async function addEmojiToMine(emoji: Emoji) {
    if (!current || emoji.is_mine || addingEmojiId === emoji.id) return;
    const uid = current.account.uid;
    const targetProfile = profileId;
    setAddingEmojiId(emoji.id);
    try {
      const data = await request<{ emoji: Emoji }>("/api/emojis", {
        method: "POST",
        token: current.token,
        profileId,
        body: { name: emoji.name, url: emoji.url, is_public: false },
      });
      if (accountUIDRef.current !== uid || profileRef.current !== targetProfile) return;
      setEmojis((prev) => [data.emoji, ...prev.filter((item) => item.name !== data.emoji.name)]);
      toast.show(`已添加表情 :${emoji.name}:`);
    } catch (err) {
      if (accountUIDRef.current === uid && profileRef.current === targetProfile) {
        toast.showError(err instanceof ApiError ? err.message : "添加表情失败");
      }
    } finally {
      setAddingEmojiId(null);
    }
  }

  function insertEmoji(target: "comment" | "reply", name: string) {
    const token = `:${name}: `;
    if (target === "comment") {
      setCommentText((prev) => `${prev}${prev && !prev.endsWith(" ") ? " " : ""}${token}`);
    } else {
      setReplyText((prev) => `${prev}${prev && !prev.endsWith(" ") ? " " : ""}${token}`);
    }
  }

  const topComments = comments.filter((c) => c.parent_id === null);
  const repliesOf = (id: number) => comments.filter((c) => c.parent_id === id);

  function renderComment(c: Comment, reply = false) {
    return (
      <article
        key={c.id}
        id={`comment-${c.id}`}
        className={reply ? "comment-item comment-reply-item" : "comment-item"}
        data-target={c.id === targetComment ? "true" : undefined}
      >
        <Avatar name={c.author_name} size={reply ? 26 : 32} />
        <div className="comment-body">
          <div className="comment-meta">
            <Link to={`/u/${c.author_uid}`} className="comment-author">
              {c.author_name}
            </Link>
            <time dateTime={c.created_at} title={new Date(c.created_at).toLocaleString("zh-CN")}>
              {formatRelativeTime(c.created_at)}
            </time>
            {c.author_location && (
              <span className="comment-location">{c.author_location}</span>
            )}
            {c.author_ip_location && (
              <span className="comment-location">IP 属地：{c.author_ip_location}</span>
            )}
          </div>
          <CommentText
            content={c.content}
            emojis={emojis}
            onAddEmoji={current ? addEmojiToMine : undefined}
            addingEmojiId={addingEmojiId}
          />
          <div className="comment-actions">
            <button
              type="button"
              className="comment-like"
              data-active={c.liked}
              disabled={likingComments.has(c.id)}
              onClick={() => toggleCommentLike(c)}
              aria-label={c.liked ? "取消点赞" : "点赞"}
            >
              <Heart size={12} strokeWidth={1.8} />
              {c.likes > 0 ? c.likes : "赞"}
            </button>
            {!reply && (
              <button
                type="button"
                className="comment-reply"
                onClick={() => {
                  setReplyTo(replyTo === c.id ? null : c.id);
                  setReplyText("");
                  setReplyError("");
                }}
              >
                回复
              </button>
            )}
            {!c.is_mine && (
              <button
                type="button"
                className="comment-reply"
                onClick={() => setReportTarget({ type: "comment", id: c.id })}
              >
                举报
              </button>
            )}
            {c.is_mine && (
              <button
                type="button"
                className="comment-delete"
                onClick={() => removeComment(c)}
                aria-label="删除评论"
              >
                <Trash2 size={12} strokeWidth={1.7} />
                删除
              </button>
            )}
          </div>
          {!reply && replyTo === c.id && (
            <form className="reply-form" onSubmit={(e) => submitReply(e, c)}>
              <textarea
                className="textarea"
                value={replyText}
                onChange={(e) => setReplyText(e.target.value)}
                placeholder={`回复 ${c.author_name}`}
                aria-label="回复内容"
                maxLength={1000}
                rows={2}
                autoFocus
                onKeyDown={(e) => {
                  if (e.key === "Escape" && !e.nativeEvent.isComposing) {
                    e.preventDefault();
                    setReplyTo(null);
                    setReplyError("");
                    return;
                  }
                  submitOnModEnter(e);
                }}
              />
              <ErrorLine>{replyError}</ErrorLine>
              <div className="reply-foot">
                <div className="comment-form-tools">
                  <EmojiPicker emojis={emojis} onPick={(name) => insertEmoji("reply", name)} />
                  <span className="hint">{replyText.length} / 1000</span>
                </div>
                <div style={{ display: "flex", gap: 8 }}>
                  <button
                    type="button"
                    className="btn btn-quiet"
                    onClick={() => {
                      setReplyTo(null);
                      setReplyError("");
                    }}
                  >
                    取消
                  </button>
                  <button className="btn btn-primary" disabled={replyBusy || !replyText.trim()}>
                    {replyBusy ? "发送中" : "回复"}
                  </button>
                </div>
              </div>
            </form>
          )}
          {!reply && repliesOf(c.id).length > 0 && (
            <div className="reply-list">{repliesOf(c.id).map((r) => renderComment(r, true))}</div>
          )}
        </div>
      </article>
    );
  }

  const sourceLink = isSafeHttpUrl(video.source_url) ? video.source_url : "";
  const musicLink = isSafeHttpUrl(source.music_url) ? source.music_url : "";
  const sourceAvatar = isSafeHttpUrl(source.author_avatar) ? source.author_avatar : "";

  return (
    <div className={theaterActive ? "watch watch-theater" : "watch"}>
      {toast.node}
      {isVideo ? (
        <>
          <div className="player-frame">
            <Suspense fallback={<div className="player-loading">正在装载播放器</div>}>
              {selected ? (
                <Player
                  key={`${selected.quality}-${playerVersion}`}
                  src={src}
                  mode="direct"
                  poster={video.cover_url ?? undefined}
                  videoRef={videoRef}
                  danmaku={visibleDanmaku}
                  danmakuEnabled={danmakuOn}
                  danmakuOpacity={danmakuOpacity}
                  startTime={startTime}
                  autoplay={autoplay}
                  onError={() => setPlaybackError(true)}
                />
              ) : selectedHls ? (
                <Player
                  key={`hls-${selectedHls.quality}-${playerVersion}`}
                  src={`/api/stream/${video.id}/${encodeURIComponent(selectedHls.quality)}/video`}
                  mode="hls"
                  poster={video.cover_url ?? undefined}
                  videoRef={videoRef}
                  danmaku={visibleDanmaku}
                  danmakuEnabled={danmakuOn}
                  danmakuOpacity={danmakuOpacity}
                  startTime={startTime}
                  autoplay={autoplay}
                  onError={() => setPlaybackError(true)}
                />
              ) : hasDash ? (
                <Player
                  key={`dash-${playerVersion}`}
                  src={`/api/manifest/${video.id}.mpd`}
                  mode="dash"
                  poster={video.cover_url ?? undefined}
                  videoRef={videoRef}
                  danmaku={visibleDanmaku}
                  danmakuEnabled={danmakuOn}
                  danmakuOpacity={danmakuOpacity}
                  startTime={startTime}
                  autoplay={autoplay}
                  onError={() => setPlaybackError(true)}
                />
              ) : (
                <div className="player-loading">没有可用的播放流</div>
              )}
            </Suspense>
            {playbackError && (
              <div className="player-error">
                <p>播放失败，源可能暂时不可用。</p>
                <button
                  className="btn"
                  onClick={() => {
                    setPlaybackError(false);
                    setPlayerVersion((v) => v + 1);
                  }}
                >
                  重试
                </button>
              </div>
            )}
          </div>

          <div className="danmaku-bar">
            <button
              type="button"
              className="btn btn-quiet"
              data-active={danmakuOn}
              onClick={toggleDanmaku}
            >
              {danmakuOn ? "弹幕开" : "弹幕关"}
            </button>
            <form
              className="danmaku-form"
              onSubmit={async (e) => {
                e.preventDefault();
                if (!current) {
                  navigate(`/login?next=${encodeURIComponent(returnPath)}`);
                  return;
                }
                const content = danmakuText.trim();
                if (!content || danmakuBusyRef.current) return;
                const targetID = video.id;
                const requestID = ++danmakuRequest.current;
                danmakuBusyRef.current = true;
                setDanmakuBusy(true);
                try {
                  const data = await request<{ danmaku: Danmaku }>(
                    `/api/videos/${targetID}/danmaku`,
                    {
                      method: "POST",
                      token: current.token,
                      profileId,
                      body: {
                        time_seconds: videoRef.current?.currentTime ?? 0,
                        content,
                        color: "#ffffff",
                        mode: "scroll",
                      },
                    },
                  );
                  if (requestID !== danmakuRequest.current || !isActiveVideo(targetID)) return;
                  setDanmaku((prev) => [...prev, data.danmaku].sort((a, b) => a.time_seconds - b.time_seconds));
                  setDanmakuText("");
                } catch (err) {
                  if (requestID === danmakuRequest.current && isActiveVideo(targetID)) {
                    setActionNote(err instanceof ApiError ? err.message : "弹幕发送失败");
                  }
                } finally {
                  if (requestID === danmakuRequest.current) {
                    danmakuBusyRef.current = false;
                    setDanmakuBusy(false);
                  }
                }
              }}
            >
              <input
                value={danmakuText}
                onChange={(e) => setDanmakuText(e.target.value)}
                placeholder={current ? "发一条弹幕，回车发送" : "登录后发弹幕"}
                aria-label="弹幕内容"
                maxLength={100}
                disabled={!current}
              />
              <button className="btn btn-quiet" disabled={!current || danmakuBusy || !danmakuText.trim()}>
                <Send size={13} strokeWidth={1.8} />
                发送
              </button>
            </form>
            <span className="hint num">{visibleDanmaku.length} 条</span>
            <button
              type="button"
              className="btn btn-quiet"
              onClick={() => setDanmakuListOpen((v) => !v)}
            >
              {danmakuListOpen ? "收起弹幕" : "弹幕列表"}
            </button>
            <button
              type="button"
              className="btn btn-quiet"
              data-active={danmakuSettingsOpen}
              onClick={() => setDanmakuSettingsOpen((v) => !v)}
            >
              {danmakuSettingsOpen ? "收起设置" : "弹幕设置"}
            </button>
          </div>
          {danmakuSettingsOpen && (
            <div className="inline-settings">
              <div className="inline-setting-row">
                <span>透明度 {Math.round(danmakuOpacity * 100)}%</span>
                <input
                  type="range"
                  min={0.2}
                  max={1}
                  step={0.05}
                  value={danmakuOpacity}
                  onChange={(e) => changeDanmakuOpacity(Number(e.target.value))}
                  aria-label="弹幕透明度"
                />
              </div>
              <div className="inline-setting-row">
                <span>显示密度</span>
                <select
                  className="select"
                  value={danmakuDensity}
                  onChange={(e) => {
                    const value = Number(e.target.value);
                    setDanmakuDensity(value);
                    void saveDanmakuSettings({ danmaku_density: value });
                  }}
                  aria-label="弹幕密度"
                >
                  <option value={1}>全部</option>
                  <option value={0.75}>较多</option>
                  <option value={0.5}>一半</option>
                  <option value={0.25}>较少</option>
                </select>
              </div>
              <div className="inline-setting-row inline-setting-column">
                <span>屏蔽词（一行一个）</span>
                <textarea
                  className="textarea"
                  rows={2}
                  value={danmakuBlockWords}
                  onChange={(e) => setDanmakuBlockWords(e.target.value)}
                  placeholder={"剧透\n引战"}
                  aria-label="弹幕屏蔽词"
                />
                <button
                  type="button"
                  className="btn btn-quiet"
                  onClick={() =>
                    void saveDanmakuSettings({
                      danmaku_block_words: danmakuBlockWords
                        .split("\n")
                        .map((word) => word.trim())
                        .filter(Boolean),
                    }).then(() => setActionNote("弹幕屏蔽词已保存"))
                  }
                >
                  保存屏蔽词
                </button>
              </div>
            </div>
          )}
          {danmakuListOpen && (
            <div className="danmaku-list">
              {danmaku.length === 0 ? (
                <p className="hint">还没有弹幕。</p>
              ) : (
                allDanmaku.slice(0, 200).map((item) => (
                  <div className="danmaku-row" key={`${item.source ? "src" : "local"}-${item.id}`}>
                    <span className="num">
                      {duration(item.time_seconds)}
                      {item.source ? " · 源" : ""}
                    </span>
                    <span className="danmaku-text">{item.content}</span>
                    {current && !item.source && (
                      <button
                        type="button"
                        className="comment-reply"
                        onClick={() => setReportTarget({ type: "danmaku", id: item.id })}
                      >
                        举报
                      </button>
                    )}
                  </div>
                ))
              )}
            </div>
          )}

        </>
      ) : (
        <div className="post-head">
          {video.cover_url && (
            <img
              className="post-cover"
              src={video.cover_url}
              alt=""
              decoding="async"
              referrerPolicy="no-referrer"
            />
          )}
          <div className="post-head-inner">
            <span className="kicker">{video.content_type === "image_text" ? "图文" : "文字"}</span>
            <h1>{video.title}</h1>
            <div className="post-meta">
              <Link to={`/u/${video.uploader_uid}`}>{video.author_name ?? "未知作者"}</Link>
              <span className="num">{new Date(video.created_at).toLocaleDateString("zh-CN")}</span>
              {current?.account.uid === video.uploader_uid && (
                <>
                  <Link to={`/publish/post/${video.id}`} className="stats-link">
                    <Pencil size={12} strokeWidth={1.7} />
                    编辑
                  </Link>
                  <Link to={`/v/${video.id}/stats`} className="stats-link">
                    <BarChart3 size={12} strokeWidth={1.7} />
                    数据
                  </Link>
                </>
              )}
            </div>
            {video.description && <p className="post-lead">{video.description}</p>}
          </div>
        </div>
      )}

      <div className="watch-grid">
        <div className="watch-body">
          {isVideo && (
            <>
              <div className="watch-line">
                <span className="tag tag-source">源平台</span>
                <span className="tag tag-local">本站</span>
                {video.source_platform && <span className="tag">{video.source_platform}</span>}
                <span className="num" style={{ color: "var(--ink-4)", fontSize: 11 }}>
                  #{video.id} · {duration(video.duration_seconds)}
                </span>
                <button
                  type="button"
                  className="theater-toggle"
                  data-active={theaterActive}
                  aria-pressed={theaterActive}
                  onClick={() => setTheater((value) => !value)}
                  title="隐藏侧栏，让简介和评论区铺满（T）"
                >
                  {theaterActive ? (
                    <Minimize2 size={13} strokeWidth={1.8} />
                  ) : (
                    <Maximize2 size={13} strokeWidth={1.8} />
                  )}
                  {theaterActive ? "退出剧场" : "剧场模式"}
                </button>
              </div>
              <h1>{video.title}</h1>
              <div className="watch-byline">
                <Link to={`/u/${video.uploader_uid}`} className="author-link">
                  {video.author_name ?? "未知作者"}
                </Link>
                {current && current.account.uid !== video.uploader_uid && (
                  <button
                    type="button"
                    className="watch-follow-btn"
                    data-active={authorFollowing}
                    disabled={authorFollowBusy}
                    onClick={() => toggleAuthorFollow(video.uploader_uid)}
                  >
                    {authorFollowing ? (
                      <UserCheck size={13} strokeWidth={1.7} />
                    ) : (
                      <UserPlus size={13} strokeWidth={1.7} />
                    )}
                    {authorFollowing ? "已关注" : "关注"}
                  </button>
                )}
                {sourceLink && (
                  <a href={sourceLink} target="_blank" rel="noreferrer noopener">
                    源站页面
                    <ExternalLink size={12} strokeWidth={1.7} />
                  </a>
                )}
                <span className="num">{new Date(video.created_at).toLocaleDateString("zh-CN")}</span>
                {current?.account.uid === video.uploader_uid && (
                  <>
                    <Link to={`/publish/video/${video.id}`} className="stats-link">
                      <Pencil size={12} strokeWidth={1.7} />
                      编辑
                    </Link>
                    <Link to={`/v/${video.id}/stats`} className="stats-link">
                      <BarChart3 size={12} strokeWidth={1.7} />
                      数据
                    </Link>
                  </>
                )}
              </div>
              {(video.tags ?? []).length > 0 && (
                <div className="detail-tags" aria-label="标签">
                  {(video.tags ?? []).map((tag) => (
                    <Link key={tag} to={`/?tag=${encodeURIComponent(tag)}`} className="tag">
                      #{tag}
                    </Link>
                  ))}
                </div>
              )}
            </>
          )}

          <div className="watch-actions">
            <button
              className="action-btn"
              data-active={viewer?.liked === true}
              disabled={reacting !== ""}
              onClick={() => react("like")}
            >
              <Heart size={17} strokeWidth={1.8} />
              点赞
              <span className="num">{count(local.likes)}</span>
            </button>
            <button
              className="action-btn"
              data-active={viewer?.favorited === true}
              disabled={reacting !== ""}
              onClick={() => react("favorite")}
            >
              <Star size={17} strokeWidth={1.8} />
              收藏
              <span className="num">{count(local.favorites)}</span>
            </button>
            <button className="action-btn" disabled={reacting !== ""} onClick={() => react("coin")}>
              <CircleDollarSign size={17} strokeWidth={1.8} />
              投币
              <span className="num">{count(local.coins)}</span>
            </button>
            <button className="action-btn" disabled={reacting !== ""} onClick={() => react("share")}>
              <Share2 size={17} strokeWidth={1.8} />
              转发
              <span className="num">{count(local.shares)}</span>
            </button>
            <button
              className="action-btn action-muted"
              onClick={hideVideo}
              title="减少这类内容的推送，只影响你的推荐"
            >
              <EyeOff size={17} strokeWidth={1.8} />
              不感兴趣
            </button>
            <button
              className="action-btn action-muted"
              onClick={() => setReportTarget({ type: "video", id: video.id })}
              title="举报这个稿件"
            >
              <Flag size={17} strokeWidth={1.8} />
              举报
            </button>
            {actionNote && (
              <span className="action-note" role="status">
                {actionNote}
              </span>
            )}
          </div>

          {isVideo && video.description && <p className="watch-desc">{video.description}</p>}

          {!isVideo && detail.body_html && (
            <div className="prose" dangerouslySetInnerHTML={{ __html: detail.body_html }} />
          )}

          <section className="stats-board" data-single={!isVideo}>
            {isVideo && <StatsColumn label="源平台" tone="source" stats={source.stats} />}
            <StatsColumn label="本站" tone="local" stats={local} />
            {isVideo && <StatsColumn label="合计" tone="ink" stats={combined} />}
          </section>

          <p className="hint" style={{ marginTop: 10 }}>
            {isVideo ? "源平台数字只读，缺失字段显示 --。" : "只统计本站互动。"}
          </p>

          <section className="comments">
            <div className="comments-head">
              <h2>
                <MessageCircle size={18} strokeWidth={1.8} />
                评论
                <span className="num">{commentTotal}</span>
              </h2>
              <div className="comment-sort" role="group" aria-label="评论排序">
                <button
                  data-active={sortBy === "new"}
                  onClick={() => {
                    setSortBy("new");
                    setReplyTo(null);
                  }}
                >
                  最新
                </button>
                <button data-active={sortBy === "hot"} onClick={() => setSortBy("hot")}>
                  最热
                </button>
              </div>
            </div>

            {current ? (
              <form className="comment-form" onSubmit={submitComment}>
                <textarea
                  className="textarea"
                  value={commentText}
                  onChange={(e) => {
                    setCommentText(e.target.value);
                    if (id) saveDraft(id, e.target.value);
                  }}
                  placeholder="说点什么，别吵架"
                  aria-label="写评论"
                  maxLength={1000}
                  rows={3}
                  onKeyDown={submitOnModEnter}
                />
                <div className="comment-form-foot">
                  <div className="comment-form-tools">
                    <EmojiPicker emojis={emojis} onPick={(name) => insertEmoji("comment", name)} />
                    <span className="hint comment-shortcut-hint">Ctrl / ⌘ + Enter 发送</span>
                    <span className="hint">{commentText.length} / 1000</span>
                  </div>
                  <button className="btn btn-primary" disabled={commentBusy || !commentText.trim()}>
                    <Send size={14} strokeWidth={1.8} />
                    {commentBusy ? "发送中" : "发表评论"}
                  </button>
                </div>
                {commentError && <p className="error-text">{commentError}</p>}
              </form>
            ) : (
              <div className="comment-login">
                <span>登录后可以点赞、评论和收藏。</span>
                <Link
                  to={`/login?next=${encodeURIComponent(returnPath)}`}
                  className="btn"
                >
                  去登录
                </Link>
              </div>
            )}

            <div className="comment-list">
              {topComments.length === 0 && <p className="hint">还没有评论。</p>}
              {topComments.map((c) => renderComment(c))}
              {comments.length < commentTotal && (
                <button className="btn btn-quiet" disabled={commentMoreBusy} onClick={loadMoreComments}>
                  {commentMoreBusy ? "正在读取" : "加载更多"}
                </button>
              )}
            </div>

            {detail?.video.source_platform === "bilibili" && (
              <div className="source-comments">
                <div className="source-comments-head">
                  <h3>源评论（B 站）</h3>
                  <span className="hint">来自源平台公开接口</span>
                </div>
                {sourceCommentsError && <p className="hint">{sourceCommentsError}</p>}
                {sourceComments.map((item) => (
                  <div className="source-comment" key={item.id}>
                    <div className="source-comment-head">
                      <AvatarImage
                        className="source-comment-avatar"
                        fallbackClassName="source-comment-avatar source-comment-avatar-fallback"
                        name={item.author}
                        src={item.avatar || null}
                      />
                      <div className="comment-meta">
                        <strong>{item.author}</strong>
                        <time
                          dateTime={item.created_at}
                          title={new Date(item.created_at).toLocaleString("zh-CN")}
                        >
                          {formatRelativeTime(item.created_at)} · {item.likes} 赞
                        </time>
                      </div>
                    </div>
                    <p>{item.content}</p>
                  </div>
                ))}
                {!sourceCommentsError && !sourceCommentsBusy && sourceComments.length === 0 && (
                  <p className="hint">还没有读取到源评论。</p>
                )}
                {sourceComments.length > 0 && !sourceCommentsDone && (
                  <button
                    className="btn btn-quiet"
                    disabled={sourceCommentsBusy}
                    onClick={loadMoreSourceComments}
                  >
                    {sourceCommentsBusy ? "正在读取" : "加载更多源评论"}
                  </button>
                )}
              </div>
            )}
          </section>
        </div>

        <aside className="watch-side">
          {isVideo && (
            <div className="side-block">
              <div className="side-title">
                <span className="kicker">清晰度</span>
                <span className="num" style={{ fontSize: 10, color: "var(--ink-4)" }}>
                  {streams.length} 路
                </span>
              </div>
              <div className="quality-list">
                {streams.map((s) => {
                  const usable = (s.mode === "direct" || s.mode === "hls") && s.available;
                  const active =
                    s.mode === "direct"
                      ? s.quality === selected?.quality
                      : s.mode === "hls"
                        ? !selected && s.quality === selectedHls?.quality
                        : false;
                  return (
                    <button
                      key={`${s.quality}-${s.mode}`}
                      className="quality-item"
                      data-active={active}
                      disabled={!usable}
                      onClick={() => {
                        setQuality(s.quality);
                        try {
                          localStorage.setItem("hili.quality.v1", s.quality);
                        } catch {
                          // private mode may block storage
                        }
                      }}
                      title={usable ? s.quality : "由播放器自适应切换"}
                    >
                      <span className="num">{s.quality}</span>
                      <span>{s.mode === "dash" ? "DASH" : s.mode === "hls" ? "HLS" : "直链"}</span>
                    </button>
                  );
                })}
                {streams.length === 0 && <span className="hint">没有可用流</span>}
              </div>
              {direct.length === 0 && hlsStreams.length === 0 && hasDash && (
                <p className="hint" style={{ marginTop: 8 }}>
                  DASH 自适应流，清晰度在播放器菜单里切换。
                </p>
              )}
            </div>
          )}

          {related.length > 0 && (
            <div className="side-block">
              <div className="side-title">
                <span className="kicker">相关推荐</span>
              </div>
              <div className="related-list">
                {related.map((v) => (
                  <Link key={v.id} to={`/v/${v.id}`} className="related-item">
                    <div className="related-thumb">
                      {v.cover_url ? (
                        <img src={v.cover_url} alt="" loading="lazy" decoding="async" referrerPolicy="no-referrer" />
                      ) : (
                        <Play size={16} strokeWidth={1.5} />
                      )}
                    </div>
                    <div>
                      <h4>{v.title}</h4>
                      <span>
                        {v.author_name ?? "未知作者"} · {views(v.views)} 次播放
                      </span>
                    </div>
                  </Link>
                ))}
              </div>
            </div>
          )}

          {isVideo && (
            <div className="side-block">
              <div className="side-title">
                <span className="kicker">源信息</span>
              </div>
              {sourceAvatar && (
                <div className="source-author">
                  <img
                    src={sourceAvatar}
                    alt=""
                    loading="lazy"
                    decoding="async"
                    referrerPolicy="no-referrer"
                  />
                  <div>
                    <strong>{video.source_author_name ?? "源作者"}</strong>
                    {source.author_bio && <p>{source.author_bio}</p>}
                  </div>
                </div>
              )}
              <div className="side-row">
                <span>源站</span>
                <span className="value">{video.source_platform ?? "--"}</span>
              </div>
              <div className="side-row">
                <span>源站 ID</span>
                <span className="value">{video.source_video_id ?? "--"}</span>
              </div>
              <div className="side-row">
                <span>作者</span>
                <span className="value">{video.source_author_name ?? "--"}</span>
              </div>
              {musicLink && (
                <div className="side-row">
                  <span>源音乐</span>
                  <a
                    className="value"
                    href={musicLink}
                    target="_blank"
                    rel="noreferrer noopener"
                  >
                    打开
                  </a>
                </div>
              )}
              <div className="side-row">
                <span>抓取时间</span>
                <span className="value">
                  {source.fetched_at ? new Date(source.fetched_at).toLocaleDateString("zh-CN") : "--"}
                </span>
              </div>
              {current?.account.uid === video.uploader_uid && (
                <div className="alt-source">
                  <span className="kicker">备用源</span>
                  {(detail.alternate_sources ?? []).map((item) => (
                    <div className="alt-source-row" key={item.id}>
                      <span>{item.platform}</span>
                      <button
                        type="button"
                        className="btn btn-quiet"
                        onClick={() => removeAlternateSource(item.id)}
                      >
                        移除
                      </button>
                    </div>
                  ))}
                  {parsingDisabled ? (
                    <p className="hint">本站暂时关闭了源解析，暂时不能添加备用源。</p>
                  ) : (
                    <form onSubmit={addAlternateSource}>
                      <input
                        className="input"
                        value={altURL}
                        onChange={(e) => setAltURL(e.target.value)}
                        placeholder="另一个平台的链接"
                        aria-label="备用源链接"
                      />
                      <ErrorLine>{altError}</ErrorLine>
                      <button className="btn" disabled={altBusy || !altURL.trim()}>
                        {altBusy ? "解析中" : "添加"}
                      </button>
                    </form>
                  )}
                </div>
              )}
            </div>
          )}
        </aside>
      </div>
      {reportTarget && (
        <ReportDialog
          targetType={reportTarget.type}
          targetId={reportTarget.id}
          onClose={() => setReportTarget(null)}
        />
      )}
    </div>
  );
}

function StatsColumn({
  label,
  tone,
  stats,
}: {
  label: string;
  tone: "source" | "local" | "ink";
  stats: SourceStats | LocalStats | null;
}) {
  const get = (key: keyof LocalStats): number | null => {
    if (!stats) return null;
    const raw = stats as unknown as Record<string, number | null>;
    const aliases: Record<keyof LocalStats, keyof SourceStats> = {
      likes: "like",
      comments: "comment",
      favorites: "favorite",
      coins: "coin",
      shares: "share",
      views: "view",
    };
    const direct = raw[key];
    if (typeof direct === "number" || direct === null) return direct;
    return raw[aliases[key]] ?? null;
  };

  const rows: { label: string; key: keyof LocalStats }[] = [
    { label: "播放", key: "views" },
    { label: "点赞", key: "likes" },
    { label: "评论", key: "comments" },
    { label: "收藏", key: "favorites" },
    { label: "投币", key: "coins" },
    { label: "转发", key: "shares" },
  ];

  return (
    <div className="stat-col" data-tone={tone}>
      <div className="stat-col-head">
        <span className="kicker">{label}</span>
      </div>
      <div className="stat-list">
        {rows.map((row) => (
          <div key={row.key}>
            <span>{row.label}</span>
            <strong className="num">{count(get(row.key))}</strong>
          </div>
        ))}
      </div>
    </div>
  );
}
