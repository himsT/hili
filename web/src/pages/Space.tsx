import { useEffect, useState, type CSSProperties } from "react";
import { Link, useParams } from "react-router-dom";
import { MapPin, Pencil } from "lucide-react";
import { ApiError, request, type UserSpace } from "../lib/api";
import { useSession } from "../lib/session";
import { VideoCard } from "../components/VideoCard";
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
  const { current } = useSession();
  const [space, setSpace] = useState<UserSpace | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [avatarFailed, setAvatarFailed] = useState(false);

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

  const { user, videos, video_count } = space;
  const settings = user.space_settings ?? {};
  const overallStyle = background(settings.overall_bg);
  const upper = background(settings.upper_bg) ?? (overallStyle ? { background: "transparent" } : undefined);
  const lower = background(settings.lower_bg) ?? (overallStyle ? { background: "transparent" } : undefined);
  const initial = [...user.username][0]?.toUpperCase() ?? "?";

  return (
    <div className="space-page">
      <div className="space-hero" style={overallStyle}>
        <section className="space-upper" style={upper}>
          <div className="space-identity">
            {user.avatar_url && !avatarFailed ? (
              <img
                className="space-avatar"
                src={user.avatar_url}
                alt=""
                referrerPolicy="no-referrer"
                onError={() => setAvatarFailed(true)}
              />
            ) : (
              <span className="space-avatar space-avatar-fallback">{initial}</span>
            )}
            <div className="space-copy">
              <div className="space-name-row">
                <h1>{user.username}</h1>
                {current?.account.uid === user.uid && (
                  <Link to="/settings#space" className="btn btn-quiet">
                    <Pencil size={13} strokeWidth={1.7} />
                    编辑空间
                  </Link>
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
              </div>
            </div>
          </div>
        </section>

        <section className="space-lower" style={lower}>
          <div className="space-section-head">
            <h2>投稿</h2>
            <span className="hint">{video_count} 条公开稿件</span>
          </div>
          {videos.length === 0 ? (
            <div className="empty-block">
              <h2>还没有投稿</h2>
              <p>这个空间暂时是空的。</p>
            </div>
          ) : (
            <div className="video-grid">
              {videos.map((v) => (
                <VideoCard key={v.id} video={v} />
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
