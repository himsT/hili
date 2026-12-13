import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Play } from "lucide-react";
import type { FeedVideo } from "../lib/api";
import { formatDuration, formatViews } from "../lib/format";

export function VideoCard({ video }: { video: FeedVideo }) {
  const [imageFailed, setImageFailed] = useState(false);

  useEffect(() => {
    setImageFailed(false);
  }, [video.cover_url]);

  return (
    <Link to={`/v/${video.id}`} className="video-card">
      <div className="thumb">
        {video.cover_url && !imageFailed ? (
          <img
            src={video.cover_url}
            alt=""
            loading="lazy"
            referrerPolicy="no-referrer"
            onError={() => setImageFailed(true)}
          />
        ) : (
          <div className="thumb-empty">
            <Play size={22} strokeWidth={1.4} />
          </div>
        )}
        {video.source_platform && <span className="thumb-source">{video.source_platform}</span>}
        {video.duration_seconds > 0 && (
          <span className="thumb-time">{formatDuration(video.duration_seconds)}</span>
        )}
      </div>
      <h3>{video.title}</h3>
      <div className="video-meta">
        <span>{video.author_name ?? "未知作者"}</span>
        <span>{formatViews(video.views)} 次播放</span>
      </div>
    </Link>
  );
}
