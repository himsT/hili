import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import {
  ArrowRight,
  ArrowUpRight,
  Bell,
  CheckCircle2,
  FileText,
  History as HistoryIcon,
  Mail,
  MapPin,
  Play,
  Settings as SettingsIcon,
  Star,
  ThumbsUp,
  Upload,
} from "lucide-react";
import { request, type ContinueItem, type ConversationSummary } from "../lib/api";
import { useSession } from "../lib/session";
import { AvatarImage } from "../components/ui";
import { formatDuration } from "../lib/format";
import { useDocumentTitle } from "../lib/title";

type Counts = {
  history: number | null;
  favorites: number | null;
  likes: number | null;
  messages: number | null;
  notifications: number | null;
};

type CountKey = keyof Counts;

const emptyCounts: Counts = {
  history: null,
  favorites: null,
  likes: null,
  messages: null,
  notifications: null,
};

function formatJoined(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return `${date.getFullYear()} 年 ${date.getMonth() + 1} 月加入`;
}

export default function Me() {
  useDocumentTitle("我的");
  const { current, profileId } = useSession();
  const [counts, setCounts] = useState<Counts>(emptyCounts);
  const [failedCounts, setFailedCounts] = useState<Set<CountKey>>(new Set());
  const [recent, setRecent] = useState<ContinueItem[]>([]);
  const [reloadTick, setReloadTick] = useState(0);

  useEffect(() => {
    if (!current) return;
    let alive = true;
    setCounts(emptyCounts);
    setFailedCounts(new Set());
    const opts = { token: current.token, profileId };
    Promise.allSettled([
      request<{ total: number }>("/api/me/history?page=1&page_size=1", opts),
      request<{ total: number }>("/api/me/library?kind=favorite&group=all&page=1&page_size=1", opts),
      request<{ total: number }>("/api/me/library?kind=like&group=all&page=1&page_size=1", opts),
      request<{ items: ConversationSummary[]; unread: number }>("/api/messages", opts),
      request<{ count: number }>("/api/notifications/unread", opts),
      request<{ items: ContinueItem[] }>("/api/me/continue?limit=4", opts),
    ]).then((results) => {
      if (!alive) return;
      const value = <T,>(index: number): T | null => {
        const result = results[index];
        return result.status === "fulfilled" ? (result.value as T) : null;
      };
      const history = value<{ total: number }>(0);
      const favorites = value<{ total: number }>(1);
      const likes = value<{ total: number }>(2);
      const messages = value<{ items: ConversationSummary[]; unread: number }>(3);
      const notifications = value<{ count: number }>(4);
      const continueResult = value<{ items: ContinueItem[] }>(5);
      const failed = new Set<CountKey>();
      if (results[0].status === "rejected") failed.add("history");
      if (results[1].status === "rejected") failed.add("favorites");
      if (results[2].status === "rejected") failed.add("likes");
      if (results[3].status === "rejected") failed.add("messages");
      if (results[4].status === "rejected") failed.add("notifications");
      setFailedCounts(failed);
      setCounts({
        history: history?.total ?? null,
        favorites: favorites?.total ?? null,
        likes: likes?.total ?? null,
        messages: messages ? messages.unread ?? 0 : null,
        notifications: notifications ? notifications.count ?? 0 : null,
      });
      setRecent(continueResult?.items ?? []);
    });
    return () => {
      alive = false;
    };
    // Depend on the token and UID so a refreshed session object does not retrigger the load.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [current?.token, current?.account.uid, profileId, reloadTick]);

  if (!current) return null;
  const account = current.account;
  const location = account.ip_location || account.location_city;
  const joined = formatJoined(account.created_at);
  const emailLabel = account.email
    ? account.email_verified_at
      ? "已验证"
      : "未验证"
    : "未填写";

  const countHint = (key: CountKey, text: (value: number) => string) => {
    if (failedCounts.has(key)) return "暂时读不到";
    if (counts[key] === null) return "正在读取";
    return text(counts[key] as number);
  };
  const metrics = [
    {
      key: "history" as CountKey,
      to: "/history",
      label: "观看历史",
      hint: countHint("history", (v) => `${v} 条记录`),
      value: failedCounts.has("history") ? null : counts.history,
      icon: HistoryIcon,
    },
    {
      key: "favorites" as CountKey,
      to: "/library?kind=favorite",
      label: "收藏",
      hint: countHint("favorites", (v) => `${v} 条收藏`),
      value: failedCounts.has("favorites") ? null : counts.favorites,
      icon: Star,
    },
    {
      key: "likes" as CountKey,
      to: "/library?kind=like",
      label: "点赞",
      hint: countHint("likes", (v) => `${v} 条喜欢`),
      value: failedCounts.has("likes") ? null : counts.likes,
      icon: ThumbsUp,
    },
    {
      key: "messages" as CountKey,
      to: "/messages",
      label: "私信",
      hint: countHint("messages", (v) => (v > 0 ? `${v} 条未读` : "没有未读")),
      value: failedCounts.has("messages") ? null : counts.messages,
      icon: Mail,
      alert: !failedCounts.has("messages") && (counts.messages ?? 0) > 0,
    },
    {
      key: "notifications" as CountKey,
      to: "/notifications",
      label: "通知",
      hint: countHint("notifications", (v) => (v > 0 ? `${v} 条未读` : "都看过了")),
      value: failedCounts.has("notifications") ? null : counts.notifications,
      icon: Bell,
      alert: !failedCounts.has("notifications") && (counts.notifications ?? 0) > 0,
    },
  ];

  return (
    <div className="me-hub">
      <section className="me-hero">
        <div className="me-hero-banner" aria-hidden="true">
          <span className="me-hero-ring" />
          <span className="me-hero-grid" />
        </div>
        <div className="me-hero-body">
          <Link to={`/u/${account.uid}`} className="me-avatar-link" aria-label="打开个人主页">
            <AvatarImage
              className="me-avatar"
              fallbackClassName="me-avatar me-avatar-fallback"
              name={account.username}
              src={account.avatar_url}
              eager
            />
          </Link>
          <div className="me-copy">
            <div className="me-name-row">
              <h1>{account.username}</h1>
              {account.is_admin && <span className="me-badge">管理员</span>}
            </div>
            <p className="me-copy-meta">
              <span>UID {account.uid}</span>
              {location && (
                <span className="me-inline-icon">
                  <MapPin size={12} strokeWidth={1.7} />
                  {location}
                </span>
              )}
              {joined && <span>{joined}</span>}
            </p>
          </div>
          <div className="me-hero-actions">
            <Link to={`/u/${account.uid}`} className="btn btn-primary">
              个人主页
              <ArrowUpRight size={15} strokeWidth={1.8} />
            </Link>
            <Link to="/settings" className="btn btn-quiet">
              <SettingsIcon size={15} strokeWidth={1.7} />
              设置
            </Link>
          </div>
        </div>
      </section>

      {failedCounts.size > 0 && (
        <div className="me-load-note" role="status">
          <span>部分概览数据没有读到。</span>
          <button
            type="button"
            className="btn btn-quiet"
            onClick={() => setReloadTick((v) => v + 1)}
          >
            重新读取
          </button>
        </div>
      )}

      <section className="me-metrics" aria-label="内容概览">
        {metrics.map(({ key, to, label, hint, value, icon: Icon, alert }) => (
          <Link key={label} to={to} className="me-metric" data-alert={alert ? "true" : undefined}>
            <span className="me-metric-icon">
              <Icon size={17} strokeWidth={1.7} />
              {alert && <i className="me-metric-ping" aria-hidden="true" />}
            </span>
            <strong className="me-metric-value">
              {value === null ? (
                failedCounts.has(key) ? (
                  "–"
                ) : (
                  <span className="me-metric-shimmer" aria-hidden="true" />
                )
              ) : (
                value
              )}
            </strong>
            <span className="me-metric-label">{label}</span>
            <span className="me-metric-hint">{hint}</span>
          </Link>
        ))}
      </section>

      {recent.length > 0 && (
        <section className="me-section">
          <header className="me-section-head">
            <div>
              <span className="kicker">最近</span>
              <h2>继续观看</h2>
            </div>
            <Link to="/history" className="me-more">
              全部历史
              <ArrowRight size={14} strokeWidth={1.8} />
            </Link>
          </header>
          <div className="me-recent-row">
            {recent.map((item) => (
              <Link
                key={item.id}
                to={`/v/${item.id}?t=${Math.floor(item.position_seconds)}`}
                className="me-recent-card"
              >
                <div className="me-recent-thumb">
                  {item.cover_url ? (
                    <img
                      src={item.cover_url}
                      alt=""
                      loading="lazy"
                      decoding="async"
                      referrerPolicy="no-referrer"
                    />
                  ) : (
                    <Play size={20} strokeWidth={1.4} />
                  )}
                  <span className="me-recent-play" aria-hidden="true">
                    <Play size={15} strokeWidth={1.8} fill="currentColor" />
                  </span>
                  <span className="me-recent-progress">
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
        </section>
      )}

      <div className="me-columns">
        <section className="me-panel">
          <header className="me-panel-head">
            <span className="kicker">创作</span>
            <h2>发布新内容</h2>
            <p>贴源链接解析视频，或者写一篇文字稿。</p>
          </header>
          <div className="me-action-list">
            <Link to="/publish" className="me-action">
              <span className="me-action-icon">
                <Upload size={18} strokeWidth={1.7} />
              </span>
              <span className="me-action-copy">
                <strong>发布视频</strong>
                <span>解析源链接，预览后发布</span>
              </span>
              <ArrowUpRight size={17} strokeWidth={1.7} />
            </Link>
            <Link to="/publish/post" className="me-action">
              <span className="me-action-icon">
                <FileText size={18} strokeWidth={1.7} />
              </span>
              <span className="me-action-copy">
                <strong>写文字稿</strong>
                <span>文字和图文稿件</span>
              </span>
              <ArrowUpRight size={17} strokeWidth={1.7} />
            </Link>
          </div>
        </section>

        <section className="me-panel">
          <header className="me-panel-head">
            <span className="kicker">账号</span>
            <h2>资料与设置</h2>
            <p>管理画像、密钥、播放和隐私。</p>
          </header>
          <dl className="me-facts">
            <div>
              <dt>邮箱</dt>
              <dd>
                {account.email ? (
                  <>
                    <span className="me-fact-ellipsis">{account.email}</span>
                    <span className="me-fact-state" data-ok={account.email_verified_at ? "true" : undefined}>
                      {account.email_verified_at && <CheckCircle2 size={12} strokeWidth={1.9} />}
                      {emailLabel}
                    </span>
                  </>
                ) : (
                  <span className="me-fact-muted">未填写</span>
                )}
              </dd>
            </div>
            <div>
              <dt>画像</dt>
              <dd>{current.profiles?.length ?? 1} 个</dd>
            </div>
            <div>
              <dt>注册</dt>
              <dd>{joined || "—"}</dd>
            </div>
          </dl>
          <Link to="/settings" className="me-panel-link">
            打开账号设置
            <ArrowRight size={15} strokeWidth={1.8} />
          </Link>
        </section>
      </div>
      <p className="me-about-link">
        <Link to="/about">关于本站与开源声明</Link>
      </p>
    </div>
  );
}
