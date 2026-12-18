import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { FileText, Play, X } from "lucide-react";
import type { FeedVideo } from "../lib/api";
import { formatDuration, formatViews } from "../lib/format";

type Props = {
  video: FeedVideo;
  onNotInterested?: (id: number) => void;
};

let playerPrefetch: Promise<unknown> | null = null;

function prefetchPlayer() {
  if (!playerPrefetch) playerPrefetch = import("./Player");
}

export function VideoCard({ video, onNotInterested }: Props) {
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
          if (video.content_type === "video") prefetchPlayer();
        }}
        onFocus={() => {
          if (video.content_type === "video") prefetchPlayer();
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
              loading="lazy"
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

      {onNotInterested && (
        <button
          type="button"
          className="card-hide"
          aria-label="不感兴趣"
          title="不感兴趣，只影响你的推荐"
          onClick={() => onNotInterested(video.id)}
        >
          <X size={13} strokeWidth={1.8} />
          <span className="card-hide-label">不感兴趣</span>
        </button>
      )}
    </div>
  );
}
