import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { FileText, Play } from "lucide-react";
import type { FeedVideo } from "../lib/api";
import { formatDuration, formatViews } from "../lib/format";
import { preloadRoute, preloadVideoPlayer } from "../lib/preload";

type Props = {
  video: FeedVideo;
  priority?: boolean;
};

export function VideoCard({ video, priority = false }: Props) {
  const [imageFailed, setImageFailed] = useState(false);
  const isText = video.content_type === "text";
  const isPost = video.content_type !== "video";
  const meta = isPost
    ? isText
      ? "文字稿"
      : "图文"
    : `${formatViews(video.views)} 次播放`;

  useEffect(() => {
    setImageFailed(false);
  }, [video.cover_url]);

  return (
    <div className="video-card">
      <Link
        to={`/v/${video.id}`}
        className="video-card-link"
        onMouseEnter={() => {
          preloadRoute(`/v/${video.id}`);
          if (video.content_type === "video") preloadVideoPlayer();
        }}
        onFocus={() => {
          preloadRoute(`/v/${video.id}`);
          if (video.content_type === "video") preloadVideoPlayer();
        }}
        onTouchStart={() => {
          preloadRoute(`/v/${video.id}`);
          if (video.content_type === "video") preloadVideoPlayer();
        }}
      >
        <div className={isText ? "thumb thumb-doc" : "thumb"}>
          {isText ? (
            <div className="thumb-doc-inner">
              <FileText size={18} strokeWidth={1.4} />
              <span>{video.description || "文字稿"}</span>
            </div>
          ) : video.cover_url && !imageFailed ? (
            <img
              src={video.cover_url}
              alt=""
              loading={priority ? "eager" : "lazy"}
              fetchPriority={priority ? "high" : undefined}
              decoding="async"
              referrerPolicy="no-referrer"
              onError={() => setImageFailed(true)}
            />
          ) : (
            <div className="thumb-empty">
              <Play size={22} strokeWidth={1.4} />
            </div>
          )}
          {video.source_platform ? (
            <span className="thumb-source">{video.source_platform}</span>
          ) : (
            isPost && <span className="thumb-source">{isText ? "文字" : "图文"}</span>
          )}
          {video.content_type === "video" && (
            <span className="thumb-play" aria-hidden="true">
              <Play size={16} strokeWidth={1.6} />
            </span>
          )}
          {video.duration_seconds > 0 && (
            <span className="thumb-time">{formatDuration(video.duration_seconds)}</span>
          )}
        </div>
        <h3>{video.title}</h3>
        <div className="video-meta">
          <span>{video.author_name ?? "未知作者"}</span>
          <span>{meta}</span>
        </div>
      </Link>
    </div>
  );
}
